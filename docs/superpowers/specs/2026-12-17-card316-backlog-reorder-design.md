# #316 バックログの並べ替えの読みとロックを減らす（設計書）

カード: https://scrum-board-ajs5phscdq-an.a.run.app/items/316?project=1

用語: 「全列ロック」は `board_columns` の全行の `FOR UPDATE`（`lockColumnRows`）、「カード行ロック」は `items` の行のロック。

## 背景（現状）

`PUT /api/backlog/order` は、ドラッグ 1 回ごとに次を行う（カードの記述の行番号は古い。現在の `reorderBacklog` は `handler.go:337-366`）。

1. `handler.reorderBacklog` → `expandBacklogWithHidden`: `repo.Backlog` でバックログの全カードを一覧の形（説明、PR、関連、ラベルを含む）で読み、制限の有無にかかわらず全カードの ACL エントリ（`ListACLEntriesForItems`）を読む。
2. `requireEditOnItemIDs`: 送られた ID ごとに `repo.GetItem`（送られた数だけ。各回で ACL の状態も読む）。
3. `MySQLRepository.ReorderBacklog`: 全列ロック → `resolvedActiveProjectID` → `lockProjectCards`（プロジェクトの全カードに `FOR UPDATE`。集合の確認 `sameItemIDSet` にも使う）→ `lockBacklogPositions`（同じ全カードにもう一度 `FOR UPDATE`、位置つき）→ 位置が変わった行だけの `UPDATE` → `listBacklogCards`（全カードを一覧の形で読む）。
4. ハンドラが全カードを ACL で絞り込み（`filterBoardItems`）、全カードを応答に返す。

カード本体を全件読む回数は 2 回（`Backlog`、`listBacklogCards`）、それとは別に `GetItem` が送った数だけ。カード行ロックは同じ範囲で 2 回。

## 決めたこと

1. **応答は変更分だけにする。** `PUT /api/backlog/order` の応答は `{"items": [...]}` のまま、中身を「このリクエストで `backlog_position` が変わった、見えるカード」だけにする（`GET /api/backlog` と同じ一覧の形、新しい位置の昇順）。位置が 1 つも変わらなければ `{"items": []}`。非表示のカードは今までどおり応答に含めない。順序そのものはリクエストの `itemIds` と同じなので返さない（成功すれば、見えるカードの順序は送った順。食い違えば 409）。
2. **フロントは、応答時点の一覧に変更分を差し替える。** `backlog.ts` の成功時は、`res.items` で全体を置き換えず、応答時点の `this.items()` の中の、`id` が一致するカードだけを `res.items` のもので差し替える。並びは変えない（並びはドラッグ時に反映済み）。`res.items` にだけある ID は無視する。`rememberBacklogCache` には差し替え後の配列を渡す。全置換との差（応答に含まれない他ユーザーの変更をこの応答では取り込まない）は意図的な変更。取り込みは、既存のライブ更新（`mergeBacklogBoardPoll`）に任せる。差し替えは純粋関数に切り出して、`backlog.spec.ts` で、空の応答、一部だけを含む応答、応答前に `items` が変わっていた場合の 3 つを固定する。
3. **ロックの範囲。** 全列ロックは残す。カード行ロックは、位置が変わる行を更新する `UPDATE` が取るものだけにする（`lockProjectCards` と `lockBacklogPositions` の `FOR UPDATE` をやめる）。
   - 根拠（実コードで確認済み）: `backlog_position` を書く、またはバックログの構成（`project_id`・`deleted_at`・`archived_at`）を変える書き込みは、作成、`ColumnID`・`ProjectID` を含む更新、削除、アーカイブ、復元、ゴミ箱、並べ替え、履歴インポートのすべてで、カードに触る前に `lockColumnRows` を取る。全列ロックを持っている間はそれらが始まらないので、カード行を全件ロックしても守れるものが増えない。
   - 全列ロックを取らずにカード行を書く経路は、タイトル・説明だけの `UpdateItem`、`UpdateItemACL`、添付の本文の書き換えの 3 つ。どれも位置と所属を変えない。並べ替えが更新する行と重なったときだけ、行ロックで待つ。全件ロックしていたときのように無関係な書き込みを待たせない。
   - 前提: 「位置と所属を書く経路は全列ロックを先に取る」。別の経路が `backlog_position` を書くようになったら、この前提は崩れる（コードのコメントに書く）。
   - 一貫読み取り: スナップショットは `lockColumnRows` の後、`resolvedActiveProjectID` の読みで作られる。位置の `SELECT` も `lockColumnRows` の後なので、全列ロックを待った書き込みの結果を含む。位置の読みの前に、全列ロックより前の一貫読み取りを足さない。
4. **`ReorderBacklog` の新しい手順。**
   1. `lockColumnRows`（全列ロック）
   2. `resolvedActiveProjectID`
   3. 位置の通常の `SELECT id, backlog_position`（アクティブなプロジェクトのバックログ。`FOR UPDATE` なし。名前を `readBacklogPositions` に直す）
   4. `sameItemIDSet`: 3 の結果のキーと送られた ID を比べる（不一致なら `ErrBacklogMismatch`）
   5. 位置が変わった行だけの `UPDATE`（0 件なら 6 へ進まず空の配列を返す）
   6. 変更した ID だけを、`listBacklogCards` と同じ列・同じ付け足し（PR、関連、ラベル）で読み、新しい位置の昇順で返す。`listBacklogCards` は ID の絞り込みを引数に取る形にし、全件の読みを使う他の呼び出しは変えない。
   
   `lockProjectCards` は `nextBacklogPosition`（`CreateItem`）が使い続けるので削除しない。`ReorderBacklog` から外すだけ。
5. **事前の読みは、軽くして残す。** ACL の判定（非表示のカードを送られた順序に戻す、編集権限の確認）には、カードごとの ACL の状態が要る。リポジトリに ACL の判定を持ち込まないため、ハンドラの判定は残し、その元になる読みだけを軽くする。この読みは `ReorderBacklog` のトランザクションとは別で、別のスナップショットになる（今と同じ。食い違いは `sameItemIDSet` の 409 で検出する）。
   - 新しい `Repository` のメソッド `BacklogOrder(ctx) ([]Item, error)`: アクティブなプロジェクトのバックログ（削除・アーカイブを除く）を `backlog_position, id` の順に、`id, view_access, edit_access, created_by_user_id` だけで返す。
   - 制限つきのカード（`itemAccessRestricted`）がある場合だけ、そのカードの ACL エントリを読む。今は全カード分を無条件に読んでいるので、これは変わる点（`filterBoardItems` の判定と同じ）。
   - 送られた ID の編集権限は、読んだ行から `requireEditOnLoadedItems` で確かめる（`GetItem` は呼ばない）。行に無い ID は読み飛ばし、`ReorderBacklog` の集合の確認で 409 にする。`requireEditOnItemIDs` が他から使われなければ削除する。
   - 配線の対象: `Repository` インターフェース（`model.go`）、`memoryRepo`、`backlogOrderFailureRepo` など `Repository` を満たすテストのフェイク。`routes` の登録は変えない。
6. **`memoryRepo.ReorderBacklog` も変更分を返す。** 今は全件を返すので、変更分を返すように直す（ハンドラのテストが、実リポジトリと同じ形の応答で書ける）。
7. **コメントと文書の更新（移し終える）。** 実装後に誤りになるコメントを直す: `backlog.go` の `ReorderBacklog` のロックのコメント、`sql_measure.go` の手順の説明、`backlog_migration.go` の「ReorderBacklog と同じ」の記述、`docs/verification.md` の並べ替えの応答（全件を前提にした記述）と統合前の `ReorderBacklog` の説明、`docs/openapi.yaml` の `/api/backlog/order`、`docs/api.md`。確認は `grep -rn "lockProjectCards\|lockBacklogPositions\|主キー順" backend docs` で、残りが実態と合っていること。
8. **範囲外:** `GET /api/backlog`、`PUT /api/items/order`、`CreateItem` の位置の割り当て（`nextBacklogPosition`）、アクティブなプロジェクト以外の並べ替え、位置の振り直しの方式、`docs/openapi.yaml` の応答スキーマの具体化（説明文のみ直す）、並べ替えの前の読みのトランザクション化。

## 完了条件

- (a) ハンドラ: 非表示のカードが応答に含まれない。位置の変わったカードだけが応答に入り、変わらなければ `{"items": []}`（`memoryRepo` が変更分を返す形で固定）。
- (b) リポジトリ（MySQL）: `ReorderBacklog` が、位置が変わった行だけを新しい位置の昇順で返す。まったく変わらないときは空で、変更分の読みも `UPDATE` も走らない（`TestReorderBacklogQueryCountNearConstantMySQL` の期待値を、変更なし・ありの両方、具体的な件数で直す）。全件を前提にしていた既存のテスト（`backlog_integration_test.go`、`card_order_pr_links_integration_test.go`、`project_integration_test.go`、`card_lock_integration_test.go`）は、`Backlog`／`BacklogForProject` で読み直してから検査する。
- (c) ハンドラが事前の読みで `repo.Backlog` と `repo.GetItem` を呼ばず、`BacklogOrder` を 1 回だけ呼ぶ（呼び出しを数えるフェイクで固定）。
- (d) ロックの範囲: 別のトランザクションが、位置の変わらないカードの行を `FOR UPDATE` で持っていても、`ReorderBacklog` が `innodb_lock_wait_timeout` より十分短い時間（数秒）で完了する。`FOR UPDATE` を戻す変異で、このテストが失敗する。
- (e) 並行・デッドロックの既存のテスト（`card_lock_integration_test.go` の `TestCardWritesDoNotDeadlockMySQL` と `TestCardWritersQueueOnTheAllColumnsLockMySQL`、`backlog_integration_test.go` の並行のテスト）が通る。
- (f) フロント: 決めたこと 2 の 3 つのケースが `backlog.spec.ts` で固定され、既存のテストが通る。
- (g) 決めたこと 7 の文書とコメントが、実装と一致する。ロックの範囲についての決めたこと 3 とコードのコメントが一致する。
- (h) 変異: 応答を全件に戻す、`GetItem`／`Backlog` の事前の呼び出しを戻す、`FOR UPDATE` を戻す、のそれぞれで、対応するテストが失敗する（一度だけ確かめる。コミットしない）。

## 気をつける知見

L-7863（変異で固定）、L-974（OpenAPI の整合）、L-310（コメントと名前を移し終える）、L-060（配線）。
