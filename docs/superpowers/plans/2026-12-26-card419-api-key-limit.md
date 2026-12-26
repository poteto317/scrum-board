# #419 API キーの本数の上限 実装プラン

設計: [2026-12-26-card419-api-key-limit-design.md](../specs/2026-12-26-card419-api-key-limit-design.md)

気をつける知見: L-1492（件数と合計の上限）。

### Task 1: 上限と、古い失効行の削除

- [x] `backend/internal/kanban/api_key_limit.go`: `maxAPIKeysPerPerson`（20）、`keptRevokedAPIKeys`（20）、`ErrAPIKeyLimit`、`checkAPIKeyRoom(role, active)`、`lockAPIKeyRoom(ctx, tx, userID)`、`pruneRevokedAPIKeys(ctx, tx, userID)`
- [x] `api_key.go` の `createAPIKey` を 1 つのトランザクションにし、`lockAPIKeyRoom` → `pruneRevokedAPIKeys` → `INSERT` の順に行う
- [x] `http_transport.go` の `fail` で、409 と `api_key_limit` を返す
- [x] テスト用のメモリの実装（`users_memory_test.go`）を同じ決まりにする

### Task 2: テスト（`api_key_limit_test.go`。MySQL とメモリの両方）

- [x] 20 本目は通り、21 本目は、全プロジェクト用も限定も断る。ほかの人と管理者は断らない。1 本失効すると、また発行できる
- [x] 発行と失効を繰り返しても、失効した行が増え続けない。新しい行、有効なキー、ほかの人の行は残る
- [x] 残り 2 本のときに 8 件を同時に発行しても、20 本を超えない（MySQL）
- [x] 削除したプロジェクトの限定キーも数える。1 回に消すのは 100 行まで（MySQL）
- [x] ほかの処理が `projects` をロックしていても、限定キーの発行は待たない（MySQL）
- [x] HTTP で 409、`code`、文を返し、監査ログに発行を残さない
- [x] 実装を 1 か所ずつ壊して、テストが落ちる（`FOR UPDATE` を消す、`projects` をロックする、並び順を逆にする、有効なキーも消す、ほかの人の行も消す、管理者も断る、失効も数える、消さない）

MySQL のテストは、使い捨ての `scrumboard_numbering_test` を `KANBAN_TEST_DSN` に指定して `go test ./internal/kanban` で動かす（指定しないと飛ばされるので、`-v` の結果に SKIP が無いことを見る）。

### Task 3: 文書

- [x] `README.md`、`docs/api.md`、`docs/openapi.yaml`（2 つの発行の 409）、`SECURITY.md`、`docs/verification.md`
