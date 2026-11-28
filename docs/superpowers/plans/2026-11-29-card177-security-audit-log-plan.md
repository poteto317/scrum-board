# セキュリティ監査ログ（#177）実装プラン

**Goal:** ログイン試行と権限変更を slog 構造化イベントで Cloud Logging 検索可能にする（秘密なし）。

**Design:** `docs/superpowers/specs/2026-11-29-card177-security-audit-log-design.md`

**Lessons:** L-017 / L-027 / L-029 / L-095 / L-213

---

### Task A1: `securityAudit` ヘルパ

**Files:** `backend/internal/kanban/security_audit.go`, `security_audit_test.go`

- [x] `securityAudit(level slog.Level, event, outcome string, attrs ...any)` — 常に `event`+`outcome`（`msg` は定数 `"security audit"`）
- [x] msg はヘルパ内の固定定数（呼び出し側は渡さない）

### Task A2: `auth.login`

**Files:** `auth_handler.go`, `auth_middleware.go`, `security_audit_auth_test.go`

- [x] `verifyCredentials(r, limiter, loginName, password, authMethod string, now)` — failure/locked のみ Warn（L-095）。成功はログしない
- [x] 呼び出し: `login`→`"login"`、`userFromBasicAuth`→`"basic"`（両ファイル更新）
- [x] `login`: 空→failure；CreateSession 成功後→success；失敗→ログなし
- [x] テスト: success/failure/locked、basic failure/locked（L-095 対）、basic 成功で増えない、login_name 小文字、パスワード不在（L-017/L-029）、CreateSession 失敗で非出力

### Task B1: `user.create` / `user.update`

**Files:** `users_handler.go`, `auth_handler.go`, テスト

- [x] createUser 201 → `user.create`
- [x] patchUser（他人／非 password 自己）: `GetUser` で差分、権限系変更時のみ 1 行 `user.update`
- [x] **パスワード成功の監査は `changeOwnPasswordAndReissue` 内のみ**（自己 PATCH は二重にしない）。他人 password は UpdateUser 成功後に `password_changed`
- [x] displayName のみ・同一 role → なし

### Task B2: ACL + AI credits + SECURITY

**Files:** `item_acl_handler.go`, `ai_credits_handler.go`, `SECURITY.md`, テスト

- [x] patchItemACL / putAICredits 成功イベント＋テスト
- [x] SECURITY 監査節を**追加**（既存 change-password / limiter の L-213 文言は残す）

### Task C: 検証

- [x] `go test ./internal/kanban/ -count=1`
- [ ] 手動: login failure/success と 1 件の権限イベント
