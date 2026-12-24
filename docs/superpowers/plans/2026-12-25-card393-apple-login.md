# #393 Apple でログイン 実装プラン

> **For agentic workers:** REQUIRED SUB-SKILL: superpowers:executing-plans。各 Task はテストを先に書いて失敗を確認してから実装する。コミットは後段の commit-ja で、Task ごとに分けて行う。

**Goal:** 設定画面で連携した利用者が、Apple Account でログインできるようにする（設定するまで無効）。

**Architecture:** GitHub ログインの流れ（開始、callback、連携）を、提供元を受け取る形に変え、GitHub と Apple で共用する。Apple とはサーバーが認可コードフローでやり取りし、id_token の `sub` を識別子にする。

**Tech Stack:** Go（既存の go-jose v4）、MySQL、Angular、nginx。

**設計:** `docs/superpowers/specs/2026-12-25-card393-apple-login-design.md`（値・遷移先・安全対策は設計に従う）

## Global Constraints

- 依存を追加しない。
- code・state・トークン・秘密鍵を、ログや応答に出さない。
- GitHub の URL、Cookie の名前と値の形、応答、遷移先、監査ログを変えない。
- 自動作成・メールの一致・連携の解除は作らない。
- 経路は `mux.HandleFunc("METHOD /path", …)` の文字列で書く（`scripts/check-openapi-routes.py` が読むため）。

---

### Task 1: GitHub の流れを、提供元を受け取る形にする（動作は変えない）

**Files:**
- Create: `backend/internal/kanban/oauth_login.go`, `oauth_http.go`
- Rename: `github_state.go` → `oauth_state.go`, `github_state_test.go` → `oauth_state_test.go`
- Modify: `github_auth.go`, `github_oauth.go`, `github_account.go`, `github_auth_test.go`, `github_oauth_test.go`, `github_account_test.go`, `users_memory_test.go`, `testdata/routes.golden.txt`（ハンドラーの名前が変わるので `UPDATE_ROUTES_GOLDEN=1 go test -run '^TestRoutes$' ./internal/kanban` で作り直し、名前だけの差であることを見る）

**Interfaces（Produces）:**

```go
// oauth_login.go
type oauthClient interface {
	authorizeURL(state, verifier string, selectAccount bool) string
	// subject exchanges code and returns the provider's stable ID of the person.
	subject(ctx context.Context, code, verifier string) (string, error)
}
type oauthAccounts interface {
	linked(ctx context.Context, userID int64) (bool, error)
	link(ctx context.Context, userID int64, subject string) error // errOAuthLinkConflict
	user(ctx context.Context, subject string) (User, error)
}
type oauthProvider struct {
	key, name string // key: paths, cookies, result parameter, audit; name: messages
	client    oauthClient // nil while the provider is not configured
	accounts  oauthAccounts
	attempts  LoginAttemptLimiter
}
type oauthLogin struct { handler; provider oauthProvider }
func (o oauthLogin) loginStart / linkStart / linkStatus / callback (w, r)

// oauth_state.go（今の関数に provider を足して名前を変える）
func newOAuthState(w, r, provider, session, returnURL string, now time.Time) (sent, verifier string)
func takeOAuthState(w, r, provider, state, session string, now time.Time) (verifier, returnURL string, link, ok bool)
func clearOAuthLinkState(w, r, provider string)

// oauth_http.go
func newOAuthHTTPClient() *http.Client // 10 s, no redirects
func sha256Base64URL(s string) string   // the PKCE challenge, and Apple's nonce
type oauthErrorCode struct { Code string `json:"error"` }
func (e oauthErrorCode) String() string // " (invalid_client)", or "" unless it matches ^[a-z_]{1,40}$
func doOAuthJSON(client *http.Client, req *http.Request, out any) error
```

- `oauthLogin` は、経路の登録のとき（すべての Option を当てた後）に 1 度だけ作る。`registerGitHubRoutes` は 4 本を文字列で登録し、`oauthLogin{h, h.gitHubProvider()}` のメソッドを渡す。
- `gitHubConfigured()` は `public_config.go` が使うので残す。`gitHubProvider()` は、未設定なら `client` を nil のままにする。
- GitHub の `accounts` は `gitHubAccounts{repo Repository}`。`subject` は `strconv.FormatInt(id, 10)`、逆は `ParseInt`（失敗は `ErrNotFound`）。`ErrGitHubLinkConflict` は `errOAuthLinkConflict`（`oauth_login.go` に置く）に置き換える。
- `doOAuthJSON` は、200 以外でも 64 KiB までの本文から `error` だけを読み、`status 400 (invalid_client)` の形のエラーにする。JSON でなければ状態コードだけ。200 で期待した値が無いときは、呼び出し側が `out` に埋め込んだ `oauthErrorCode` を付ける（`no access token (bad_verification_code)`）。

- [ ] **構造を変える前に**、今のテストが固定していない GitHub の動作のテストを足し、今のコードで通ることを確かめる: 失敗と制限の監査ログの `auth_method`、503 の本文、照会とセッションの作成の一時的な失敗を回数制限に数えないこと、ログインと連携の成功で失敗の数が消えること、http のときの Cookie の名前。
- [ ] 既存の GitHub のテストを、内部の名前だけ変えて通す（期待する値は変えない）。
- [ ] `github_oauth_test.go` に、`error` の値がエラーに出ること（200 と 400）、コードの形でない値（大文字、空白、41 文字）と本文のほかの部分が出ないことを足し、失敗を確認してから実装する。
- [ ] `oauth_state_test.go` に、提供元が違う Cookie では一致しないことを足す。
- [ ] `go vet ./... && go test ./internal/kanban/ -run 'GitHub|OAuth|Route'` が通る。

### Task 2: 保存先

**Files:**
- Create: `backend/internal/kanban/oauth_account.go`, `oauth_account_test.go`
- Modify: `users_migrate.go`（`oauthAccountsDDL` を `githubAccountsDDL` の次に実行）, `database/init/001_schema.sql`, `model.go`, `users_memory_test.go`, `handler_test.go`（`memoryRepo` の項目）, `cmd/server/wiring_test.go`（`smallRepo`）, `mysql_test.go` と `users_migrate_test.go`（消す表の一覧）

**Interfaces（Produces）:**

```go
OAuthLinked(ctx context.Context, provider string, userID int64) (bool, error)
LinkOAuth(ctx context.Context, provider string, userID int64, subject string) error
UserByOAuthSubject(ctx context.Context, provider, subject string) (User, error)

// oauth_account.go: oauthAccounts for providers stored in user_oauth_accounts
type storedOAuthAccounts struct { repo Repository; provider string }
```

```sql
CREATE TABLE IF NOT EXISTS user_oauth_accounts (
 user_id BIGINT NOT NULL,
 provider VARCHAR(16) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 subject VARBINARY(255) NOT NULL,
 PRIMARY KEY (user_id, provider),
 UNIQUE KEY uq_user_oauth_accounts_subject (provider, subject),
 CONSTRAINT fk_oauth_accounts_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
) ENGINE=InnoDB
```

- SQL は `github_account.go` と同じ形（`INSERT … SELECT … FROM users WHERE id = ? AND disabled = 0 FOR SHARE`、1062 は `errOAuthLinkConflict`、0 行は `ErrNotFound`）。`subject` が空か 255 バイトを超えるときは `ErrNotFound`。
- [ ] `checkOAuthAccounts` を `checkGitHubAccount` と同じ観点で書き、メモリーと MySQL の両方から呼ぶ。加えて、提供元が違えば同じ `subject` を別の人が使え、同じ人が 2 つの提供元と連携できること、`subject` の大文字と小文字を区別すること、同じ人が別の `subject` を同時に連携すると片方だけ成功すること、同時の連携は開始の合図でそろえること、255 バイトは通り 256 バイトは断ること。
- [ ] スキーマの一致のテスト（`TestGitHubAccountsDDLMatchesSchemaSQL` と同じ形）と、既にある DB への起動時の移行のテスト。
- [ ] 失敗を確認して実装し、MySQL のテストも通す。

### Task 3: Apple とのやり取り

**Files:** Create: `backend/internal/kanban/apple_oauth.go`, `apple_oauth_test.go`

**Interfaces（Produces）:**

```go
type AppleLoginConfig struct { // the zero value is off
	clientID, teamID, keyID string
	key *ecdsa.PrivateKey
}
// ParseAppleLoginConfig reads APPLE_LOGIN_* and PUBLIC_ORIGIN. When only some are set, or a value is unusable, it logs a warning and returns the zero value.
func ParseAppleLoginConfig(getenv func(string) string) AppleLoginConfig
type appleOAuthClient struct { config AppleLoginConfig; redirectURI, base string; http *http.Client; now func() time.Time }
func newAppleOAuthClient(cfg AppleLoginConfig, publicOrigin string, now func() time.Time) appleOAuthClient
func (c appleOAuthClient) authorizeURL(state, verifier string, _ bool) string
func (c appleOAuthClient) subject(ctx context.Context, code, verifier string) (string, error)
```

- 鍵: `strings.ReplaceAll(value, "\\n", "\n")` → `pem.Decode` → `x509.ParsePKCS8PrivateKey` → `*ecdsa.PrivateKey` で P-256。どこで失敗しても、警告の理由は「`APPLE_LOGIN_PRIVATE_KEY` is not a P-256 private key in PEM (PKCS#8)」だけ。
- `PUBLIC_ORIGIN` は `NormalizePublicOrigin` を通してから、https であること、ホストが localhost・`.localhost` で終わる名前・IP アドレスでないことを確かめる。
- `client_secret` は `jose.NewSigner(jose.SigningKey{Algorithm: jose.ES256, Key: jose.JSONWebKey{Key: key, KeyID: keyID}}, nil)` で署名する。claim は設計のとおり。
- id_token は `.` で 3 つに分け、2 つ目を `base64.RawURLEncoding` で戻して読む。header は見ない。`aud` は string で受ける（配列は読み取りに失敗する）。
- id_token の誤りは、どの確認で落ちたか（`iss`、`aud`、`exp`、`nonce`、`sub`）だけをエラーに書く。値は書かない。

- [ ] テスト: 認可の URL（全パラメーター、`scope` と `code_challenge` が無いこと、`nonce` が verifier の SHA-256 であること）。偽の Apple が受け取った `client_secret` を公開鍵で検証し、`kid`・`iss`・`sub`・`aud`・`iat`・`exp` を確かめる。偽の Apple は、method、`/auth/token`、`Content-Type`、フォームの全項目を確かめる。既定の接続先、`client_secret` の `aud`、期待する `iss` は、テストで `base` を差し替えても変わらない固定の文字列であることを確かめる。時計は実際の時刻から 1 年ずらす。id_token の誤りの表（`iss` が別・無し、`aud` が別・配列、`exp` が現在・過去・無し、`nonce` が別・無し、`sub` が空・前後に空白・256 バイト（255 バイトは通る）、部品の数、base64、JSON、id_token 無し）。400 の `invalid_client` がエラーに出ること。秘密鍵・code・id_token・`client_secret` がどのエラーにも出ないこと。
- [ ] テスト: 設定。全部無しは警告も無し。1 つずつ欠けた場合、空白だけ、`\n` の 1 行の鍵、前後の空白、読めない鍵、P-384 の鍵、RSA の鍵、http、localhost（大文字、ポート付き、末尾のドット、`.localhost` で終わる名前）、IPv4、IPv6。無効になるすべての場合に警告が 1 件出て、鍵の中身を含まないこと（ログは改行を書き換えるので、PEM の全体ではなく base64 の 1 行で探す）。鍵はテストの中で作る（リポジトリに鍵を置かない）。
- [ ] 失敗を確認して実装する。

### Task 4: Apple の経路と組み込み

**Files:**
- Create: `backend/internal/kanban/apple_auth.go`（`WithAppleLogin(AppleLoginConfig) Option`、`registerAppleRoutes`、`appleProvider`）。流れのテストは Task 3 の `oauth_login_test.go` で GitHub と一緒に行う
- Modify: `handler.go`（項目と経路の登録）, `public_config.go`（`appleLogin`）, `auth_middleware.go`（セッション不要の 2 本）, `revision_bump.go`（`POST /api/users/me/apple/start`）, `route_access_test.go`, `testdata/routes.golden.txt`, `cmd/server/wiring.go`, `wiring_test.go`, `scripts/check-openapi-routes.py`, `docs/openapi.yaml`

- [ ] `github_auth_test.go` の流れのテストを、提供元の表（偽のサーバー、識別子、`error` の値）で回す形にし、GitHub と Apple の両方で全分岐を通す。共通の部分は `oauth_login_test.go` に移す。GitHub の期待する文字列は変えない。遷移先、Cookie の名前、監査の値は、キーから組み立てずに表へ文字列で書く。移す前と後で、確かめている項目を突き合わせる。偽の Apple は、開始の URL の `nonce` を code に結び付け、その値を id_token に入れる。
- [ ] Apple だけのテスト: 連携の開始の URL に `prompt` が無いこと、GitHub と Apple の開始を並行し、両方の Cookie を両方の callback に送っても、それぞれが完了すること。片方のログインの開始が、もう片方の連携の Cookie を消さないこと。GitHub を `limited` になるまで失敗させても、Apple とパスワードのログインが通ること（回数制限は差し替えず、既定のものを使う）。流れ A の code を流れ B の callback に渡すと `failed` になること。`WithAppleLogin` だけで `PUBLIC_ORIGIN` が無いと無効のままなこと。
- [ ] `wiring_test.go`: 環境変数を渡すと `appleLogin: true` になること、`PUBLIC_ORIGIN` が http なら出ないこと。
- [ ] 失敗を確認して実装する。`python3 scripts/check-openapi-routes.py` が通る。

### Task 5: 画面

**Files:**
- Rename: `github-link.ts` → `oauth-link.ts`, `github-login.ts` → `oauth-login.ts`, `github-notice.ts` → `oauth-notice.ts`（それぞれの spec も）
- Create: `frontend/src/app/oauth-provider.ts`
- Modify: `api-auth.ts`, `api.ts`, `api-requests.spec.ts`, `login.ts/.html/.css/.spec.ts`, `settings.ts/.html/.spec.ts`

**Interfaces（Produces）:**

```ts
export type OAuthProvider = {
  key: 'github' | 'apple';
  name: string;
  /** The flag of this provider in the public config. */
  configKey: 'githubLogin' | 'appleLogin';
  loginLabel: string;
  linkHint: string;
};
export const oauthProviders: readonly OAuthProvider[];
export function enabledOAuthProviders(config: PublicConfig): OAuthProvider[];
export function oauthLoginUrl(provider: OAuthProvider, returnUrl: string | null): string;
export function oauthNotice(provider: OAuthProvider, code: string | null, page: 'login' | 'settings'): OAuthNotice | null;
// api: oauthStatus(key), oauthLinkStart(key)
// <app-oauth-link [provider]="provider" />
```

- GitHub の文は今のまま。Apple: `loginLabel` は「Appleでサインイン」、`linkHint` は「Apple の画面に出るアカウントが、ご本人のものか確かめてください。連携後は変更できません。」。
- ログイン画面は `enabledOAuthProviders` の順（GitHub、Apple）に縦に並べる。`.github-login` は `.oauth-login` に変える。ログイン画面の案内の 2 つの文の「サインイン」を「ログイン」に変える。
- `provider` は `input.required` なので、結果の文は `computed` で作る（項目の初期化では読めない）。
- [ ] 既存の spec を提供元の表で回し、GitHub の期待する文字列を残す。Apple の設定が無いときにボタンと節が出ないこと、両方あるときの順、`?apple=failed` の表示を足す。「出ない」の確認には、同じ探し方で「出る」確認を対にする。ボタンは個数・順・文言で確かめる。`queryParamMap.get` のモックは名前を見て返し、`oauthStatus` と `oauthLinkStart` が正しいキーで呼ばれることと、`?apple=linked` が GitHub の節に出ないことを確かめる。
- [ ] 失敗を確認して実装する。vitest の全件、`tsc`、`ng build` が通る。

### Task 6: 配備と文書

**Files:** `deploy/nginx.conf`, `frontend/nginx.conf`, `scripts/check-nginx-cache.sh`, `scripts/deploy-gcp.sh`, `scripts/check-deploy-anthropic-optional.sh`, `.gitignore`, `.dockerignore`, `backend/.dockerignore`, `frontend/.dockerignore`, `compose.yaml`, `.env.example`, `README.md`, `SECURITY.md`, `docs/api.md`

- [ ] 検査を先に広げて失敗を確認する。`check_oauth_callback_not_logged` を `check_oauth_callbacks` に改め、`github` と `apple` を両方の conf で確かめる。selftest に、片方の location だけがあると失敗する場合を足す。Apple の location は、パス以外は GitHub と同じ中身にし、検査で両方の中身が同じことを確かめる（`X-Forwarded-Proto` が抜けると `__Host-` の Cookie を読めず、`X-Real-IP` が抜けると回数制限が全員で共有になる）。配備の検査は、`MOUNT_APPLE_LOGIN`、4 つがそろう条件、警告の文、`OPT_SECRET_ENV+=(APPLE_LOGIN_PRIVATE_KEY)`、平文のファイルに鍵を書かないこと。
- [ ] nginx、配備スクリプト（`SECRET_ID_APPLE_LOGIN_PRIVATE_KEY`、既定 `scrum-board-apple-login-private-key`）、compose、`.env.example` を変える。
- [ ] `.gitignore` に `*.p8`、3 つの `.dockerignore` に `**/*.p8` を足す（Docker のパターンは直下しか見ず、Compose は `backend/` と `frontend/` のものを使う）。`git check-ignore` と、使い捨てのビルドで入らないことを確かめる。
- [ ] README の配備の節（秘密の一覧と export の例）、`deploy-gcp.sh` の先頭の説明、`docs/openapi.yaml` の public-config の説明に Apple を足す。
- [ ] README「Apple でログインする」: Apple 側の登録（App ID、Services ID、ドメインと戻り先、鍵）、鍵の置き場所と 1 行にする方法（引用符で囲む）、配備の後に表示される `PUBLIC_ORIGIN` を登録すること、localhost では使えないこと、有効にする前にボタンを Apple の決まりに合わせること、有効にした後の確認（連携、ログイン、未連携で断られること、ログの `invalid_client`）、連携を消す SQL。復元で消す表の説明と `DROP TABLE` の両方に `user_oauth_accounts` を足す。
- [ ] `SECURITY.md`: Apple の行、`auth_method`、`apple.link`、連携を画面から消せないこと、Cloud Run のログに残る code を受け入れる理由。
- [ ] `bash -n` と、変えた検査をすべて実行する。`nginx -t` を使い捨てのコンテナで確かめる。

### Task 7: 通しの確認

- [ ] Go の全件（通常と MySQL）、画面の全件、`go vet`、`tsc`、`ng build`、scripts の検査。
- [ ] リポジトリの外のコピーで、Apple の接続先と https の確認だけを書き換え、偽の Apple と使い捨ての DB で、ブラウザーから連携 → ログアウト → Apple でログイン → やめた場合の表示を確かめる。終わったら、起動したものを止めてコピーを消す。
