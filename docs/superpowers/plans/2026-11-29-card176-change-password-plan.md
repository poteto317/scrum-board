# 本人パスワード変更（#176）実装プラン

**Goal:** Cookie 必須の `POST /api/auth/change-password` と settings UI。成功時は全セッション削除＋新 Cookie。admin 自己 PATCH も同規則。

**Design:** `docs/superpowers/specs/2026-11-29-card176-change-password-design.md`

**Lessons:** L-896 / L-1001 / L-085 / L-017 / L-213 / L-974。#175 後の session hash 前提（main 取り込み済みであること）。

---

### Task 1: Repository `ChangeOwnPassword` + 文言

**Files:** `model.go`, `user.go`（`ErrCurrentPassword` もここ）, `users_memory_test.go`, `handler_test.go`（stub）, `auth_middleware.go`（`msgCurrentPassword` のみ）

- [x] `ChangeOwnPassword(ctx, userID, currentPassword, newPassword, now) (User, Session, error)`
- [x] TX: ユーザー FOR UPDATE → bcrypt 現パス（失敗は `ErrCurrentPassword`。L-085: 短絡せず常に compare）→ `validatePasswordAssignment(new)` → hash 更新 → `DELETE sessions WHERE user_id=?` → commit → `CreateSession`
- [x] memory 同型。handler_test stub は呼び出し可能実装
- [x] 定数: `msgCurrentPassword` = `現在のパスワードが正しくありません。`（401）
- [x] `failUserWrite` / auth fail で `ErrCurrentPassword` → 401 + `msgCurrentPassword`
- [x] 単体: 成功で旧 session 消え新 session raw で lookup 可／現パス誤りで **hash 不変かつ既存 session 残存**／他ユーザー session 無影響／AUTH 同値拒否／同一 new=current 成功／空白含有（Trim しない）／現パス誤りでも bcrypt 1 回（構造テスト）

### Task 2: `POST /api/auth/change-password` handler

**Files:** `auth_handler.go`, `handler.go`, `auth_handler_test.go`（本 API のテストはここに追加。新ファイルは作らない）

- [x] **Cookie セッション必須:** `sb_session` Cookie が無い／無効なら 401（`withSessionAuth` だけでは Basic でも通るため、ハンドラ先頭で Cookie 由来のセッションを要求）
- [x] limiter: `h.loginAttempts`、キーは **`strings.ToLower(actor.LoginName)` + `clientIP(r)`**。順序: Allow →（入力検証の 400 では RecordFailure しない）→ 現パス検証成功なら **RecordSuccess を CreateSession 前** → 失敗のみ RecordFailure
- [x] 空の `currentPassword` / `newPassword`: **400** `msgUserInvalid`（自己 PATCH の欠落 401 と区別）
- [x] 成功: `setSessionCookie` + 200 Public
- [x] Origin/Content-Type: 既存 `withOriginGuard` 継承。`csrf_origin_test` に path 追加
- [x] テスト: 成功・旧 Cookie 401・現パス誤り 401・空入力 400・AUTH 同値 400・429・Basic のみ（Cookie 無し）401

### Task 3: admin 自己 PATCH

**Files:** `users_handler.go`, `users_handler_test.go`（または既存 users テスト）

- [x] `id == actor.ID && password != nil` → body `currentPassword` 必須（欠落・誤りは 401）→ `ChangeOwnPassword` → Set-Cookie（`UpdateUser` のみにしない）
- [x] 他人 password → 既存 `UpdateUser`（再発行なし）。余分な `currentPassword` は無視
- [x] member の self PATCH password → 403 のまま
- [x] テスト: 自己欠落 401／自己成功で新 Cookie／他人リセットで対象セッション全消・応答 Cookie なし／他人+余分 currentPassword でも成功

### Task 4: OpenAPI・SECURITY・api.md

**Files:** `docs/openapi.yaml`, `docs/api.md`, `SECURITY.md`, `scripts/check-openapi-routes.py`

- [x] POST change-password（Cookie・401/400/429）。**EXEMPT には入れない**（セッション必須）。check-openapi はルート追加の同期のみ確認
- [x] PATCH users 自己 password の `currentPassword`・Set-Cookie
- [x] SECURITY: 本人変更・セッション無効・limiter 共有（L-213）

### Task 5: Frontend settings

**Files:** `frontend/src/app/settings.ts`, `settings.html`, `api.ts`, 必要なら styles

- [x] `changePassword(current, new)` → POST（JSON。Trim しない）
- [x] フォーム（現在／新規／確認）。確認不一致は FE のみ
- [x] 成功メッセージ／API message 表示
- [x] member でもセクション可視（`authGuard` のみで到達可であることを確認）

### Task 6: 検証

- [x] main が #175（session hash）を含むことを `git log` / `sessionIDHash` 有無で確認
- [x] `cd backend && go test ./internal/kanban/ -count=1`
- [x] FE: `npm test` またはプロジェクト既定の lint（あれば）
- [x] 手動チェックリスト: settings から変更 → 他 Cookie／端末で 401 → 当端末は継続
