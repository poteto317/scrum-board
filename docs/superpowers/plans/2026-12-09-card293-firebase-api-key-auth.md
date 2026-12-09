# #293 実装プラン: Firebase + API キー認証（MVP）

設計: `docs/superpowers/specs/2026-12-09-card293-firebase-api-key-auth-design.md`

知見: L-029, L-1001, L-1452, L-974, L-085, L-095, L-213

## Task 1 — DB

- [x] `users.firebase_uid`（NULL UNIQUE）と `user_api_keys` を migrate + `001_schema.sql`
- [x] Repository: `UserByFirebaseUID`, `CreateAPIKey`, `ListAPIKeys`（revoked 除外）, `RevokeAPIKey`, `UserByAPIKeyHash`, `TouchAPIKeyLastUsed`
- [x] `firebase_uid` の更新は既存 `UserPatch` + `UpdateUser` に `FirebaseUID` を足す（専用 Setter は作らない）
- [x] `key_prefix` = 平文先頭 12 文字。hash = SHA-256(平文全体)

## Task 2 — API キー受理（middleware）

- [x] 受理順: Cookie → API キー → Basic →（sessionOptional なら匿名）
- [x] API キー: `X-Api-Key` 優先。なければ `Authorization: Bearer` かつ `sbk_` 始まりのみ。非 `sbk_` Bearer は無視して Basic へ
- [x] 併送は先勝ち（衝突 400 にしない）
- [x] 必須経路: 失効・未知・disabled ユーザーのキーはいずれも 401。sessionOptional: 失効・未知は匿名続行。disabled ユーザーのキーも sessionOptional では匿名（Basic 無効時と同型）
- [x] 成功時 `TouchAPIKeyLastUsed` を呼ぶ
- [x] COOKIE_ONLY: api-keys CRUD（change-password / logout-all と同型）
- [x] 失敗監査 `auth_method=api_key`（成功は出さない）。attrs に平文キーを出さない（prefix のみ可）
- [x] レート: login/Basic と同閾値だが **別カウンタ**（api_key）。キーは IP（+ prefix）。横断ロックしないテスト
- [x] **触らない**: `SCHEDULER_JOB_TOKEN` / `X-Scheduler-Token`
- [x] テスト: X-Api-Key 成功＋ lastUsedAt 更新、Bearer sbk_ 成功、非 sbk_ Bearer→Basic、失効 401、未知 401、disabled 401、sessionOptional 失効→匿名、併送先勝ち、監査に平文無し

## Task 3 — Firebase 交換

- [x] `FirebaseTokenVerifier` + 本番（Admin）+ テストモック
- [x] `POST /api/auth/firebase`: sessionExempt、既存 `withOriginGuard`、`application/json` `{idToken}`
- [x] `FIREBASE_PROJECT_ID` 未設定 → 503。未紐付け / disabled → 401。成功 → login 同型 Cookie + `UserPublic`
- [x] 監査 success + failure/locked（`auth_method=firebase`）
- [x] レート: login と同閾値だが **別カウンタ**（firebase）。検証前 IP のみ、検証後 email|uid+IP。login カウンタと横断しないテスト
- [x] テスト: モック成功、未紐付け 401、未設定 503、Origin 拒否（既存ガードと同期待）

## Task 4 — api-keys HTTP + users PATCH

- [x] `GET /api/users/me/api-keys` → `[{id,name,keyPrefix,createdAt,lastUsedAt}]`（revoked 無し）
- [x] `POST` `{name}` 1〜80 → `{id,name,keyPrefix,apiKey,createdAt}`（平文はここだけ）
- [x] `DELETE /{id}` → 204。他人・不明 404
- [x] Cookie 無し / API キーのみ → 401（COOKIE_ONLY）
- [x] `PATCH /api/users/{id}` に `firebaseUid`（admin）→ Task1 の `UserPatch.FirebaseUID` 経由
- [x] 生成: `crypto/rand` 32 → `sbk_` + hex

## Task 5 — public-config + FE

- [x] `public-config`: 3 env 揃い時のみ `firebase:{apiKey,authDomain,projectId}`、欠けるとキー省略
- [x] ログイン: firebase あり → email/password → ID トークン交換。無し → 既存 loginName フォームのみ
- [x] API キー管理 UI（発行・一覧・失効）
- [x] FE 単体テスト（モック）

## Task 6 — OpenAPI / checker / SECURITY

- [x] OpenAPI: firebase（401/429/503）、api-keys（`cookieAuth` only）、一般 API に `apiKeyAuth` 併記、`firebaseUid`
- [x] `check-openapi-routes.py`: EXEMPT に `POST /api/auth/firebase`、COOKIE_ONLY に api-keys 3 本、一般ルート期待を cookie|basic|apiKey に更新
- [x] `SECURITY.md`（+ `.env.example` 必要時）: 並立・COOKIE_ONLY・ハッシュのみ・未設定時
- [x] 回帰: 既存 password login テストが緑（受け入れ 6）

## 検証

- `FIREBASE_PROJECT_ID` 未設定のまま `go test ./internal/kanban/ -count=1`
- auth / api-key / firebase 関連テスト追加分
- FE: login / api-keys vitest
- OpenAPI checker
- 既存 login / Basic テストが落ちないこと
