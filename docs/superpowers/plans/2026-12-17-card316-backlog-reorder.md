# #316 バックログの並べ替えの読みとロックを減らす（実装プラン）

設計書: `docs/superpowers/specs/2026-12-17-card316-backlog-reorder-design.md`。気をつける知見: L-7863、L-974、L-310、L-060、L-744（ロック待ちのあとのスナップショット）。

確認のコマンド（各タスクの終わり。DSN なし）:
```sh
test -z "$(gofmt -l backend/internal/kanban/backlog.go backend/internal/kanban/handler.go backend/internal/kanban/handler_test.go)" && cd backend && go build ./... && go vet ./... && go test ./internal/kanban -run 'Backlog|Reorder|Routes'
```
MySQL のテストは `docker start scrum-queue-mysql` のあと `KANBAN_TEST_DSN='scrum:scrum_dev@tcp(127.0.0.1:3399)/scrumboard_numbering_test?parseTime=true'` をつけて流す。基準は main の既存の失敗 33 件（`scratchpad/c329/base.txt`）で、失敗の名前を比べる。フロントは `cd frontend && npm test -- --watch=false`（個別は `-- --watch=false --include src/app/backlog.spec.ts`）と `npm run build`（`lint` というスクリプトは無い）。

コミットの順: タスク 1（インターフェースの足場とテスト）、タスク 2（リポジトリ）、タスク 3（ハンドラ）、タスク 4（フロント）、タスク 5（文書）。タスク 1 の終わりは新しいテストだけが赤（アサーションの失敗。ビルドは通る）、タスク 2 の終わりはハンドラの新しいテスト（設計書の (c)）だけが赤で、タスク 3 で緑になる。赤のままコミットしない: タスク 1〜3 は 1 つのコミットにまとめる（`perf(kanban): 並べ替えの応答を変更分にし、読みとロックを減らす`）。

## タスク 0: ロックの洗い出し（実装の前）
- [ ] `grep -rn "FROM items.*FOR UPDATE\|UPDATE items" backend/internal/kanban/*.go`（`_test.go` 除く）で、カード行をロック・更新する全経路を列挙する。全列ロックを取る経路と、取らない経路（`UpdateItem` のタイトル・説明のみ、`UpdateItemACL`、添付、`ensureActiveItemForWrite`、`lockSprintMemberStates`、履歴の baseline、ほか）に分け、取らない経路が「行ロックを持ったまま全列ロックを待たない」「複数行は id 昇順」であることを確かめる。結果を設計書の決めたこと 3 に表で足し、例外があれば設計を直す。
- [ ] `UpdateItem` が行ロックの前に一貫読み取りをしないことを、コード（`repository.go` の switch と `FOR UPDATE` の順）で確かめる。

## タスク 1: 足場とテスト（失敗を確かめる）
- [ ] `model.go` の `Repository` に `BacklogOrder(context.Context) ([]Item, error)` を足す。`memoryRepo` に `backlogOrderCalls`（`getItemCalls`・`backlogCalls` と同じ形のカウンタ）と、旧挙動と同じ結果（バックログの全カードを位置順）を返すスタブの `BacklogOrder` を足す。`MySQLRepository` には、`BacklogForProject` を呼ぶだけの仮の実装を足して、ビルドを通す（タスク 2 で置き換える）。`Repository` を満たすテストの fake は `*memoryRepo` を埋め込んでいるので、個別の配線は要らない。
- [ ] `backlog_handler_test.go`: 位置が変わったカードだけが返ること（4 件のうち隣り合う 2 件の入れ替えで 2 件、新しい位置の昇順）、変わらない並べ替えは `{"items": []}`、非表示のカードを挟んだ場合に応答へ非表示が含まれないこと。
- [ ] 呼び出しを数えるテスト: `reorderBacklog` が `repo.Backlog` と `repo.GetItem` を呼ばず（`backlogCalls`、`getItemCalls` が 0。`memoryRepo.ReorderBacklog` の内部で `Backlog` を呼ばない作りにする）、`BacklogOrder` を 1 回だけ呼ぶこと。
- [ ] `backlog_integration_test.go`（MySQL）: (1) `ReorderBacklog` の戻り値が位置の変わった行だけ（4 枚のうち隣り合う 2 枚の入れ替えで 2 件、位置の昇順。まったく変わらなければ空）。(2) (d) 位置の変わらないカードを別トランザクションが `FOR UPDATE` で持っていても、`ReorderBacklog` が数秒以内に終わる。holder は `lockColumnRows` を取らず、その 1 行だけを `SELECT ... FOR UPDATE` し、`defer Rollback`。完了の判定は `go func` と `select` の `time.After`（数秒）で行い、コンテキストのタイムアウトや `innodb_lock_wait_timeout`（既定 50 秒）に頼らない。逆の確認として、位置が変わる行を holder が持つときは、`Innodb_row_lock_current_waits`（`TestCardWritersQueueOnTheAllColumnsLockMySQL` と同じ手法）で並べ替えが待っていることを確かめ、解放後に完了して位置が並べ替え後になること。(3) (d2)(ii) 並べ替えの `UPDATE` を未コミットで持つトランザクションがある間に `UpdateItem`（タイトルのみ）を走らせると待ち、解放後にタイトルが新しく位置が並べ替え後であること。
- [ ] 全件の戻り値を前提にしている既存のテストを、読み直してから検査する形に直す: `card_order_pr_links_integration_test.go:163` は `BacklogForProject`（または `Backlog`）で読み直してから `assertLinkedCards`、`backlog_integration_test.go:207` は読み直してから `updated_at` を検査（位置が変わらないカードも対象に入れる）。`card_lock_integration_test.go` と `project_integration_test.go` は戻り値を使っていないので、変えない。
- [ ] 実装前のコードで、新しいテストがアサーションで失敗することを確かめる（(d2)(i) と逆の待ちの確認は、実装前から通ってよい）。

## タスク 2: リポジトリ
- [ ] `backlog.go`: `MySQLRepository.BacklogOrder`（アクティブなプロジェクトのバックログ（削除・アーカイブを除く）を、`id, view_access, edit_access, created_by_user_id` だけで `backlog_position, id` の順に）。仮の実装を置き換える。`memoryRepo.BacklogOrder` を同じ振る舞い（ACL の 3 項目だけを持つ `Item`）にする。
- [ ] `ReorderBacklog`: 設計書の決めたこと 4 の手順にする。`lockProjectCards` を外し、`lockBacklogPositions` を `FOR UPDATE` なしの `readBacklogPositions` に直し、そのキーで `sameItemIDSet` を確かめる。変更分は id 昇順に並べてから `UPDATE` を組み立てる。0 件なら `UPDATE` も変更分の読みも行わず `[]Item{}` を返す。あれば、変更した ID だけを `listBacklogCards`（ID の絞り込みを引数に取る形に直し、既存の呼び出しは全件のまま）で読み、位置の昇順で返す。
- [ ] `noteMeasured`: 全列ロック、`resolvedActive`、位置の `SELECT`、`UPDATE`、変更分の読み（`listBacklogCards` の中の `attachPRURLs` などは数えない。呼び出し側で 1 回）の各文のあとに 1 回ずつ置く。変更なし = 3、変更あり = 5。
- [ ] `TestReorderBacklogQueryCountNearConstantMySQL`: 変更あり（20 件と 80 件の反転で `assertMeasuredSQLNearConstant`）、変更なし（`count80 - 2` ではなく、具体的に 3）の期待値を直し、理由をコメントに書く。
- [ ] `memoryRepo.ReorderBacklog`: `m.Backlog` を呼ばない。位置を書く前に現在位置と比べ、変わった行だけを一覧の形（`boardListShaped` と同じ形）で作り、新しい位置の昇順で返す。変更が 0 件なら `[]Item{}`。
- [ ] コメント: `ReorderBacklog` の冒頭のロックのコメントを、設計書の決めたこと 3 の内容に書き直す。`UpdateItem` の行ロックの前に一貫読み取りを足さない旨のコメントを `repository.go` に足す。`sql_measure.go` の手順の説明と、`backlog_migration.go:81` の「ReorderBacklog と同じ」の記述を実態に合わせる。

## タスク 3: ハンドラ
- [ ] `reorderBacklog`: `expandBacklogWithHidden` を `BacklogOrder` と、制限つきのカードだけの ACL エントリの読みに替える（`requireEditOnLoadedItems` で編集権限を確かめる）。`requireEditOnItemIDs` は `sprint_handler_helpers.go` からも使われるので残す。応答は、`ReorderBacklog` の戻り値を `filterBoardItems` に通した変更分。
- [ ] 確認コマンドと、MySQL ありの `TestReorderBacklog*`、`TestCardWritesDoNotDeadlockMySQL`、`TestCardWritersQueueOnTheAllColumnsLockMySQL`、`backlog_integration_test.go` の並行のテストが通る。

## タスク 4: フロント
- [ ] `frontend/src/app/backlog.ts`: 成功時、`res.items` で全体を置き換えず、応答時点の `this.items()` の同じ ID のカードを差し替える（純粋関数に切り出す）。`rememberBacklogCache` には差し替え後の配列を渡す。`api-board.ts` の型の隣に「変更分」とコメントする。
- [ ] 純粋関数の spec（`backlog.spec.ts`）: 空の応答で並びが変わらない、一部だけの応答で差し替わる、応答前に `items` が変わっていた場合に応答時点の一覧を基準にする、全件が返ってきても正しい、応答にだけある ID は無視する。
- [ ] 既存のテストの確認: `backlog.spec.ts` の 1379・1500 行付近（`reorderBacklog` のモックが元の並びを返す）と `backlog-cached-return.spec.ts:204`（モックが全件を返す）が、全置換から差し替えへの変更で、ドラッグ後の並びを期待どおりにアサートしているか確かめ、必要なら直す。
- [ ] `cd frontend && npm test -- --watch=false` と `npm run build` が通る。

## タスク 5: 文書と全体の検証
- [ ] `docs/openapi.yaml` の `/api/backlog/order` の説明を「変更分だけ。応答が空の配列のことがある」に直す。`docs/verification.md` の 84 行（応答の重複・欠落）と 102 行（統合前の `ReorderBacklog` の説明）を実態に合わせる（`docs/api.md` に `/api/backlog/order` の記述は無いので、変えない）。`grep -rn "lockProjectCards\|lockBacklogPositions\|主キー順" backend docs` の残りが、実態と合っていることを確かめる。`python3 scripts/check-openapi-routes.py` が通る。
- [ ] 変異（一度だけ。コミットしない）: `readBacklogPositions` に `FOR UPDATE` を戻す → (d) の待たない確認が失敗する。応答を全件に戻す → (a) が失敗する。`GetItem`／`Backlog` の事前の呼び出しを戻す → (c) が失敗する。`UPDATE` の id 昇順の整列を外しても失敗しない場合は、その理由（MySQL が主キーの昇順に走査する）をコメントに書く。
- [ ] `go vet ./...`、`go test ./...`（DSN なし・あり。基準と比較）、フロントのテスト。
