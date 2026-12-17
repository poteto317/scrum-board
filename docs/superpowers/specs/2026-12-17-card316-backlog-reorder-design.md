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

## カードとの対応

カードの改善案と完了条件は次のとおり。決めたことは、すべてこのどれかに必要なものに限る。

- 完了条件「並べ替えの応答が、全件ではなく変更分になる」→ 決めたこと 1。応答の意味が変わると、全件で置き換えていたフロントが壊れるので、決めたこと 2（フロントの差し替え）も必要（応答だけ変えてフロントを直さない選択肢は、画面から他のカードが消えるため取れない）。
- 完了条件「ロックの範囲を検討した結果が、実装と一致する」、改善案「ロックは必要な範囲に絞れるか検討する」→ 決めたこと 3、4。
- 改善案「事前の読みをやめ、ロックして取った行の結果だけで判定する。応答は変更分の ID か並べ替え後の ID の列だけにする」→ 決めたこと 5（事前の読みを軽くする。ACL の判定を `ReorderBacklog` の中に持ち込まず、読みだけを減らす）、決めたこと 1。

## 決めたこと

1. **応答は変更分だけにする。** `PUT /api/backlog/order` の応答は `{"items": [...]}` のまま、中身を「このリクエストで `backlog_position` が変わった、見えるカード」だけにする（`GET /api/backlog` と同じ一覧の形、新しい位置の昇順）。位置が 1 つも変わらなければ `{"items": []}`。非表示のカードは今までどおり応答に含めない。順序そのものはリクエストの `itemIds` と同じなので返さない（成功すれば、見えるカードの順序は送った順。食い違えば 409）。
2. **フロントは、応答時点の一覧に変更分を差し替える。** `backlog.ts` の成功時は、`res.items` で全体を置き換えず、応答時点の `this.items()` の中の、`id` が一致するカードだけを `res.items` のもので差し替える。並びは変えない（並びはドラッグ時に反映済み）。差し替えるときも `backlogPosition` は手元の値を保つ（`moveItem` が添字で振り直す基準と、サーバーの位置（非表示カードの枠を含む）は別の基準のため）。`res.items` にだけある ID は無視する。`rememberBacklogCache` には差し替え後の配列を渡す。全置換との差（応答に含まれない他ユーザーの変更をこの応答では取り込まない）は意図的な変更。取り込みは、既存のライブ更新（`mergeBacklogBoardPoll`）に任せる。差し替えは純粋関数 `mergeReorderedCards`（`backlog-reorder-merge.ts`）に切り出して、`backlog-reorder-merge.spec.ts` で、空の応答、一部だけを含む応答、応答前に `items` が変わっていた場合、全件が返ってきた場合、応答にだけある ID、手元の `backlogPosition` を保つこと、を固定する。
3. **ロックの範囲。** 全列ロックは残す。カード行ロックは、位置が変わる行を更新する `UPDATE` が取るものだけにする（`lockProjectCards` と `lockBacklogPositions` の `FOR UPDATE` をやめる）。
   - 根拠（実コードで確認済み）: `backlog_position` を書く、またはバックログの構成（`project_id`・`deleted_at`・`archived_at`）を変える書き込みは、作成、`ColumnID`・`ProjectID` を含む更新、削除、アーカイブ、復元、ゴミ箱、並べ替え、履歴インポートのすべてで、カードに触る前に `lockColumnRows` を取る。全列ロックを持っている間はそれらが始まらないので、カード行を全件ロックしても守れるものが増えない。
   - 全列ロックを取らずにカード行をロックする経路は、タイトル・説明だけの `UpdateItem`、`UpdateItemACL`、添付の本文の書き換え、`ensureActiveItemForWrite`（コメント・AI チャット・コマンドテンプレートなど）、`lockSprintMemberStates`（スプリントの所属確認。複数行を id 昇順でロック）、履歴の baseline。実装前に `FROM items ... FOR UPDATE` と `UPDATE items` を全部洗い出し（`grep`）、どれも「行ロックを持ったまま全列ロックや id が小さい行のロックを待たない」ことを確かめて、結果をこの設計書の決めたこと 3 に表で足す。並べ替えが更新する行と重なったときだけ、行ロックで待つ。全件ロックしていたときのように無関係な書き込みを待たせない。
   洗い出しの結果（`grep -n "FOR UPDATE"` と `grep -n "UPDATE items"`、`_test.go` を除く）:
   - 全列ロックを先に取り、そのあとでカード行をロック・更新する経路: `CreateItem`、`UpdateItem`（列・プロジェクト・PR リンク・関連・ラベルの更新。`lockExistingColumn` 経由を含む）、`card_order.go`・`card_position.go` の並べ替え、`archive.go:114,259`（アーカイブの一括・復元）、`trash.go:91,181,231`（復元・ごみ箱の削除）、`history_import.go:178`、`label_repo.go:88`、`board_settings.go:158`、`column_order.go`。
   - 全列ロックを取らず、行ロックだけを持つ経路: `UpdateItem`（タイトル・説明のみ。`repository.go:447`）、`ensureActiveItemForWrite`（`archive.go:27`。コメント・AI チャット・コマンドテンプレートなど）、`attachment.go:237`（添付）、`attachment.go:493,501`（本文の書き換え。トランザクション外で、行ロックは文の終了で解放される）、`item_acl_store.go:243`（ACL 更新）、`related_item.go:58,165`（関連の更新。id 昇順）、`sprint.go:472`（スプリントの所属確認。id 昇順）、`history_migration.go:80`（baseline）、`card_command_template_repo.go:76`（テンプレートの一括適用。生きている行を id 昇順にすべてロック）。
   - これらのファイルのどれも `lockColumnRows` を呼ばない（呼ぶ経路は上の 1 つ目のリストだけ）ので、「行ロックを持ったまま全列ロックを待つ」経路は無い。並べ替えは全列ロックを持ったまま行ロックを待つだけで、待ちの輪はできない。複数行を取る経路（`related_item`、`sprint`、`card_command_template_repo`）は id 昇順で、並べ替えの `UPDATE` も id 昇順なので、行ロックどうしの輪もできない。
   - `card_command_template_repo.go:76` は、生きているカードの全行を行ロックするため、実行中は並べ替えの `UPDATE` が待つ（以前は並べ替えの全行ロックが待っていた。待つ側が変わるだけで、輪はできない）。
   - 並べ替えの `UPDATE` が行ロックを取る順序は、id の昇順に固定する（変更分を id 昇順に並べてから `UPDATE` を組み立てる。これまでは全カードを主キー順にロックしていたので、順序を意識しなくてよかった）。行ロックだけを持つ経路も id 昇順にしか取らないので、待ちの輪はできない。
   - `UpdateItem` は、位置を変えない更新でも（`ColumnID` の更新は `lockExistingColumn` 経由で `lockColumnRows` を取る） `backlog_position` を含む全列を書き戻す。値は、行ロックを取ったあとの `loadCard` が読んだもの。この経路が並べ替えの結果を古い位置で上書きしないのは、「行ロックの取得より前に、そのトランザクションで一貫読み取りをしない」ことに依存している（ロックの待ちが終わったあとの読みで、最新の位置を見る）。この順序をコードのコメントに書き、決定的なテストで固定する（完了条件 (d2)）。
   - 前提: 「位置と所属を書く経路は全列ロックを先に取る。例外は `UpdateItem` の全列 `UPDATE` で、行ロックの後に読んだ値を書き戻す」。別の経路が `backlog_position` を書くようになったら、この前提は崩れる（コードのコメントに書く）。
   - 一貫読み取り: スナップショットは `lockColumnRows` の後、`resolvedActiveProjectID` の読みで作られる。位置の `SELECT` も `lockColumnRows` の後なので、全列ロックを待った書き込みの結果を含む。位置の読みの前に、全列ロックより前の一貫読み取りを足さない。
4. **`ReorderBacklog` の新しい手順。**
   1. `lockColumnRows`（全列ロック）
   2. `resolvedActiveProjectID`
   3. 位置の通常の `SELECT id, backlog_position`（アクティブなプロジェクトのバックログ。`FOR UPDATE` なし。名前を `readBacklogPositions` に直す）
   4. 計画（純粋関数 `planBacklogReorder`）: 3 の結果のキーと送られた ID を `sameItemIDSet` で比べ（不一致なら `ErrBacklogMismatch`）、位置が変わる行を id 昇順で返す
   5. 位置が変わった行だけの `UPDATE`（0 件なら 6 へ進まず空の配列を返す）
   6. 変更した ID だけを、`listBacklogCards` と同じ列・同じ付け足し（PR、関連、ラベル）で読み、新しい位置の昇順で返す。`listBacklogCardsByIDs` を足し、`listBacklogCards` と共通の `queryBacklogCards` を使う（全件の読みを使う他の呼び出しは変えない）。
   
   `lockProjectCards` は `nextBacklogPosition`（`CreateItem`）が使い続けるので削除しない。`ReorderBacklog` から外すだけ。
5. **事前の読みは、軽くして残す。** ACL の判定（非表示のカードを送られた順序に戻す、編集権限の確認）には、カードごとの ACL の状態が要る。リポジトリに ACL の判定を持ち込まないため、ハンドラの判定は残し、その元になる読みだけを軽くする。この読みは `ReorderBacklog` のトランザクションとは別で、別のスナップショットになる（今と同じ。食い違いは `sameItemIDSet` の 409 で検出する）。
   - 新しい `Repository` のメソッド `BacklogOrder(ctx) ([]Item, error)`: アクティブなプロジェクトのバックログ（削除・アーカイブを除く）を `backlog_position, id` の順に、`id, view_access, edit_access, created_by_user_id` だけで返す。
   - 制限つきのカード（`itemAccessRestricted`）がある場合だけ、そのカードの ACL エントリを読む。今は全カード分を無条件に読んでいるので、これは変わる点（`filterBoardItems` の判定と同じ）。
   - 送られた ID の編集権限は、読んだ行から `requireEditOnLoadedItems` で確かめる（`GetItem` は呼ばない）。行に無い ID は読み飛ばし、`ReorderBacklog` の集合の確認で 409 にする。`requireEditOnItemIDs` が他から使われなければ削除する。
   - 配線の対象: `Repository` インターフェース（`model.go`）、`MySQLRepository`、`memoryRepo`（`Repository` を満たすテストのフェイクは `*memoryRepo` や `kanban.Repository` を埋め込んでいるので、個別の配線は要らない。`go vet ./...` のコンパイルで確かめる）。送られた ID に、バックログに無く、編集権限も無い別プロジェクトのカードが入っていた場合は、従来は `GetItem` 経由で 403 だったが、新しい流れでは読み飛ばしたうえで 409 になる（今のフロントはバックログのカードしか送らないので、受け入れる）。`routes` の登録は変えない。
6. **`memoryRepo.ReorderBacklog` も変更分を返す。** 今は全件を返すので、変更分を返すように直す（ハンドラのテストが、実リポジトリと同じ形の応答で書ける）。
7. **コメントと文書の更新（移し終える）。** 実装後に誤りになるコメントを直す: `backlog.go` の `ReorderBacklog` のロックのコメント、`sql_measure.go` の手順の説明、`backlog_migration.go` の「ReorderBacklog と同じ」の記述、`docs/verification.md` の並べ替えの応答（全件を前提にした記述）と統合前の `ReorderBacklog` の説明、`docs/openapi.yaml` の `/api/backlog/order`（`responses['200'].description` も。`docs/api.md` に `/api/backlog/order` の記述は無いので変えない）。確認は `grep -rni "lockProjectCards\|lockBacklogPositions\|主キー順\|primary.key" backend docs` で、残りが実態と合っていること。
8. **範囲外:** `GET /api/backlog`、`PUT /api/items/order`、`CreateItem` の位置の割り当て（`nextBacklogPosition`）、アクティブなプロジェクト以外の並べ替え、位置の振り直しの方式、`docs/openapi.yaml` の応答スキーマの具体化（説明文のみ直す）、並べ替えの前の読みのトランザクション化。

9. **応答の意味が変わることの互換。** `PUT /api/backlog/order` を呼ぶのは、このリポジトリのフロント（`api-board.ts`）だけで、フロントとバックエンドは同じイメージで同時にデプロイされる。API キーや Basic 認証でも通る経路だが、外部の呼び出し側は知られていないので、変更分への変更は受け入れる（`docs/openapi.yaml` の説明に明記する）。古いバンドルのまま開いているタブは、応答の一部だけで一覧を置き換えて、次のライブ更新まで表示が欠けうる。これは受け入れる。フロントの差し替えは、全件が返ってきても正しく動く形（ID が一致するものを差し替えるだけ）にして、デプロイの順序に依存しないようにする。`api-board.ts` の型の隣に「変更分」と書く。

## 完了条件

- (a) ハンドラ: 非表示のカードが応答に含まれない。位置の変わったカードだけが応答に入り、変わらなければ `{"items": []}`（`memoryRepo` が変更分を返す形で固定）。
- (b) リポジトリ（MySQL）: `ReorderBacklog` が、位置が変わった行だけを新しい位置の昇順で返す。まったく変わらないときは空で、変更分の読みも `UPDATE` も走らない（`TestReorderBacklogQueryCountNearConstantMySQL` の期待値を、変更なし・ありの両方、具体的な件数で直す）。戻り値が全件であることを前提にしていた既存のテスト（`card_order_pr_links_integration_test.go:163` と `backlog_integration_test.go:207`）は、`Backlog`／`BacklogForProject` で読み直してから検査する（`card_lock_integration_test.go` と `project_integration_test.go` は戻り値を使っていないので変えない）。`handler_test.go:1974` の一覧の形の検査は、位置が変わる並べ替えに直す。
- (c) ハンドラが事前の読みで `repo.Backlog` と `repo.GetItem` を呼ばず、`BacklogOrder` を 1 回だけ呼ぶ（呼び出しを数えるフェイクで固定）。
- (d) ロックの範囲: 別のトランザクションが、位置の変わらないカードの行を `FOR UPDATE` で持っていても、`ReorderBacklog` が `innodb_lock_wait_timeout` より十分短い時間（数秒）で完了する。`FOR UPDATE` を戻す変異で、このテストが失敗する。
- (d2) `UpdateItem`（タイトルのみ）と並べ替えが重なっても、更新の喪失がない（MySQL、決定的）。(i) 別のトランザクションが位置の変わる行を `FOR UPDATE` で持っている間に `ReorderBacklog` を走らせ、並べ替えが待つこと、解放後に完了して位置が並べ替え後になることを確かめる。(ii) 並べ替えの `UPDATE` を未コミットで持つトランザクションがある間に `UpdateItem`（タイトルのみ）を走らせ、解放後にタイトルが新しく、位置が並べ替え後であることを確かめる。
- (e) 並行・デッドロックの既存のテスト（`card_lock_integration_test.go` の `TestCardWritesDoNotDeadlockMySQL` と `TestCardWritersQueueOnTheAllColumnsLockMySQL`、`backlog_integration_test.go` の並行のテスト）が通る。
- (f) フロント: 差し替えの純粋関数の 5 つのケース（空の応答、一部だけの応答、応答前に `items` が変わっていた場合、全件が返ってきた場合、応答にだけある ID）を `backlog-reorder-merge.spec.ts` で、成功時の配線（変更分だけが返っても一覧が全件のまま、キャッシュにも全件）を `backlog-cached-return.spec.ts` のコンポーネントのテストで固定し、既存のテストが通る。
- (g) 決めたこと 7 の文書とコメントが、実装と一致する。ロックの範囲についての決めたこと 3 とコードのコメントが一致する。
- (h) 変異: 応答を全件に戻す、`GetItem`／`Backlog` の事前の呼び出しを戻す、`FOR UPDATE` を戻す、`UpdateItem` の行ロックの前に通常の `SELECT` を足す、フロントを全置換に戻す、ACL エントリを無条件に読む、のそれぞれで、対応するテストが失敗する（一度だけ確かめる。コミットしない）。

## 気をつける知見

L-7863（変異で固定）、L-974（OpenAPI の整合）、L-310（コメントと名前を移し終える）、L-060（配線）。
