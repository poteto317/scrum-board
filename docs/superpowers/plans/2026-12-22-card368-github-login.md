# #368 GitHub ログイン 実装プラン

> **For agentic workers:** REQUIRED SUB-SKILL: superpowers:executing-plans。各 Task はテストを先に書いて失敗を確認してから実装し、1 Task を 1 コミットの単位にする（コミットは後段の commit-ja で行う）。

**Goal:** 連携済みの利用者が GitHub アカウントでログインできるようにする。

**Architecture:** サーバーが GitHub と直接 OAuth（認可コード + PKCE）でやり取りする。state と verifier は短命の Cookie に置き、DB には利用者と GitHub の数値 ID の対応だけを保存する。

**Tech Stack:** Go（標準ライブラリのみ）、MySQL、Angular（signals、vitest）、nginx。

**設計:** `docs/superpowers/specs/2026-12-22-card368-github-login-design.md`（値・遷移先・安全対策は設計に従う）

## Global Constraints

- 依存を追加しない。
- code・state・token・client secret をログや応答に出さない。
- 遷移先は固定の相対パスだけ。
- 自動作成・メール一致・連携解除は作らない。

---

### Task 1: 保存層

**Files:**
- Create: `backend/internal/kanban/github_account.go`, `github_account_test.go`
- Modify: `users_migrate.go`（`githubAccountsDDL` を `googleAccountsDDL` の次に実行）, `database/init/001_schema.sql`, `model.go`（Repository に 3 メソッド）, テスト用 memory repo（Google の 3 メソッドを実装しているファイル）, `backend/cmd/server/wiring_test.go` の `smallRepo`, `mysql_test.go` の DROP 一覧と `users_migrate_test.go` の `dropUsersTables`（`users` より先に `user_github_accounts` を消す）

**Interfaces（Produces）:**
- `var ErrGitHubLinkConflict`
- `GitHubLinked(ctx, userID int64) (bool, error)`
- `LinkGitHub(ctx, userID, githubID int64) error`（`githubID <= 0` と無効な利用者は `ErrNotFound`、重複は `ErrGitHubLinkConflict`）
- `UserByGitHubID(ctx, githubID int64) (User, error)`

- [ ] `checkGitHubAccount` を `checkGoogleAccount`（`google_account_test.go`）と同じ観点で書く: 未連携、同じ GitHub ID の同時連携で片方だけ成功、同じ利用者の 2 件目は競合、無効化後は引けない・連携できない、`0` は `ErrNotFound`。memory と MySQL の両方から呼ぶ。
- [ ] migration のテストも書く: 起動時の migration が `user_github_accounts` を作ること（MySQL）と、`001_schema.sql` と `githubAccountsDDL` の定義が一致すること（手本は `code_lines_migrate_test.go` の `TestCodeLineRecordsDDLMatchesSchemaSQL`）。
- [ ] 失敗を確認する: `go test ./internal/kanban/ -run 'GitHubAccount|Schema'`
- [ ] 実装する。SQL は `google_account.go` と同じ形（`INSERT ... SELECT id, ? FROM users WHERE id = ? AND disabled = 0 FOR SHARE`、1062 を競合にする）。DDL:

```sql
CREATE TABLE IF NOT EXISTS user_github_accounts (
 user_id BIGINT NOT NULL PRIMARY KEY,
 github_id BIGINT NOT NULL UNIQUE,
 CONSTRAINT fk_github_accounts_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
) ENGINE=InnoDB
```

- [ ] `go test ./...` が通る。

### Task 2: GitHub との通信

**Files:** Create: `backend/internal/kanban/github_oauth.go`, `github_oauth_test.go`

**Interfaces（Produces）:**

```go
type gitHubOAuthClient struct{ clientID, clientSecret, redirectURI, webBase, apiBase string; http *http.Client }
func newGitHubOAuthClient(clientID, clientSecret, publicOrigin string) gitHubOAuthClient
func (c gitHubOAuthClient) authorizeURL(state, verifier string, selectAccount bool) string
func (c gitHubOAuthClient) userID(ctx context.Context, code, verifier string) (int64, error)
```

- [ ] テスト（`httptest.Server` を `webBase`・`apiBase` にする）: 認可 URL の `client_id`・`redirect_uri`・`state`・`code_challenge`（verifier の SHA-256 を base64url）・`code_challenge_method=S256`、`scope` が無いこと、`prompt=select_account` は指定時だけ。交換は `POST /login/oauth/access_token`（form、`Accept: application/json`）に `client_id`・`client_secret`・`code`・`redirect_uri`・`code_verifier` を送り、`GET /user` に `Authorization: Bearer`。失敗: 200 で `error` を返す、非 200、`access_token` が空、`id` が 0 や欠落、64 KiB 超、リダイレクト応答。どのエラー文字列にも secret・code・token が含まれない。
- [ ] 失敗を確認して実装する。`http.Client{Timeout: 10s, CheckRedirect: 常に http.ErrUseLastResponse}`、本文は `io.LimitReader(body, 64<<10+1)` で読み、超えたら失敗。
- [ ] `go test ./internal/kanban/ -run GitHubOAuth` が通る。

### Task 3: state の Cookie

**Files:** Create: `backend/internal/kanban/github_state.go`, `github_state_test.go`

**Interfaces（Produces）:**

```go
func newGitHubState(w, r, session, returnURL string, now time.Time) (sent, verifier string)
// takeGitHubState は一致したフローを返して、その Cookie を消す。不一致では link に連携中かどうかを返す。
func takeGitHubState(w, r, state, session string, now time.Time) (verifier, returnURL string, link, ok bool)
func clearGitHubLinkState(w, r) // ログイン開始で未完了の連携を捨てる
```

- `session == ""` がログイン。Cookie 名は `sb_github_login` / `sb_github_link`（HTTPS は `__Host-`）。`Path=/`、`HttpOnly`、`SameSite=Lax`、`MaxAge=600`。
- 値は `発行秒.state.verifier.base64url(returnURL)`。state と verifier は `rand.Text()` を使い、verifier は PKCE の下限（43 文字）を満たすよう 2 つ連結する。
- 送る state は、ログインが Cookie の state、連携が `base64url(sha256(state + "\x00" + session))`。比較は `subtle.ConstantTimeCompare`。
- [ ] テスト: 属性、ログインと連携の一致、別セッション・空セッションでは連携が一致しない、期限（ちょうど 10 分と未来の発行時刻は失敗）、不一致では Set-Cookie が無い、一致では消す、512 文字超の returnURL は空になる。
- [ ] 失敗を確認して実装し、`go test ./internal/kanban/ -run GitHubState` が通る。

### Task 4: エンドポイント

**Files:**
- Create: `backend/internal/kanban/github_auth.go`, `github_auth_test.go`
- Modify: `handler.go`（`registerGitHubRoutes`）, `auth_middleware.go`（`sessionExempt` に `GET /api/auth/github/start` と `.../callback`）, `scripts/check-openapi-routes.py`（`EXEMPT` に `GET /api/auth/github/start`・`.../callback`、`COOKIE_ONLY` に `GET /api/users/me/github`・`POST /api/users/me/github/start`）, `revision_bump.go`（`POST /api/users/me/github/start`）, `public_config.go`（`githubLogin: true`）, `testdata/routes.golden.txt`, `backend/cmd/server/wiring.go` とそのテスト

**Interfaces:** `func WithGitHubLogin(clientID, clientSecret string) Option`。有効判定は clientID・secret・`h.publicOrigin` がすべて非空（Option の適用順に依存しないよう、client は使う時点で組み立てる）。回数制限は `NewMemoryLoginAttemptLimiter()` で GitHub 専用に持つ。wiring は `GITHUB_OAUTH_CLIENT_ID` / `GITHUB_OAUTH_CLIENT_SECRET` を TrimSpace して渡す。

- [ ] テスト（偽の GitHub に向けた handler で、start → Cookie → callback を通す）:
  - 無効時: `start` と `me` 系は 503、callback は 302 `/login?github=failed`、public-config に `githubLogin` が無い
  - ログイン成功: `sb_session` が発行され 302 `/login?returnUrl=%2Fitems%2F1`。監査ログ `auth_method=github`
  - 未連携・無効な利用者・`error=access_denied`・交換失敗: 302 `/login?github=failed`、セッションなし
  - state 不一致: 302、GitHub への要求 0 回、回数制限の記録 0 回（偽の制限器）、Cookie を消さない。`sb_github_link` があれば `/settings?github=failed`
  - 回数制限: 照合後の失敗 5 回で `?github=limited`（ログイン・連携とも）
  - 連携成功で監査ログ `github.link`（`actor_user_id`・`client_ip`）
  - 連携: `POST /api/users/me/github/start` は `{url}`（`prompt=select_account`）。callback で `linked` / `conflict`。別セッション・ログアウト後は連携されない
  - `me` 系は API キーで 401
  - revision: `POST /api/users/me/github/start` で進まない
- [ ] 失敗を確認して実装する。callback の順序: 有効判定 → `takeGitHubState`（失敗ならここで 302）→ `Allow` → `error` / 空の `code` → `userID` → 連携または利用者の検索。連携は `repo.UserBySessionID` でセッションの利用者を引く。セッション発行は `issueSessionAndReply` の「セッション作成・監査・purge」部分を（Cookie は呼び出し側で付ける。`userPublic` より前に Set-Cookie を付けない既存の順序を変えない） `startSession(r, user, method, now) (Session, error)` に切り出して共有する。302 には `Cache-Control: no-store` を付ける。
- [ ] `go test ./...` と `python3 scripts/check-openapi-routes.py`（Task 7 の openapi 更新後）。

### Task 5: ログイン画面と設定画面

**Files:**
- Create: `frontend/src/app/github-link.ts`（設定画面の節）, `github-link.spec.ts`, `github-login.ts`（遷移先 URL）, `github-notice.ts`（`?github=` の値から文言を返す純粋関数）, `navigate-out.ts`（アプリ外への遷移の InjectionToken）, 各 spec
- Modify: `api-requests.spec.ts`（`githubStatus`・`githubLinkStart` のメソッドとパスを足す）, `api-auth.ts`（`githubLogin?: boolean`、`githubStatus()`、`githubLinkStart()`）, `api.ts`, `login.ts` / `login.html` / `login.spec.ts`, `settings.ts` / `settings.html` / `settings.spec.ts`

**Interfaces:**
- `githubLoginUrl(returnUrl: string | null): string` — `safeReturnUrl` を通った値だけを `?returnUrl=` に付ける
- `githubNotice(code: string | null, page: 'login' | 'settings'): { error: boolean; text: string } | null` — `failed` / `limited` / `linked` / `conflict`。それ以外は null
- 画面遷移は `NAVIGATE_OUT`（テストで差し替える）

- [ ] テスト: `githubLogin` が true のときだけボタン（Firebase の有無によらない）、押すと `location.assign` の引数、`?github=failed` のエラー表示、未知の値は何も出さない。設定画面は状態の読み込み中・連携済み・未連携（押すと `githubLinkStart` の URL へ）・取得失敗・開始失敗・`?github=` の表示、連打で 2 回呼ばない。`githubLogin` が無ければ節を出さない。
- [ ] 失敗を確認して実装し、`npm test` と `npm run build` が通る。

### Task 6: nginx と配備

**Files:** `deploy/nginx.conf`, `scripts/deploy-gcp.sh`, `scripts/check-deploy-anthropic-optional.sh` と同じ形の確認があればそれに合わせる, `compose.yaml`, `.env.example`

- [ ] `location = /api/auth/github/callback` を `/api/` の前に足す（`access_log off; error_log /dev/null crit;`、`limit_req` と proxy の設定は `/api/` と同じ）。
- [ ] `deploy-gcp.sh`: `GITHUB_OAUTH_CLIENT_ID` と `GITHUB_OAUTH_CLIENT_SECRET` を TrimSpace し、両方あるときだけ env と `OPT_SECRET_*`（secret ID の既定 `scrum-board-github-oauth-client-secret`）に足す。片方だけなら警告を出して無効のまま進む。`bash -n scripts/deploy-gcp.sh` と既存の `scripts/check-deploy-*.sh` を実行する。
- [ ] `compose.yaml` と `.env.example` に 2 変数を足す。

### Task 7: 文書

**Files:** `README.md`（OAuth App の登録手順、callback URL、環境変数、連携の手順）, `SECURITY.md`, `docs/api.md`, `docs/openapi.yaml`

- [ ] 更新して `python3 scripts/check-openapi-routes.py` が通る。

## 検証

`cd backend && go vet ./... && go test ./...`、使い捨ての MySQL コンテナで `-run 'GitHub|SchemaSQL|SchemaDDL'`、`cd frontend && npm test && npm run build`、`python3 scripts/check-openapi-routes.py`、`scripts/check-deploy-*.sh`。実際の GitHub との通し確認は OAuth App の登録後（利用者の作業）。
