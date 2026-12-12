# カード #319 設計: プロジェクト AI のアイテム検索の更新日順を、索引で済ませる

## 目的

`backend/internal/kanban/ai_project_search.go` の検索（`projectItemSearchSQL`）は `ORDER BY c.updated_at DESC, c.id DESC LIMIT 201` で並べるが、`items` に `updated_at` を含む索引が無い。そのため、検索条件に合う行を全件集めてから並べ替える（`Using filesort`）。並べ替えを索引で済ませ、先頭の 201 件が揃った時点で読み取りを止められるようにする。

カードの完了条件: 「並べ替えが索引で済む（EXPLAIN で確認し、結果をテストまたは記録に残す）」。

## 現状の確認（実測）

使い捨ての MySQL 8.4（`items` 6 万件、4 プロジェクト）で、実際の検索 SQL を EXPLAIN した。

- 索引を足す前: プロジェクト指定の検索は `items_project_position` を使い、`Using where; Using filesort`。プロジェクト横断の検索は `type: ALL`（全件走査）と `Using filesort`。
- 候補の索引 `(project_id, deleted_at, updated_at, id)` と `(deleted_at, updated_at, id)` を足した後: プロジェクト指定は `idx_items_project_updated`、横断は `idx_items_updated` を使い、`Backward index scan` になり、`filesort` が消える。検索語の有無でも同じ。

## 決めたこと

1. **索引を 2 本足す。**
   - `idx_items_project_updated (project_id, deleted_at, updated_at, id)`: プロジェクト指定の検索用。`project_id = ?` と `deleted_at IS NULL` で絞り、`updated_at, id` の逆順で読む。
   - `idx_items_updated (deleted_at, updated_at, id)`: プロジェクト横断の検索（`SearchViewableItems`）用。`project_id` の条件が無いので、先頭が `project_id` の索引は並べ替えに使えない。
   - `id` は InnoDB が主キーを索引の末尾に持つので、列として足さなくても `ORDER BY ... c.id DESC` に使える。ただし `ORDER BY` と索引の定義を一致させ、読み手に分かるよう `id` を明示する（他の索引 `idx_items_project_archived` も同じ書き方）。
2. **既存の索引は消さない。** `items_project_deleted_at (project_id, deleted_at)` は新しい索引の先頭の部分と重なるが、ほかの問い合わせが使っている可能性があり、この変更の範囲外。重なりは PR 本文に記録するだけにする。
3. **本文の部分一致（`LIKE '%語%'`）は変えない。** 先頭が `%` の LIKE は B 木の索引が効かない。全文索引（ngram）への移行は、検索の挙動（部分一致の意味、語の切り方、日本語の扱い）が変わるため、このカードの範囲に入れない。カードの改善案にも「検討」と書かれている。別カードとして残す（一致が極端に少ない検索語では、索引順に読んでも `LIMIT` に届かず、全行を見る可能性が残る。実測では、一致が少ない語でも計画は索引の逆順走査になったが、読む行数は減らない。`LIKE '%語%'` は索引に効かないので、行ごとに主キーで行を読む。これは既知の限界として、テストのコメントと PR 本文に書く。このカードが固定するのは、並べ替えのための `filesort` が無いことまで。）
4. **索引は起動時の移行で足す。** `database/init/001_schema.sql` は空の DB の初回だけ実行されるので、既存の DB には Go の移行 `InitializeItemSearchIndexes`（新規ファイル `item_search_index_migrate.go`）で足す。`indexExists` で見て、無いときだけ `ALTER TABLE items ADD INDEX` する（冪等）。`deleted_at` 列を持つので、`InitializeDeletedAt` の後に呼ぶ。`cmd/server/main.go` では `InitializeDeletedAt` の後（`InitializeArchive` の前後どちらでもよい）に呼ぶ。テスト用の DB 作成（`mysql_test.go`）は `001_schema.sql` を読んで作るので、索引は最初からある。`mysql_test.go` には移行の呼び出しを足さない（足すと、スキーマ SQL の索引の書き間違いを移行が隠し、スキーマと移行の突き合わせのテストが意味を失う）。`001_schema.sql` の `items` にも同じ索引を書く（移行側に `Keep in sync` のコメントを付ける）。**移行が実際に索引を作れること**は、テストが 2 本を `DROP INDEX` してから流して確かめる（スキーマ SQL の索引があると、何もせずに通ってしまうため）。
5. **ALTER は InnoDB のオンライン DDL で、起動時に走る。** DDL に `ALGORITHM=INPLACE, LOCK=NONE` を明示し、オンラインで足せないときは黙ってテーブルコピーへ落ちずに、エラーで止まるようにする。使い捨ての MySQL 8.4（本番の `compose.yaml` も `mysql:8.4`）で、6 万行の `items` に 2 本の `ADD INDEX` を流したところ、約 140 ミリ秒で済んだ（PR 本文にも記録する）。開始と終了にメタデータロックを取るので、長いトランザクションがあるとその待ちが入り、待っている間は後から来る `items` への問い合わせもすべて後ろに並ぶ。サーバー側の待ちの上限（`lock_wait_timeout`）の既定は 1 年で、クライアントが接続を閉じても（移行のタイムアウト）、待っている `ALTER` が確実に消える保証はない。そこで索引の追加は専用の接続で行い、`lock_wait_timeout` を 60 秒に絞る。待ちが切れたとき（エラー 1205）は成功とみなさず、起動の失敗として返す（PR レビューの指摘。実 MySQL のテストで固定した）。起動時の移行は他と共有の 2 分のタイムアウト（`migrationCtx`）の中で走る。6 万行で約 140 ミリ秒なので、`items` が桁違いに増えるまでは余裕がある。超えるほど大きくなったら、索引の追加だけ別の長いタイムアウトにする（承知の上で、今は分けない）。
6. **同時に起動した複数のインスタンスでも失敗しない。** 起動時の移行は、複数インスタンスが同時に流す可能性がある（`archive_migrate.go` も同じ形）。`indexExists` で見てから `ALTER` する間に別のインスタンスが同じ索引を作ると、`ALTER` が `Duplicate key name`（MySQL のエラー 1061）を返す。この場合は「既にある」とみなして成功にする。逐次に 2 回呼ぶ冪等のテストに加え、同時に呼んでも失敗しないことをテストで確かめる（テストは 4 本の goroutine で呼ぶ。知見 L-1208）。
7. **書き込みのコスト。** 新しい 2 本の索引の項目が書き換わるのは、`updated_at` か `deleted_at` が変わる更新（内容の更新、関連付け、論理削除）のとき。位置の移動系（`card_order.go`、`card_position.go` など）は `updated_at=updated_at` で据え置くので、書き換わらない。`items` は数千〜数万行の規模で、索引は 2 本の追加にとどめる。`items_project_deleted_at (project_id, deleted_at)` は新しい索引の先頭 2 列と同じになり、事実上不要になる。削除は、別カードとして起票する候補として PR 本文に書く（このカードでは消さない）。

## 受け入れ条件

1. 新しい 2 本の索引が、実 MySQL の起動時の移行で作られる。同時に 2 回呼んでも失敗しない（`Duplicate key name` を成功とみなす）。テストは 2 本を `DROP INDEX` してから移行を流し、2 回呼んでも（同時に複数呼んでも）失敗せず、索引は 1 本ずつ（冪等）であること、列の並びが設計どおりであることを `information_schema.STATISTICS`（索引名・列順）で確かめる。
2. **EXPLAIN で並べ替えが索引で済むことを、実 MySQL のテストで固定する。** テストのデータは次のとおり固定する（計画がぶれないように）: 対象のプロジェクトに 3000 行、ほかのプロジェクトに 15000 行を入れる（対象を全体の小さな割合にする。5 割ずつだと、プロジェクト索引と全体の索引がほぼ同じ見積もりになり、`ANALYZE TABLE` の統計のぶれで選ばれる索引が実行ごとに変わる。どちらも `filesort` は無いが、テストは前者を期待する。実際に、全体実行で後者が選ばれて赤になったため、この割合にした）。検索語は大半の行に一致する語にする（一致が少ないと、オプティマイザが別の索引を選びうる）。非管理者の `item_acl_entries` には、少数の行を入れる。ケース × 閲覧者ごとに期待する `key` を表で書き、`type` が `ALL` でないことも確かめる。`FORCE INDEX` は本番の SQL と計画が変わるので使わない。 実際の検索 SQL（`projectItemSearchSQL`、`SortByDue=false`）を `EXPLAIN` し、プロジェクト指定（検索語あり・なし）とプロジェクト横断（検索語あり）のどれも、`items`（別名 `c`）の行の `key` が期待の索引で、結合全体で `Extra` に `filesort` と `Using temporary` を含まない。検索 SQL は `item_numbers` と結合する（`numberedCards`）ので、EXPLAIN は複数行になる。テストは `c` の行を名前で選び、1 行目だけを見ない。EXPLAIN はデータ量で選ぶ計画が変わるので、テストが自分で数千行の `items` と、対応する `item_numbers` の行を入れ、`ANALYZE TABLE items, item_numbers` してから測る。閲覧者は管理者と非管理者（`itemSearchViewSQL` が別の WHERE を作り、非管理者は `item_acl_entries` の `EXISTS` を含む）の両方で測る。
3. 検索の結果（並び、件数）は変わらない。既存の検索のテストが通る。
4. 検索 SQL は変えない（索引だけ足す）。
5. 既存の DB（索引が無い）に移行を流すと索引が足され、`001_schema.sql` で作った DB と同じ索引名・列順になる（`information_schema.STATISTICS` で突き合わせる）。

## 範囲外

- 期限順（`SortByDue`、`ORDER BY c.due_at IS NULL, c.due_at ASC, c.id ASC`）。この索引では解決せず、`filesort` が残る。カードの対象は更新日順。
- 全文索引（ngram）への移行、検索対象の列の絞り込み。
- `items_project_deleted_at` の削除。
- 検索 SQL・検索の挙動の変更。

## 実装後に確かめた結果（変異の確認）

- スキーマ SQL から `idx_items_updated` を外す、またはプロジェクト用の索引から `deleted_at` を外す: スキーマと設計の突き合わせのテストと、実行計画のテストが赤になる。`deleted_at` を外した索引では、計画のテストも赤になった（`deleted_at IS NULL` の定数条件を索引が持たないと、更新日順の逆順読みが成り立たない）。
- 移行で `indexExists` の確認だけを外す: 緑のまま。エラー 1061 を成功とみなす分岐だけで冪等になる。確認は冗長だが、無駄な `ALTER` を避けるために残す。確認と 1061 の分岐を両方外すと、冪等のテストが赤になる。
- 1061 を成功とみなす分岐を外す、または判定関数を常に偽にする: 「索引が既にあるときの追加」のテストと、判定の表のテストが赤になる。
- 移行側の列順を入れ替える: 冪等のテストが赤になる（スキーマ由来の列順と比べるため）。
- 実行計画のテストは、対象のプロジェクトを全体の 2 割弱にすると安定した。5 割ずつだと、全体実行でプロジェクト索引でなく全体の索引が選ばれて赤になった（どちらも `filesort` は無い）。
