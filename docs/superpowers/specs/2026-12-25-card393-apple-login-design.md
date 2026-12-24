# #393 Apple でログイン 設計

## 目的

Google・GitHub と並んで、Apple Account でもログインできるようにする。次の #394（X でログイン）も同じ流れになるので、GitHub ログイン（#368）の流れを、提供元を差し替えられる形にまとめて使う。

## 決めたこと（利用者の回答）

- アカウントの扱いは Google・GitHub と同じ。設定画面で連携した既存の利用者だけが使える。自動作成もメールの一致もしない。
- Apple Developer Program には未加入なので、実装だけを先に行う。設定がそろうまで無効。実際の Apple との通し確認は、加入後に利用者が行う。

## 決めたこと（推奨案の採用）

- JavaScript SDK は使わず、サーバーが Apple とやり取りする（認可コードフロー）。画面に外部のスクリプトを足さず、CSP も変えない。
- `scope` は求めない。名前もメールも受け取らない。scope を求めないときは `response_mode=query` を使え、GitHub と同じ GET の callback と `SameSite=Lax` の Cookie で足りる（scope を求めると `form_post` が必須になり、別サイトからの POST に Cookie が付かない）。
- Apple の資料に PKCE は無い。代わりに `nonce` を送り、id_token の `nonce` と比べる。値は `base64url(SHA-256(verifier))`（パディング無し。GitHub の `code_challenge` と同じ計算）。verifier は Cookie にだけあり、Apple へはハッシュだけを送る。ほかの人の code を差し込んでも、`nonce` が一致しないので使えない。
- id_token は Apple のトークンのエンドポイントから TLS で直接受け取るので、署名の検証はしない（OpenID Connect Core 3.1.3.7 の 6 が認める方法）。`iss`・`aud`・`exp`・`nonce` は検証する。署名を使わないので header の `alg` は見ず、payload だけを読む（Apple の資料は `alg` の書き方がはっきりせず、決め打ちすると全員がログインできなくなる）。画面や利用者から id_token を受け取る経路は作らない。
- アクセストークン、リフレッシュトークン、id_token は、確認に使うだけで保存もログ出力もしない。
- 連携の解除と、管理者による連携の操作は作らない（Google・GitHub にも無い）。間違えて連携したとき、チームの変更で識別子が変わったとき、セッションを盗まれて他人の Apple Account を連携されたときに、画面からは直せない。README に、運用者が表から該当の行を消す手順を、SECURITY.md にこの制限を書く。

## 設定

| 環境変数 | 内容 | 秘密 |
| --- | --- | --- |
| `APPLE_LOGIN_CLIENT_ID` | Services ID | いいえ |
| `APPLE_LOGIN_TEAM_ID` | チーム ID | いいえ |
| `APPLE_LOGIN_KEY_ID` | 鍵の ID | いいえ |
| `APPLE_LOGIN_PRIVATE_KEY` | `.p8` の中身（PEM）。改行を `\n` と書いた 1 行でもよい | はい |

- 前後の空白と改行を除いてから判定し、空白だけの値は未設定とする。
- 4 つと `PUBLIC_ORIGIN` がすべてそろったときだけ有効。
- 1 つでもあるのに有効にできないとき（足りない、鍵を読めない、P-256 の鍵でない、`PUBLIC_ORIGIN` が https でない、ホストが localhost か IP アドレス）は、起動時に理由を警告して無効のままにする。起動は止めない。鍵の中身と、鍵を読む処理のエラーの文は、警告に出さない。
- 戻り先の URL は `<PUBLIC_ORIGIN>/api/auth/apple/callback`。

## API

GitHub と同じ 4 本を `apple` で足す。応答、状態コード、遷移先、回数制限は、`github` を `apple` に置き換えたものと同じ（#368 の設計書の表）。

| メソッド | パス | 認証 |
| --- | --- | --- |
| GET | `/api/auth/apple/start?returnUrl=` | 不要 |
| GET | `/api/auth/apple/callback?code=&state=` | 不要（連携時はハンドラーがセッションを確認） |
| GET | `/api/users/me/apple` | Cookie セッション |
| POST | `/api/users/me/apple/start` | Cookie セッション |

- Cookie は `sb_apple_login` と `sb_apple_link`。提供元ごとに分けるので、並行した GitHub の流れを壊さない。
- 回数制限は Apple 専用のインスタンス。
- `GET /api/public-config` に、有効なときだけ `appleLogin: true` を足す。
- 監査ログは `auth.login`（`auth_method=apple`）と `apple.link`。

### Apple とのやり取り

1. 認可: `https://appleid.apple.com/auth/authorize` へ `client_id`、`redirect_uri`、`response_type=code`、`response_mode=query`、`state`、`nonce` を付けて移動する。
2. 交換: `POST https://appleid.apple.com/auth/token` に `client_id`、`client_secret`、`grant_type=authorization_code`、`code`、`redirect_uri` を送る。
3. `client_secret` は交換のたびに作る JWT。alg `ES256`、header に `kid`、claim は `iss`（チーム ID）、`iat`、`exp`（5 分後）、`aud`（`https://appleid.apple.com`）、`sub`（Services ID）。`exp` はサーバーの時計で決めるので、`iat` は現在時刻のままにする。
4. 応答の `id_token` の claim を検証し、`sub` を利用者の識別子にする。
   - `iss` は `https://appleid.apple.com` と完全に一致する。
   - `aud` は文字列で、Services ID と完全に一致する（配列は断る）。
   - `exp` は現在より後。`nonce` は送った値と一致する。
   - `sub` は空でなく 255 バイト以内で、前後に空白が無い。

通信の制限は GitHub と同じ（10 秒、応答 64 KiB まで、リダイレクトを追わない）。失敗したときは、応答の `error` が英小文字と `_` だけの 40 文字以内なら、その値と状態コードをログに残す（`invalid_client` は設定の誤りなので、運用者が気づけるようにする）。ほかの中身は残さない。200 以外の応答（Apple）と、200 でも期待した値が無い応答（GitHub のトークンの交換は、失敗でも 200 で `error` を返す）の両方で行う。

利用者が Apple の画面でやめると `error=user_cancelled_authorize` で戻る。GitHub と同じく `failed` とし、失敗に数える。

## データ

表 `user_oauth_accounts` を、`001_schema.sql` と起動時の移行の両方で作る。#394 の X でも使う。

- `user_id BIGINT`（`users` への外部キー、ON DELETE CASCADE）、`provider VARCHAR(16)`（ASCII、大文字小文字を区別）、`subject VARBINARY(255)`
- 主キー `(user_id, provider)`、一意 `(provider, subject)`

GitHub と Google の表は変えない。前の版に戻しても、この表は使われないだけで害は無い。バックアップから戻すときに消す表として README に足す。

## 作り（共通化）

- `oauth_login.go`: 開始、callback、連携の流れ。提供元の情報（キー、画面に出す名前、クライアント、回数制限、アカウントの保存先）を受け取る。
- `oauth_state.go`: 今の `github_state.go`。Cookie の名前に提供元のキーを入れる。GitHub の Cookie の名前は変わらない。
- `oauth_http.go`: 時間・大きさ・リダイレクトの制限つきの JSON の取得。
- `github_oauth.go` と `apple_oauth.go`: 認可の URL を作ることと、code から識別子（文字列）を得ること。
- GitHub の表は数値の ID なので、識別子の文字列と数値の変換は GitHub の側で行う。
- GitHub の動作（URL、Cookie、応答、遷移先、監査ログ）は変えない。既存のテストは、内部の名前の変更を除いてそのまま通す。

## 画面

- ログイン画面: 有効なとき「Appleでサインイン」ボタンを、「GitHub でログイン」の下に同じ幅と高さで縦に並べる。Firebase と GitHub の設定の有無にかかわらず出す。「サインイン」と書くのはこのボタンだけで、ほかの文は「ログイン」にそろえる。
- Apple のロゴは入れない（Apple の配布物で、公開リポジトリに含める扱いを決めていない）。**ロゴの無いボタンは Apple のデザインの決まりを満たさない可能性が高い。** README に、Apple でのログインを有効にする前に、ロゴと日本語の文言を決まりに合わせるように書く。
- 設定画面: 有効なとき「Apple アカウント連携」の節を出す。GitHub の部品を、提供元を受け取る形にして共用する。説明の文は提供元ごとに持つ。Apple にはアカウントを選ばせる指定が無く、端末でサインイン中のアカウントがそのまま使われることがあるので、「Apple の画面に出るアカウントが、ご本人のものか確かめてください。連携後は変更できません。」とする。
- `?apple=failed|limited|linked|conflict` の結果を、GitHub と同じ文で名前だけ変えて出す。

## 配備と文書

- `deploy/nginx.conf` と `frontend/nginx.conf`（Compose で使う）の両方に `location = /api/auth/apple/callback` を足し、code と state をログに残さない。`scripts/check-nginx-cache.sh` は今 GitHub の経路だけを見ているので、Apple の経路も両方の conf で確かめるようにする（selftest を含む）。
- Cloud Run のリクエストログには code が残る。code は 1 回限りで 5 分で切れ、交換には秘密鍵で作る `client_secret` が要り、`nonce` も一致しないので、受け入れる。
- `scripts/deploy-gcp.sh`: 4 つがすべてあるときだけ、鍵を Secret Manager（既定 `scrum-board-apple-login-private-key`）から渡し、残りを環境変数に入れる。一部だけのときは警告して無効のままにする。鍵を平文の環境変数のファイルに書かない。`scripts/check-deploy-anthropic-optional.sh` に、GitHub と同じ検査を足す。
- `.gitignore` と 3 つの `.dockerignore`（ルート、backend、frontend）で `.p8` を除く。README に、鍵はリポジトリの外に置くと書く。
- `compose.yaml`、`.env.example`、`README.md`（Apple 側の登録の手順、localhost では使えないこと、鍵の扱い、配備の後に表示される `PUBLIC_ORIGIN` を Apple に登録してその URL で開くこと、復元のときに消す表の説明と `DROP TABLE` の両方）、`SECURITY.md`、`docs/api.md`、`docs/openapi.yaml`。

## テスト

- Go: Apple のクライアント（認可の URL、`client_secret` の署名と claim、id_token の誤り: iss・aud・exp・nonce・sub・形）、設定の読み取り（空白、`\n`、足りない値、読めない鍵）と警告（鍵を漏らさないこと）、`error` のログ（400 と 200 の両方）、流れの全分岐を GitHub と Apple の両方で、保存の契約（メモリーと MySQL、提供元が違えば同じ subject でも別）、スキーマの一致、経路の一覧、revision の除外、public-config、起動時の配線。
- 画面: ログイン画面と設定画面のボタンと結果の表示、API の要求。GitHub の既存のテストを残す。
- ブラウザーから、偽の Apple で連携とログインを通す。リポジトリの外のコピーで、Apple の接続先と https の確認だけを書き換えて動かす。接続先を差し替える設定は、製品には足さない。

## 確かめられないこと

- 実際の Apple での動作。特に、資料に実例が無い `response_mode=query` と、id_token に `nonce` がそのまま入ること。ボタンの見た目が Apple の決まりを満たすこと。README に、有効にした後の確認の手順として書く。
