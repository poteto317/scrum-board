# 入口 Basic と同じパスワード拒否（#174）実装プラン

**Goal:** Create/Update で `AUTH_PASSWORD` と同値のパスワードを拒否する（L-1001 の変更経路）。

**Design:** `docs/superpowers/specs/2026-11-29-card174-reject-edge-basic-password-design.md`

**Lessons:** L-1001 / L-017（値をエラーに出さない） / L-174（拒否テストが手前検査で止まらない）

---

### Task 1: 共有ヘルパと sentinel

**Files:** `backend/internal/kanban/user.go`, `users_handler.go`

- [x] `ErrPasswordEqualsEdgeBasic` を追加
- [x] `passwordEqualsEdgeBasic(password, getenv) bool` — `AUTH_PASSWORD` 空なら false。非空は **Trim なし** の `==`
- [x] `rejectPasswordIfEqualsEdgeBasic(...) error` — 一致時 `ErrPasswordEqualsEdgeBasic`
- [x] `adminSeedCreds` の比較を `passwordEqualsEdgeBasic` に寄せる（拒否は従来どおり `ErrAuthSeed`。CRUD sentinel と混ぜない。既存シードテスト維持）
- [x] `failUserWrite`: 400 + 固定文 **`入口の Basic 認証と同じパスワードは使えません。`**

### Task 2: Create/Update に組み込み

**Files:** `user.go`（`validateUserCreate` + MySQL `UpdateUser`）, `users_memory_test.go`（memory `UpdateUser` のみ）

- [x] **Create:** `validateUserCreate` の長さ検査の直後に `rejectPasswordIfEqualsEdgeBasic(in.Password, os.Getenv)`（memory Create は触らない）
- [x] **Update:** 長さ検査の直後、MySQL と memory の両方で同じ reject を呼ぶ

### Task 3: テストと文書

**Files:** `users_handler_test.go` または専用テスト, `docs/openapi.yaml`, `SECURITY.md`

- [x] `t.Setenv("AUTH_PASSWORD", …)` は `MinPasswordLength` 以上（L-174）
- [x] Create / PATCH 同値 → HTTP 400 と固定 message、ボディに平文なし。リポジトリ直呼びなら `errors.Is(..., ErrPasswordEqualsEdgeBasic)`
- [x] 異値成功、`AUTH_PASSWORD` **空**で成功
- [x] シード既存（`users_migrate_test` 等）が通ることを確認
- [x] OpenAPI POST/PATCH `/api/users` の 400 説明に本拒否を追記
- [x] `SECURITY.md` に CRUD 拒否を短く追記
- [x] `go test ./internal/kanban/ -count=1`（関連パッケージ）
