# セッション ID ハッシュ＋期限切れ削除（#175）実装プラン

**Goal:** Cookie は生 ID、DB は SHA-256 hex のみ。既存行は 1 回限り全削除。ログイン機会削除＋`POST /api/sessions/purge`。

**Design:** `docs/superpowers/specs/2026-11-29-card175-session-id-hash-design.md`

**Lessons:** ログに生 ID を出さない / `DeleteSessionsForUser` は維持 / テストは hash 照合まで届く入力

---

### Task 1: ハッシュヘルパと Create/Lookup/Delete（Task 5 と同一バッチで seed を直す）

**Files:** `backend/internal/kanban/user.go`, `users_memory_test.go`, `mysql_test.go`（SELECT 検証）, Task 5 の seed ファイル

- [x] `sessionIDHash(raw string) string`（crypto/sha256 + hex、Trim なし）
- [x] MySQL `CreateSession`: INSERT は hash、戻り `Session.ID` は raw
- [x] `UserBySessionID` / `DeleteSession`: 引数を hash して照合
- [x] memory 同様（map キー = hash）。**map 直書きは Task 5 と同時必須**（単独マージで赤になる）
- [x] テスト: raw 成功・永続キー ≠ raw・**別の有効 64 hex raw** で 401・**hash 文字列を Cookie 直打ち**で 401
- [x] `DeleteSession`（logout 経路）が hash 経由で消えること
- [x] `DeleteSessionsForUser` が user_id で消える回帰（hash 不要）
- [x] MySQL: `SELECT id FROM sessions` が raw と不一致（hash）であること

### Task 2: 1 回限りの全削除マイグレーション

**Files:** `users_migrate.go`, `cmd/server` 起動, `mysql_test.go`, `users_migrate_test.go`

- [x] テーブル `session_id_hash_v1 (applied_at DATETIME(6) NOT NULL)`
- [x] `EnsureSessionIDsHashed`: CREATE IF NOT EXISTS → TX でマーカー無なら DELETE sessions + INSERT マーカー。失敗は error 返却（起動失敗）
- [x] 呼び出し: `InitializeSessions` の直後（main と mysql_test。Ensure → seed）。seed（`auth_seed_test.go`）は Task 5 で hash 化。それまで mysql 統合が赤でも Task 1+5 同バッチで解消
- [x] テスト用 DROP に `session_id_hash_v1` を含める（`dropUsersTables` 等）
- [x] テスト: 1 回目で行削除＋マーカー、2 回目は新形式行が残る。Ensure 失敗経路は可能なら単体で

### Task 3: PurgeExpiredSessions とログイン機会削除

**Files:** `user.go`（MySQL）, `model.go`, `users_memory_test.go`（memory 本体）, `handler_test.go`（no-op stub のみ・Trash 流儀でも可）, `auth_handler.go`, `auth_handler_test.go`, `wiring_test.go`

- [x] `PurgeExpiredSessions(ctx, now time.Time) (int64, error)` — **now は呼び出し側が渡す**（Trash の内部 Now とは違う。ジョブ handler は `time.Now().UTC()` を渡す）
- [x] Repository + memory 実装 + handler_test / wiring stub
- [x] login: `CreateSession` 成功後に同じ `now` で呼び出し、失敗はログのみ（**生 ID／Cookie をログに出さない**）。ログインは 200
- [x] テスト: `expires_at == now` は削除、`expires_at > now` は残る。purge 失敗でも login 200（auth_handler_test）

### Task 4: `POST /api/sessions/purge` と Scheduler 文書

**Files:** `handler.go`, `auth_middleware.go`, sessions purge handler, `auth_handler_test.go`, `openapi.yaml`, `docs/api.md`, `scripts/check-openapi-routes.py`（**SCHEDULER_EXEMPT と EXEMPT の両方**）, `csrf_origin_test.go`, `ensure-sessions-purge-scheduler.sh`, `deploy-gcp.sh`, `.env.example`, `SECURITY.md`, `README.md`

- [x] ルート登録・`requireJobRunnerAuth`・sessionExempt・SCHEDULER_EXEMPT・**EXEMPT**・csrf ジョブ一覧（**3→4**）
- [x] ensure スクリプト cron **03:20 Asia/Tokyo**。deploy 案内は「必須ではないがログイン稀な環境では推奨」
- [x] テスト: scheduler token なし 403、あり 200＋`{purged:n}`（trash 同型）

### Task 5: 既存テスト seed の hash キー化

**Files:** `handler_test.go`, `auth_seed_test.go`, grep `sessions[` と `sessions[sess`

- [x] `seedSession` ヘルパ推奨（キー = hash(raw)、Cookie は raw）
- [x] Cookie は引き続き `HandlerTestSessionID`（raw）
- [x] 検証: `go test ./internal/kanban/ -count=1` および Repository 変更で壊れる `./cmd/server`（wiring_test）
