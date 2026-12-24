# #394 X でログイン 設計

## 目的

Google・GitHub・Apple と並んで、X のアカウントでもログインできるようにする。#393 で共通にした流れ（`oauthLogin`）と表（`user_oauth_accounts`）を使い、X との通信と画面の文だけを足す。

## 決めたこと（利用者の回答）

- 設定画面で連携した既存の利用者だけが使える。アカウントの自動作成はしない。

## 決めたこと（推奨案の採用）

- **設定するまで無効。** X API は使った分だけの課金で、利用者 1 件の読み取り（User: Read）は 0.01 米ドル（2026-12-25 の料金の説明）。`/2/users/me` もこの単価とみなす（割安な一覧に無い）。要求はログインと連携のたびに 1 回。同じ利用者の課金は UTC の 1 日に 1 回が原則だが、保証は無い。継続する無料枠の記載は無い（最初の支払いの登録に付くクレジットだけ）。
- OAuth 2.0 の認可コードフロー（PKCE、`S256`）。X のアプリの種類は、秘密を持てる「Web App」。
- `scope` は `tweet.read users.read`。`GET /2/users/me` に両方が要る。ポストは読まない。`offline.access` は求めないので、リフレッシュトークンは出ない。
- アクセストークンは利用者の確認に 1 回使うだけで、保存もログ出力もしない。取り消しもしない（GitHub の実装と同じ）。X のトークンは 2 時間で切れる。
- 識別子は `data.id`（数字の文字列）。ユーザー名は変えられるので使わない。
- 連携の解除は作らない（ほかの提供元と同じ。運用者が表から消す）。

## 設定

| 環境変数 | 内容 | 秘密 |
| --- | --- | --- |
| `X_LOGIN_CLIENT_ID` | OAuth 2.0 の Client ID | いいえ |
| `X_LOGIN_CLIENT_SECRET` | OAuth 2.0 の Client Secret | はい |

- 前後の空白を除き、2 つと `PUBLIC_ORIGIN` がそろったときだけ有効（GitHub と同じ条件）。
- 戻り先は `<PUBLIC_ORIGIN>/api/auth/x/callback`。X は完全一致で比べる。ローカルでは `localhost` でなく `127.0.0.1` を使う（X の資料の指定）。`COMPOSE_PUBLIC_ORIGIN`、X に登録する戻り先、ブラウザーで開く URL の 3 つを `http://127.0.0.1:<ポート>` にそろえる。`localhost` で開くと、戻り先に Cookie が送られず `failed` になる。`PUBLIC_ORIGIN` は全体で共通なので、`localhost` ではパスワードのログインも断られ、GitHub に `localhost` で登録した戻り先も合わなくなる。README にこのことを書く。

## API

GitHub・Apple と同じ 4 本を `x` で足す。応答、状態コード、遷移先、回数制限は同じ。

| メソッド | パス | 認証 |
| --- | --- | --- |
| GET | `/api/auth/x/start?returnUrl=` | 不要 |
| GET | `/api/auth/x/callback?code=&state=` | 不要（連携時はハンドラーがセッションを確認） |
| GET | `/api/users/me/x` | Cookie セッション |
| POST | `/api/users/me/x/start` | Cookie セッション |

- Cookie は `sb_x_login` と `sb_x_link`。回数制限は X 専用のインスタンス。監査ログは `auth.login`（`auth_method=x`）と `x.link`。
- `GET /api/public-config` に、有効なときだけ `xLogin: true` を足す。

### X とのやり取り

1. 認可: `https://x.com/i/oauth2/authorize` へ `response_type=code`、`client_id`、`redirect_uri`、`scope`、`state`、`code_challenge`、`code_challenge_method=S256` を付けて移動する。
2. 交換: `POST https://api.x.com/2/oauth2/token` に、Basic 認証（Client ID と Client Secret）と `code`、`grant_type=authorization_code`、`redirect_uri`、`code_verifier` を送る。`client_id` は、Basic 認証があれば本文に要らない。code は 30 秒で切れるが、戻ってすぐ交換するので足りる。
3. 確認: `GET https://api.x.com/2/users/me` に Bearer で送り、`data.id` を読む。数字だけの 1〜19 文字でなければ断る（200 でも `errors` だけの応答がありうる）。

通信の制限と、失敗のログ（状態コードと `error` の値だけ）は、共通の `doOAuthJSON` のもの。X の `/2/users/me` の失敗には `error` の欄が無いので、ログには状態コードだけが残る。残高切れや支出の上限で X が断ると、連携済みの人も `failed` になり、続けると `limited` になる。README に、`x user lookup: status …` のときは Developer Console の残高と支出の上限を見ると書く。利用者が X の画面でやめたときの戻り方は資料に無い。`error` が付いて戻れば、ほかと同じく `failed` になり、失敗に数える。

### 費用を使わせる操作

読み取りは、X が発行した code の交換に成功した後だけ行う。連携の戻りでは、セッションの利用者を先に確かめ、いなければ X を呼ばない（セッションと state の Cookie は誰でも作れるので、後で確かめると、アカウントの無い人が回数制限に数えられずに読み取りを起こせる）。この順番は GitHub と Apple も同じにする。連携していない X アカウントでのログインは失敗に数え、5 回になった接続元は、連携済みの人も含めて 15 分止まる。成功したログイン、連携の成功と `conflict`、同時に届いた要求、複数の接続元は、この制限では抑えられない。全体の額は、X の Developer Console の支出の上限で抑える。会員登録を有効にしていると、外部の人も連携を繰り返して読み取りを起こせる。README に、有効にする前に支出の上限を設定することと、会員登録との関係を書く。

## データ

`user_oauth_accounts` に `provider='x'` で入れる。表は変えない。

## 画面

- ログイン画面: 有効なとき「X でログイン」ボタンを、Apple の下に同じ形で出す。X のロゴは入れない（Apple と同じ理由）。ボタンの決まりは X の資料に見つからなかった。
- 設定画面: 「X アカウント連携」の節。アカウントを選ばせる指定は X の資料に見つからないので、ブラウザーで X にログイン中のアカウントがそのまま出ると考える（推定）。説明は「X の画面に出るアカウントが、ご本人のものか確かめてください。違うときは許可せず、X でアカウントを切り替えてからやり直してください。ポストを見る権限も求められますが、読み取りません。連携後は変更できません。」とする。
- `?x=failed|limited|linked|conflict` の結果を、同じ文で名前だけ変えて出す。

## 配備と文書

- `deploy/nginx.conf` と `frontend/nginx.conf` に `location = /api/auth/x/callback` を足し、`scripts/check-nginx-cache.sh` の対象に `x` を足す。Cloud Run のログに残る code は、30 秒で切れ、交換には Client Secret と Cookie の `code_verifier` が要るので、受け入れる。
- `scripts/deploy-gcp.sh`: 2 つがそろったときだけ、Client Secret を Secret Manager（既定 `scrum-board-x-login-client-secret`）から渡す。片方だけのときは警告して無効のままにする。平文のファイルに書かない。検査も足す。
- `compose.yaml`、`.env.example`（Compose では `COMPOSE_PUBLIC_ORIGIN`）、`README.md`（X 側の登録、費用、`127.0.0.1`、連携を消す手順）、`SECURITY.md`、`docs/api.md`、`docs/openapi.yaml`。復元のときに消す表は #393 で書いたもので足りるが、説明の「Apple アカウントの連携」に X を足す。

## テスト

- Go: X のクライアント（認可の URL、交換の Basic 認証と全項目、利用者の応答の形、`error` のログ、秘密を漏らさないこと、リダイレクトを追わないこと）。流れは `oauthCases` に X を足し、GitHub・Apple と同じ全分岐、並行、回数制限の分離を通す。偽の X は `code_verifier` を確かめる。経路の一覧、revision の除外、public-config、起動時の配線。
- 画面: ログイン画面と設定画面に X を足した表示、API の要求。
- ブラウザーから、偽の X で連携とログインを通す（リポジトリの外のコピーで接続先だけを書き換える）。

## 確かめられないこと

- 本物の X での動作（アカウントと課金の登録が要る）。README に、有効にした後の確認の手順として書く。
