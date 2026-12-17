# #316 バックログの並べ替えの読みとロックを減らす（実装プラン）

設計書: `docs/superpowers/specs/2026-12-17-card316-backlog-reorder-design.md`。気をつける知見: L-7863、L-974、L-310、L-060。

各タスクの終わりの確認（DSN なし）:
```sh
test -z "$(gofmt -l backend/internal/kanban/backlog.go backend/internal/kanban/handler.go backend/internal/kanban/item_acl_handler.go)" && cd backend && go build ./... && go vet ./... && go test ./internal/kanban -run 'Backlog|Reorder|Routes'
```
MySQL のテストは `docker start scrum-queue-mysql` のあと `KANBAN_TEST_DSN='scrum:scrum_dev@tcp(127.0.0.1:3399)/scrumboard_numbering_test?parseTime=true'` をつけて流す（基準は main の既存の失敗 33 件。比較する）。

## タスク 1: バックエンドのテストを先に書く（失敗を確かめる）
- [ ] `backlog_handler_test.go`: 位置が変わったカードだけが返ること（4 件のうち隣り合う 2 件の入れ替えで 2 件）、変わらない並べ替えは `{"items": []}`、非表示のカードを挟んだ場合に応答へ非表示が含まれないこと、位置は新しい順序のものであること。
- [ ] 呼び出しを数える fake（`memoryRepo` を埋め込んだ型）で、`reorderBacklog` が `Backlog` と `GetItem` を呼ばず、`BacklogOrder` を 1 回呼ぶことを固定する。
- [ ] `backlog_integration_test.go`（MySQL）: 戻り値が変更分だけであること。別のトランザクションが位置の変わらないカードの行を `FOR UPDATE` で持っていても、`ReorderBacklog` が（タイムアウト付きで）終わること。
- [ ] 既存の `ReorderBacklog` の戻り値を全件として期待している箇所（`backlog_integration_test.go` の 99・207 行付近、`card_order_pr_links_integration_test.go` の 163 行付近、`card_lock_integration_test.go`）を、変更分に合わせて直す下書きを作る（実装後に通す）。
- [ ] `backlog_integration_test.go`（MySQL）: 設計書の (d2)。(i) 別トランザクションが位置の変わる行を `FOR UPDATE` で持つ間、並べ替えが待ち、解放後に完了して位置が並べ替え後。(ii) 並べ替えの `UPDATE` を未コミットで持つトランザクションがある間、`UpdateItem`（タイトルのみ）が待ち、解放後にタイトルが新しく位置が並べ替え後。
- [ ] 実装前のコードで、新しいテストが失敗する（実装前から通るべき (d2) は通る）ことを確かめる。

## タスク 1.5: ロックの洗い出し（実装の前）
- [ ] `grep -rn "FROM items.*FOR UPDATE\|UPDATE items" backend/internal/kanban/*.go`（`_test.go` 除く）で、カード行をロック・更新する全経路を列挙する。全列ロックを取る経路、取らない経路（`UpdateItem` のタイトル・説明のみ、`UpdateItemACL`、添付、`ensureActiveItemForWrite`、`lockSprintMemberStates`、履歴の baseline、ほか）に分け、取らない経路が「行ロックを持ったまま全列ロックを待たない」「複数行は id 昇順」であることを確かめる。結果を設計書の決めたこと 3 に表で足す。見つかった例外があれば設計を直す。
- [ ] `UpdateItem` が行ロックの前に一貫読み取りをしないことを、コードで確かめる（`repository.go` の `UpdateItem` の switch と `FOR UPDATE` の順）。

## タスク 2: リポジトリ
- [ ] `model.go` の `Repository` に `BacklogOrder(context.Context) ([]Item, error)` を足す。`backlog.go` に `MySQLRepository.BacklogOrder`（アクティブなプロジェクトのバックログを、`id, view_access, edit_access, created_by_user_id` の列で `backlog_position, id` 順に）。`memoryRepo` にも同じ振る舞いで実装する。
- [ ] `ReorderBacklog`: 変更分の `UPDATE` は id の昇順に並べてから組み立てる。`lockProjectCards` の呼び出しをやめ、`lockBacklogPositions` を `FOR UPDATE` なしの読みにして（名前を `readBacklogPositions` に直す）、その結果のキーで `sameItemIDSet` を確かめる。位置が変わった行が 0 件なら、`UPDATE` も変更分の読みも行わず、空の配列を返す。あるなら、変更分の ID だけを `listBacklogCards`（ID の絞り込みつきに直す）で読んで返す。`noteMeasured` は、各文のあとに今までどおり置く。
- [ ] `ReorderBacklog` の冒頭のロックのコメントを、設計書の決定 3 の内容（全列の行ロックを残す理由、カード行は更新する行だけ）に書き直す。`memoryRepo.ReorderBacklog` も変更分を返す。
- [ ] `TestReorderBacklogQueryCountNearConstantMySQL` の期待値（変更なしのとき `count80 - 1`）を、実装に合わせて直し、理由をコメントに書く。

## タスク 3: ハンドラ
- [ ] `reorderBacklog`: `expandBacklogWithHidden` を `BacklogOrder` と、制限つきのカードだけの ACL エントリの読みに替える。送られた ID の編集権限は `requireEditOnLoadedItems` で確かめ、`requireEditOnItemIDs` は、他に使う箇所が無ければ削除する（`grep` で確認）。応答は、`ReorderBacklog` の戻り値を `filterBoardItems` に通した変更分。
- [ ] `go test ./internal/kanban` と MySQL ありで、`TestReorderBacklog*`、並行・デッドロックのテストが通る。

## タスク 4: フロント
- [ ] `frontend/src/app/backlog.ts`: 成功時、`res.items` で全体を置き換えず、手元の並びの同じ ID のカードを差し替える（純粋関数に切り出して単体テストする）。`rememberBacklogCache` も差し替え後の並びで。
- [ ] `backlog.spec.ts` / `api.spec.ts`: 変更分のマージ（空の応答で手元の並びのまま・一部だけの応答・応答前に `items` が変わっていた場合・全件が返ってきても正しい・未知の ID は無視）。`api-board.ts` の型の隣に「変更分」とコメントする。
- [ ] `cd frontend && npm test`（または既存の検証コマンド）と lint が通る。

## タスク 5: 文書と全体の検証
- [ ] `docs/openapi.yaml` の `/api/backlog/order` の説明を「変更分だけ」に直す。`docs/api.md` と `docs/verification.md` の記述を合わせる。`python3 scripts/check-openapi-routes.py` が通る。
- [ ] 変異: `lockBacklogPositions` を `FOR UPDATE` に戻す、応答を全件に戻す、`GetItem` の事前呼び出しを戻す、`Backlog` の事前呼び出しを戻す、のそれぞれで、対応するテストが失敗することを確かめる（コミットしない）。
- [ ] `go vet ./...`、`go test ./...`（DSN なし・あり。基準と比較）、フロントのテスト。
