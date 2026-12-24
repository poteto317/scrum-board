# #368 GitHub ログイン 設計

## 目的

Google ログインと並んで、GitHub アカウントでもログインできるようにする。

## 決めたこと（利用者の回答）

- Firebase を使わず、サーバーが GitHub と直接 OAuth（認可コードフロー）でやり取りする。
- アカウントの扱いは Google と同じ。ログイン中の利用者が設定画面で連携し、連携済みの利用者だけが GitHub でログインできる。自動作成もメール一致もしない。

## 決めたこと（推奨案の採用）

- PKCE（S256）と `state` を使う。scope は要求しない（`GET /user` の数値 `id` だけを使う）。
- GitHub のアクセストークンは利用者の確認に使うだけで、保存もログ出力もしない。
- 連携の解除、管理者による連携の操作、GitHub Enterprise への対応は作らない（Google にも解除は無い）。
- 設定は `GITHUB_OAUTH_CLIENT_ID`・`GITHUB_OAUTH_CLIENT_SECRET`・`PUBLIC_ORIGIN` の 3 つがすべてあるときだけ有効。PR タイトル取得に使う `GITHUB_TOKEN` とは別。
- GitHub OAuth App の callback URL は `<PUBLIC_ORIGIN>/api/auth/github/callback`。登録と本番の secret 設定は利用者が行う。

## API

| メソッド | パス | 認証 | 内容 |
| --- | --- | --- | --- |
| GET | `/api/auth/github/start?returnUrl=` | 不要 | state の Cookie を付けて GitHub の認可画面へ 302 |
| POST | `/api/users/me/github/start` | Cookie セッション | 連携用の state の Cookie を付けて `{url}` を返す |
| GET | `/api/auth/github/callback?code=&state=` | 不要（連携時はハンドラがセッションを確認） | ログインまたは連携を完了して画面へ 302 |
| GET | `/api/users/me/github` | Cookie セッション | `{linked}` |

無効な設定では `start` と `me` 系は 503、callback は `/login?github=failed` へ 302。API キーでは `me` 系を使えない（Google と同じ）。

### state の Cookie

- ログインは `sb_github_login`、連携は `sb_github_link`。HTTPS では `__Host-` を付ける。`HttpOnly`、`SameSite=Lax`（GitHub からの遷移で送られる必要があるので Strict にしない）、有効 10 分。
- 値は発行時刻・乱数の state・PKCE の verifier・returnUrl。
- GitHub に送る `state` は、ログインでは Cookie の state そのもの、連携では「Cookie の state と開始したセッションの ID」の SHA-256。callback は Cookie（と現在のセッション Cookie）から同じ値を計算し直して、クエリの `state` と比べる。別のセッションでは一致しない。
- callback は一致した方のフローとして扱う。どちらにも一致しないとき（期限切れ、別セッションを含む）は失敗とし、`sb_github_link` があれば `/settings?github=failed`、なければ `/login?github=failed` へ移動する。
- 一致した Cookie は成否にかかわらず消す。どちらにも一致しないときは Cookie を消さない（外部からの遷移で進行中のフローを壊せないようにする。期限に任せる）。
- 連携の認可 URL には `prompt=select_account` を付け、連携するアカウントを利用者が選べるようにする。

### callback の結果

| 状況 | 遷移先 |
| --- | --- |
| ログイン成功 | `/login?returnUrl=<元の URL>`（ログイン済みなので、既存の guestGuard が検証して移動する） |
| ログイン失敗（未連携・無効な利用者・state 不一致・GitHub の拒否や通信失敗） | `/login?github=failed`（`returnUrl` があれば付ける） |
| ログインの回数制限 | `/login?github=limited`（`returnUrl` があれば付ける） |
| 連携成功 | `/settings?github=linked` |
| 連携の競合（利用者か GitHub アカウントが連携済み） | `/settings?github=conflict` |
| 連携の失敗 | `/settings?github=failed` |
| 連携の回数制限 | `/settings?github=limited` |

遷移先は固定の相対パスだけにする。`returnUrl` はクエリに URL エンコードして渡すだけで、サーバーはそこへ直接は移動しない。512 文字を超える `returnUrl` は捨てる。

失敗の理由は画面に出し分けない（どの GitHub アカウントが連携済みかを漏らさない）。

### 安全対策

- 回数制限は Google と同じ仕組みの専用のインスタンス（IP ごとに失敗 5 回で 15 分）。callback は GET で外部のページからも踏ませられるので、state の照合に通らない要求は失敗に数えず、GitHub への通信もしない。数えるのは照合が通った後の失敗だけにする。
- `deploy/nginx.conf` に `location = /api/auth/github/callback` を足し、`access_log off;` と `error_log /dev/null crit;` で code・state を残さない。`limit_req` と proxy の設定は `/api/` と同じにする。Cloud Run のリクエストログはクエリ付きの URL を記録し、アプリからは止められない。code は 1 回限りで短命、PKCE の verifier と client secret が無いと使えないので、この残りは受け入れる。
- GitHub への要求はタイムアウト 10 秒、応答本文は 64 KiB まで。リダイレクトは追わない。
- 監査ログは `auth.login`（`auth_method=github`）と `github.link`。アプリと nginx のログに code・state・token・secret を出さない。
- セッションの発行は既存の `issueSessionAndReply` と同じ処理を使う（応答だけ 302 にする）。
- `POST /api/users/me/github/start` はボードの revision を進めない。

## データ

`user_github_accounts`（`001_schema.sql` と起動時の migration の両方）: `user_id BIGINT` 主キー（`users` への外部キー、ON DELETE CASCADE）、`github_id BIGINT` UNIQUE。

## 画面

- `GET /api/public-config` に `githubLogin: true` を足す（有効なときだけ）。client ID は画面に渡さない。
- ログイン画面: 「GitHub でログイン」ボタン。押すと `returnUrl` を付けて `/api/auth/github/start` へ移動する。`?github=failed|limited` はエラー文を表示する。Firebase 設定の有無にかかわらず表示する。
- 設定画面: 「GitHub アカウント連携」節。連携済みかを表示し、未連携なら「GitHub と連携」ボタン。`?github=` の結果を表示する。

## 配備と文書

- `scripts/deploy-gcp.sh` は、環境変数 `GITHUB_OAUTH_CLIENT_ID` と `GITHUB_OAUTH_CLIENT_SECRET` が両方あるときだけ、client ID を env に入れ、secret は `ANTHROPIC_API_KEY` と同じ仕組み（`OPT_SECRET_*`。Secret Manager に書いてマウントする）で渡す。
- `.env.example`、`compose.yaml`、`README.md`（OAuth App の登録手順）、`SECURITY.md`、`docs/api.md`、`docs/openapi.yaml` を更新する。

## テスト

- Go: state Cookie の発行と照合（期限切れ・不一致・別セッション・再利用）、callback の全分岐（偽の GitHub サーバー）、repository の契約（memory と MySQL）、migration、ルート一覧、revision の除外、public-config、wiring。
- フロント: ログイン画面と設定画面のボタンと結果表示、API のリクエスト。
- 実際の GitHub との通し確認は OAuth App の登録後に利用者が行う。
