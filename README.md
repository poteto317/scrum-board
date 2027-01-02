# scrumboard

スクラムを学びながら育てる、Angular + Go + MySQLのかんばんMVPです。

## できること

- Todo / Doing / Review / Done / Closeの5列から始めるボード（プロジェクトごと）
- ワークスペース内のプロジェクトでボード／バックログの表示を切り替え（ヘッダーで作成・改名・空プロジェクトの削除、詳細から所属移動）。列とその並び順、カードの配置はプロジェクトごと
- プロジェクトごとの参加者（プロジェクト画面の「参加者」で確認・招待・削除。作成者は招待し、相手が承認すると参加者になる。管理者はすぐに追加できる。参加していないプロジェクトは見えない。管理者は全プロジェクトを扱える）
- プロジェクトごとの技術情報のページ（プロジェクト画面の「技術情報」から開く。技術スタック・インフラ・環境・その他の 4 欄を、参加者と管理者が読み書きできる。参加者の全員に見えるので、秘密の値は書かない）
- 会員登録（任意。`SIGNUP_ENABLED=true` のときだけ、誰でもアカウントを作れる。[会員登録](#会員登録)）。管理者以外が作れるプロジェクトは 1 人 3 件まで
- お試し（任意。`TRIAL_ENABLED=true` のときだけ、誰でもアカウント無しで、見本のデータが入った自分専用の環境を 24 時間使える。[お試し](#お試し)）
- 任意のステータス列をプロジェクトの末尾へ追加（プロジェクト内で同名不可・1〜60文字）
- アイテムの追加（追加ダイアログにステータス選択は無く常に Todo）、詳細表示、編集、削除
- 詳細画面でステータスを選択して移動（移動先列の末尾へ）
- ボード上でアイテムをドラッグ＆ドロップし、列内の並べ替えと別ステータスへの移動（マウスはアイテムを掴んで動かし、指はアイテムを長押し。上詰め配置ではアイテムにフォーカスして上下矢印キーでも列内を移動。アイテム本文のクリックは詳細へ遷移、右上のボタンでリンクをコピー）
- ボードツールバーの「自由配置」トグルで、既定の上詰め（`pack`）と空きを許す自由配置（`free`）を切り替え。自由配置では列間移動しても高さを保ち、同列内ドラッグで縦位置を変えられる（上下矢印キーでの並べ替えは上詰め時のみ）
- ボードの Done は、見出しのボタンで更新日時の新しい順に切り替えられる（ブラウザごとの表示で、保存した並び順は変わらない。自由配置では使えない）
- アイテムは列内に縦積み（列ごとの縦スクロールは無く、長い列はページを縦スクロール）。列が増えたらボード内で横スクロール
- ボードは5秒ごとに最新の状態へ自動で更新（アイテムや列のドラッグ中・保存中・レイアウト切替中・追加モーダル表示中は更新しません）
- プロダクトバックログ（全ステータスの優先順位リスト。ドラッグ／キーボードで並び替え、バックログからも新規追加・常に Todo）
- Done・Closeから10日経過したアイテムと、Doneが30件を超えたときの古いアイテムのプロジェクト別アーカイブ（サイドバーの「アーカイブ」から参照、編集権限があれば元の列へ解除）
- MySQLへの永続化
- APIで下書き（タイトル・説明）を渡すと、AI（Claude）が整えたTodoのアイテムを起票（任意。`ANTHROPIC_API_KEY`を設定したときだけで、料金が発生し、下書きがAnthropicへ送信されます。[OpenAPI: refined](docs/openapi.yaml)）
- 「AIに聞く」で、Claude と OpenAI のモデルを選んで質問（任意。`ANTHROPIC_API_KEY`・`OPENAI_API_KEY`のうち、設定したものだけが選べます。[OpenAI を使う](#openai-を使う)）

## ステータス（列）と表示の設定

ステータスの列、列の並び順、カードの配置（上詰めか自由配置か）は、プロジェクトごとの設定です。参加者は誰でも変えられ、ほかのプロジェクトには影響しません。新しいプロジェクトは Todo、Doing、Review、Done、Close の 5 列で始まります。列は削除できません。プロジェクトを削除すると、その列と設定も消えます。

アイテムを別のプロジェクトへ移すと、移動先の同じ名前の列に入ります。同じ名前の列が無ければ Todo に入ります。

## プロジェクトの対象環境

「プロジェクト管理」の一覧には、各プロジェクトの対象環境がラベルで表示されます。作成者と管理者は「対象環境」ボタンで開くダイアログから、Web、Android、iOS、iPadOS、Windows、Mac、Linux を複数選んで保存できます。iPhone と iPad の両方に対応する場合は iOS と iPadOS を選びます。選んだ環境は参加者全員のヘッダーに表示されます。すべてのチェックを外して保存すると、表示を消せます。

## ボード共有 URL

ログイン後に `/?project=<プロジェクトID>` を開くと、そのプロジェクトのボードが表示されます（例: `/?project=2`）。アドレスバーやコピーしたリンクでは ID の代わりにプロジェクト名（`/?project=scrum-board`）になります（同名がある場合と数字だけの名前は ID のまま）。プロジェクト名を変えると、変える前の名前を含む URL は開けなくなります。不正・未知の ID や名前はエラー表示し、黙って別プロジェクトには切り替えません。ヘッダーでプロジェクトを切り替えると、アドレスバーの `project` も更新されます。

## 最短で起動（Docker）

Docker Desktopを起動してから、このディレクトリで実行してください。

```sh
cp .env.example .env
chmod 600 .env   # 手元の .env は所有者のみ読める権限を推奨
docker compose up -d --build
```

`backend/Dockerfile` の Go と Alpine のイメージは、版の途中までしか固定していません。手元に古いイメージが残っていると、脆弱性の修正前の Go でビルドします。`docker compose build --pull` で作り直し、`docker compose up -d` で入れ替えてください（本番の `deploy/Dockerfile` は、ダイジェストで固定しています）。

**パスワードについて:** `.env.example` の `DB_PASSWORD`（初期値 `scrum_dev`）と `MYSQL_ROOT_PASSWORD`（初期値 `root_dev_only`）、および初期 admin（`AUTH_USER` / `ADMIN_INITIAL_PASSWORD`、既定 `admin` / `local_dev_admin`）はローカル Docker 専用です。共有サーバーやインターネットへ出す環境では必ず別の強いパスワードへ変更し、開発用の値をそのまま使わないでください。空の DB では API 起動時に admin をシードします（`ADMIN_INITIAL_PASSWORD` は 8 文字以上。`AUTH_PASSWORD` を使う場合は必ず別値）。

**プロジェクトの参加者について:** この機能を入れて最初に起動したとき、その時点の全ユーザーが、その時点の全プロジェクトの参加者になります。その後に管理者が作ったユーザーは、参加者になる（管理者が追加するか、招待を承認する）まで、プロジェクトが見えません。カバレッジや行数の記録に使うユーザーを新しく作った場合も、記録先のプロジェクトへの追加（管理者が行う）が必要です。この機能より前の版に戻すと、全プロジェクトが全員に見え、外した人のプロジェクト用の API キーも使えるようになります。戻している間に作ったプロジェクトは参加者が 0 人になるので、もう一度更新した後に管理者が追加してください。

**ラベルについて:** ラベルはプロジェクトごとです。この版を入れて最初に起動したとき、共有だったラベルを、使っているプロジェクトごとに分けます。アイテムに付いているラベルの名前と色は変わりません。どのアイテムにも付いていないラベルは、並び順で先頭のプロジェクトだけに残ります（ゴミ箱とアーカイブのアイテムに付いていれば、使っているものとして分けます）。新しいプロジェクトのラベルは 0 件から始まり、プロジェクトを削除するとそのラベルも消えます。

- 公開の直前に、データベースのバックアップを取ってください。
- 公開が終わるまでと、起動に失敗したときは、ラベルの変更と削除、プロジェクトの削除をしないでください。公開の前に、利用者にも知らせてください。前の版の画面には全プロジェクトのラベルが並び、同じ名前が何件も見えます。重複と思って消すと、ほかのプロジェクトのアイテムから外れ、元に戻せません。
- 公開が終わったら、ラベルやプロジェクトを消す前に、サーバーをもう一度起動してください。手元の Docker では `docker compose restart api` を実行します。Cloud Run では、同じコミットと同じ設定で `./scripts/deploy-gcp.sh` をもう一度実行します。1 回目の公開の完了より後の時刻で、ログに `API listening` が出ていれば済んでいます。公開中に前の版が付けたほかのプロジェクトのラベルは、この起動で直ります。それより前に元のラベルやプロジェクトを消すと、アイテムから外れ、元に戻せません。
- 起動に失敗したときは、原因を直して公開し直してください。ラベルの分割は、止まった所から再開します。前の版には戻さないでください。

**列と表示の設定について:** 列はプロジェクトごとです。この版を入れて最初に起動したとき、共有だった列を、表示対象のプロジェクトと、使っているプロジェクトのそれぞれに分けます。列の名前と並び順、アイテムがどの列にあるかは変わりません。カードの配置と携帯の画面で最初に開く列は、それまでの設定を全部のプロジェクトに写します。

- 公開の前に、MCP サーバーを使っている人は `mcp/` で `npm run build` をやり直してください。古い `dist` のままだと、`projectId` を指定しても使用中のプロジェクトの列から選んでしまいます。
- 公開の直前に、データベースのバックアップを取ってください。
- 公開を始めてから、公開が終わってサーバーをもう一度起動し直すまで、プロジェクトの作成と削除、列の追加をしないでください。公開の前に、利用者にも知らせてください。もう一度起動する方法は、上の「ラベルについて」と同じです。公開中に前の版が残した列の食い違いは、この起動で直ります。
- 起動に失敗したときは、原因を直して公開し直してください。列の分割は、止まった所から再開します。**前の版には戻さないでください。** 前の版は、同じ名前の列が複数ある状態を扱えません。
- 公開が終わったら、前から開いていた画面は読み込み直してください。列の内部の番号が変わるため、そのままではステータスや繰り返しのルールの保存、AI の提案の適用が断られることがあります。絞り込みを保存すると、ステータスの選択が外れることもあります。

**絞り込みとヘッダーメニューについて:** ボードとバックログの絞り込みと、ヘッダーメニューで隠す項目は、利用者ごと・プロジェクトごとの設定です。この版を入れて最初に起動したとき、全員で共有していた設定を、そのときの利用者が使えるプロジェクトのそれぞれに写します。その後は、互いに影響しません。

**コマンドのテンプレートの見える範囲について:** この版から、共通のコマンドのテンプレートは、管理者と、管理者が作ったプロジェクトの参加者だけに見えます。会員登録を使わない環境でも変わります。見えなくなる人は、公開の前に次で調べられます（会員登録した人は除いています）。引き続き使ってもらうときは、管理者が作ったプロジェクトの参加者に加えてください。

```sql
SELECT u.id, u.login_name, u.display_name FROM users u
WHERE u.role <> 'admin' AND u.disabled = 0
  AND NOT EXISTS (SELECT 1 FROM user_signups s WHERE s.user_id = u.id)
  AND NOT EXISTS (SELECT 1 FROM trial_users t WHERE t.user_id = u.id)
  AND NOT EXISTS (
    SELECT 1 FROM project_members m JOIN projects p ON p.id = m.project_id
    LEFT JOIN users creator ON creator.id = p.created_by_user_id
    WHERE m.user_id = u.id AND (creator.id IS NULL OR creator.role = 'admin'));
```

**認証について:** ブラウザではアプリのログイン画面で認証し、Cookie セッションを使います。初期管理者のログイン名はシード時の `AUTH_USER`、初期パスワードは `ADMIN_INITIAL_PASSWORD` です。変更後は現在のパスワードを使ってください。Firebase 設定時はメールアドレスとパスワードでログインします。CLI はユーザー API キーを推奨します。ブラウザ・API ともに Basic 認証は使用できません。各 API の認証要件は [OpenAPI](docs/openapi.yaml) を参照してください。Compose はローカル専用です。

- アプリ: http://localhost:4200
- Go API: http://localhost:8080/api/board
- MySQL: `127.0.0.1:3307` / DB `scrumboard` / user `scrum`
- 開発用パスワード: `.env` の `DB_PASSWORD`（上記のローカル専用初期値）

画面、API、MySQLをすべてコンテナで起動します。APIの起動はMySQLのhealthcheck成功を待ちます。画面からのAPI通信はNginxがGoへ転送するため、ブラウザーのCORS設定は不要です。

```sh
docker compose ps
docker compose logs -f api
docker compose stop          # 停止。データは保持
docker compose start         # 再開
docker compose down          # コンテナを削除。データボリュームは保持
```

MySQLのデータはComposeの名前付きボリューム`mysql_data`に保存します。`database/init/001_schema.sql`は**空のデータボリュームの初回起動時だけ**実行され、再起動時にサンプルは増えません。SQLファイルの編集は既存DBへ自動反映されません。今後のスキーマ変更ではバージョン管理したマイグレーションを追加してください。

完全に初期化する必要がある場合だけ `docker compose down -v` を使用します。これは保存したアイテムと列もすべて削除します。既存ボリュームがある状態で`.env`のDBパスワードを書き換えても、MySQLのユーザーパスワードは変わりません。

ポートが競合する場合は`.env`の`WEB_PORT`、`API_PORT`、`MYSQL_PORT`を変更してください。画面のコンテナ間通信はポート変更の影響を受けません。

## コードを編集しながら開発する（画面の自動反映）

### Dockerのまま（推奨）

静的な `web`（Nginx）の代わりに、`ng serve` の `web-dev` を同じポートで起動します。CSS/HTML/TSを保存するとブラウザーへ自動反映されます。

```sh
./scripts/dev-web.sh
# または
docker compose stop web
docker compose --profile dev up -d web-dev
```

`web` と `web-dev` はどちらも `${WEB_PORT:-4200}` を使うため同時には起動できません。`docker compose --profile dev up` をサービス名なしで実行すると両方上がってポートが衝突することがあるので、上記のとおり `web` を止めてから `web-dev` だけを起動してください（`./scripts/dev-web.sh` 推奨）。

- アプリ: http://localhost:4200
- コンテナ起動のたびに `npm ci` が走るため、数十秒かかることがあります（`docker compose --profile dev logs -f web-dev`）
- 静的配信に戻す: `docker compose --profile dev stop web-dev && docker compose up -d web`

### ホストで Angular / Go を動かす場合

ホストにはNode.js 24（24.14.1で確認）、npm、Go 1.26以降を用意してください。Angular 21とTypeScript 5.9を利用しています。依存は`package-lock.json`と`go.sum`に記録しています。

まずMySQLだけをDockerで起動します。全コンテナを起動済みならAPIと画面のポートを空けます。

```sh
docker compose stop web api
docker compose --profile dev stop web-dev
docker compose up -d db
```

別々のターミナルで実行します。

```sh
# ターミナル1: Go API
cd backend
go mod download
go run ./cmd/server
```

```sh
# ターミナル2: Angular（変更を自動反映）
cd frontend
npm ci
npm start
```

http://localhost:4200 を開きます。Angular開発サーバーの`proxy.conf.json`が`/api`を`127.0.0.1:8080`へ転送します。コンテナ内の `web-dev` は `proxy.docker.json` で `api` サービスへ転送します。

Goの環境変数（ホストで`go run`する場合、ルートの`.env`は自動読込しません）:

| 変数 | ホスト開発の既定値 |
| --- | --- |
| `DB_ADDRESS` | `127.0.0.1:3307`（`DB_SOCKET` 未設定時の TCP 接続先） |
| `DB_SOCKET` | 空（未設定時は TCP。Cloud SQL などでは例: `/cloudsql/PROJECT:REGION:INSTANCE`） |
| `DB_TLS` | 空（オフ）。`true` で TCP 接続を TLS にし、サーバー証明書をシステムのルート証明書と `DB_ADDRESS` のホスト名で検証する（TiDB Cloud Starter など公開エンドポイント向け。Unix ソケットでは無視。`true`/`false` 以外の値はオンとみなす） |
| `DB_USER` | `scrum` |
| `DB_PASSWORD` | `scrum_dev`（ローカル専用。公開環境では変更必須） |
| `DB_NAME` | `scrumboard` |
| `LISTEN_ADDRESS` | `127.0.0.1:8080` |
| `ANTHROPIC_API_KEY` | 空（未設定なら、AI 起票・アイテム単位のチャットと、`provider` を指定しない校正が 503。「AIに聞く」で Claude を選べない） |
| `ANTHROPIC_MODEL` | 空（`claude-haiku-5-5`。`effort`に対応したモデルのみ） |
| `OPENAI_API_KEY` | 空（未設定なら「AIに聞く」で OpenAI を選べない。[OpenAI を使う](#openai-を使う)） |
| `OPENAI_MODEL` | 空（`gpt-6-luna`。画像の入力・ツール・`low`の推論に対応したモデルのみ） |
| `AI_CHAT_DAILY_LIMIT` / `AI_FORMAT_DAILY_LIMIT` | `20`（1 人 1 日の「AIに聞く」の件数と、校正・AI 起票の件数。`0` は上限なし。[docs/ai-ops-limits.md](docs/ai-ops-limits.md)） |
| `AI_SELF_SIGNUP_DAILY_LIMIT` | `200`（自分で登録した人とお試しの人の、全員の合計の 1 日の AI の件数。`0` は上限なし） |
| `SIGNUP_ENABLED` / `SIGNUP_DAILY_LIMIT` | 空（無効）／ `100`（会員登録の可否と、24 時間に登録できる人数。[会員登録](#会員登録)） |
| `TRIAL_ENABLED` / `TRIAL_DAILY_LIMIT` | 空（無効）／ `50`（お試しの可否と、24 時間に始められる数。[お試し](#お試し)） |
| `AI_RATE_LIMIT_PER_MINUTE` ほか | 既定オフ／長さ・maxTokens 上書きは [docs/ai-ops-limits.md](docs/ai-ops-limits.md) |
| `ATTACHMENT_GCS_BUCKET` | 空（未設定なら画像・動画のアップロードは503。ローカルテストは MemoryBlobStorage）。Cloud Run では `deploy-gcp.sh` が作成・権限付与・設定する（詳細はスクリプトの冒頭） |

変更した値は`DB_PASSWORD=... DB_ADDRESS=127.0.0.1:3307 go run ./cmd/server`のように渡してください。APIのポートを変えた場合は`frontend/proxy.conf.json`も合わせます。

## 構成と学習の読み順

```text
frontend/src/app/
  models.ts            JSONの型
  api.ts               API呼び出しの窓口（各api-*.tsへ委譲）
  api-*.ts             業務ごとのHttpClient呼び出し（auth・board・item・ai・sprint・record・template・workspace）
  api-query.ts         projectIdのクエリの組み立て
  api-error.ts         通信失敗の表示文言
  form-validation.ts   Unicode対応のフォーム入力検証
  board.ts/html/css     ボードの表示と操作（列追加の処理など）
  add-*-panel.ts/html  追加フォームの表示（列はボード、アイテムはボードとバックログ）
  add-item-draft.ts    ボード・バックログのアイテム追加の状態と作成の処理
  project-record-list.ts  カバレッジ・性能の記録の一覧の読み込み・読み直し・削除
  record-chart.ts      カバレッジ・性能の記録の推移グラフの座標
  id-list.ts           id の配列への追加と除去
  project-setting-sync.ts    ヘッダーメニューと一覧の絞り込みの設定を、プロジェクトごとに持つ
  workspace-setting-sync.ts  上の 1 プロジェクト分の読み込みと保存
  project-visibility.ts      ヘッダーの選択の一覧から隠したプロジェクトと、その保存
  test/                スペックで使う補助（dialog の差し替え、Item のテストデータ）
  column-drag.directive.ts  列の並べ替え操作
  command-menu*.ts     ボード・バックログのコマンドメニューと、3画面で使うメニューの一覧
  item-copy-actions.ts ボード・バックログのリンクのコピーとコマンドメニューの生成
  archive.*             プロジェクト別アーカイブ一覧・解除
  item-detail.*        詳細・編集・ステータス変更・削除
  modal.ts             native dialogのフォーカス管理
  app.routes.ts        画面のルーティング
backend/
  cmd/server/main.go   DB接続・HTTP起動・タイムアウト・正常終了
  cmd/server/wiring.go APIキーの有無によるAI機能の組み込み
  cmd/server/migrations.go 起動時マイグレーションの一覧と実行
  internal/aiformat/   Claude API（公式Go SDK）で下書きを整える
  internal/aichat/     Claude API（公式Go SDK）でチャットに答える
  internal/openaichat/ OpenAI の Responses API（net/http）でチャットに答える
  internal/aicall/     2 つのチャットに共通の部品（失敗の分類、使用量、ツールの実行）
  internal/kanban/
    model.go           型とRepositoryインターフェース
    handler.go         ミドルウェアの組み立てと全経路の入口（registerAllRoutes）、基本の項目の経路と処理。経路の登録は機能のファイルごとの registerXxxRoutes
    http_transport.go  JSONの受け取り・ID解析・HTTP応答
    validation.go      タイトル・説明・列名の入力検証
    agent_assignee.go  エージェントが Todo から動かすときの対応者の必須化
    status_handler.go  タスク番号と列名による状態変更（PATCH /api/items/by-number/{number}/status）
    assignee*.go       対応者ラベルの正規化・専用PATCH・起動時マイグレーション
    repository.go      プレースホルダー付きSQL、更新トランザクション
    history*.go        変更履歴の追記・移行・ページング・復元
    refined*.go        AIで整えてTodoに起票するAPI（POST /api/items/refined）とテスト
    numbering.go       タスク番号表の作成・既存アイテムの採番（API起動時に実行）
    handler_test.go    DBに依存しないAPIテスト
    status_handler_test.go         状態変更APIのDBに依存しないテスト
    assignee_handler_test.go       対応者APIのDBに依存しないテスト
    numbering_integration_test.go  実MySQLの採番テスト（専用DBが無ければskip）
    status_integration_test.go     実MySQLの状態変更テスト（同上）
 database/init/        初期スキーマとサンプル（番号表はAPI起動時にGoが作成）
 scripts/smoke.py      実MySQLに対するHTTP受け入れ確認
 compose.yaml         3サービスとデータボリューム
```

1. `models.ts`と`model.go`で画面とAPIの共通データを読む。
2. `board.ts`のSignalsと`computed`で一覧表示の状態を追う。
3. `item-detail.ts`のReactive Formsと`api-item.ts`で、入力→HTTP→画面更新を追う。
4. `handler.go`→`Repository`→`repository.go`でGo側の処理を追う。
5. SQLの外部キー・一意制約とGoのエラー応答の関係を見る。

Angularのstandalone components、Router、HttpClient、Reactive Forms、Signalsを使用。Goは標準`net/http`と`database/sql`、MySQL接続には`go-sql-driver/mysql`を使用しています。Claudeの呼び出しには公式のAnthropic Go SDK（`anthropic-sdk-go/v2`）を使います。SDKを使うのは`internal/aiformat`・`internal/aichat`と、組み立てを行う`cmd/server/wiring.go`（テストで接続先を差し替えるオプションの型だけ）で、`internal/kanban`は依存しません。OpenAIの呼び出しは標準の`net/http`だけです。ORMや大規模な状態管理ライブラリは導入せず、学習で処理を追える構成にしています。

## API

HTTP API の**契約正本**は [OpenAPI（`docs/openapi.yaml`）](docs/openapi.yaml) です。AI／CLI 向けの短い入口は [docs/api.md](docs/api.md)（非規範）です。

| Method | Path | 目的 |
| --- | --- | --- |
| GET | `/api/board` | ボード取得 |
| POST | `/api/columns` | プロジェクトへ列追加（`?projectId=` 任意） |
| POST | `/api/items` | アイテム追加 |
| PUT | `/api/items/order` | アイテム並び替え・列間移動 |
| PATCH | `/api/board/settings` | プロジェクトのボード設定の部分更新（`?projectId=` 任意） |
| POST | `/api/items/proofread` | タイトルと説明（4000文字以内）をAIで校正し、保存せずに返す。任意の `provider`・`model` で AI を選べる（[docs/api.md](docs/api.md)） |
| POST | `/api/items/refined` | AI 整形して Todo 起票 |
| GET/POST/DELETE | `/api/projects/{id}/ai-chat` | プロジェクト単位の AI チャット（いちばん新しい会話の取得・質問・自分の会話を全部消す。AI はそのプロジェクトのアイテムを検索して答える） |
| GET | `/api/projects/{id}/ai-conversations` | プロジェクト単位の AI チャットの会話の一覧（自分の会話だけ。更新の新しい順） |
| GET/DELETE | `/api/projects/{id}/ai-conversations/{cid}` | 会話 1 つの取得（メッセージ付き）・削除 |
| GET | `/api/items/{id}` | アイテム詳細（内部 ID） |
| GET | `/api/items/by-number/{number}/history` | 変更履歴 |
| GET | `/api/items/by-number/{number}` | アイテム詳細（公開番号） |
| PATCH | `/api/items/by-number/{number}/status` | ステータス（列名）変更。画面以外から Todo のアイテムを動かすときは `assignee`（Cursor / Claude / Codex / Antigravity）が必須 |
| PATCH | `/api/items/by-number/{number}/assignee` | 対応者変更 |
| PATCH | `/api/items/{id}` | アイテム部分更新 |
| DELETE | `/api/items/{id}` | 削除 |
| GET | `/api/archive?projectId={id}&limit=&before=` | プロジェクト別アーカイブ一覧（既定 limit 50・応答 `{items,nextBefore}`） |
| POST | `/api/items/{id}/unarchive?projectId={id}` | アーカイブ解除して元の列（Done または Close）へ戻す |
| POST | `/api/archive/auto-archive` | Done・Closeから10日経過したアイテムと、Doneの30件を超えた古いアイテムを自動アーカイブ（Scheduler token または管理者セッション） |
| GET | `/api/command-templates` | コマンドテンプレート一覧（管理者と、管理者が作ったプロジェクトの参加者。ほかの人には空） |
| POST | `/api/command-templates` | コマンドテンプレート追加 |
| PATCH | `/api/command-templates/{id}` | コマンドテンプレート更新 |
| DELETE | `/api/command-templates/{id}` | コマンドテンプレート削除 |
| GET/PUT | `/api/items/by-number/{n}/command-templates` | アイテムの表示セット（テンプレートを見られない人には、GET は空、PUT は 403） |
| GET/PUT | `/api/command-template-defaults` | 新規アイテム初期テンプレート（見られない人には空。PUT は管理者のみ） |
| POST | `/api/command-templates/apply-to-all-items` | 全アイテム表示セット置換 |
| GET | `/api/health` | 起動確認 |

フィールド・ステータスコード・認証要否の詳細は OpenAPI を参照してください。

## カバレッジ記録の自動アップロード

手入力のほか、CI / 手元から `POST /api/coverage-records?projectId=` へ投稿できます（カバー範囲は backend `./internal/kanban/`。`-race` 無し。リポジトリ全体の検証コマンドとは別）。

```sh
# go coverprofile から投稿（要ログイン用 env）
cd backend && go test ./internal/kanban/ -coverprofile=coverage.out
cd ..
node scripts/upload-coverage-record.mjs \
  --from-go-cover backend/coverage.out \
  --branch "$(git branch --show-current)" \
  --commit "$(git rev-parse HEAD)" \
  --note "local kanban cover"
```

環境変数: `SCRUM_BOARD_BASE_URL`、`SCRUM_BOARD_LOGIN_NAME`、`SCRUM_BOARD_LOGIN_PASSWORD`、`COVERAGE_PROJECT_ID`。GitHub Actions では `.github/workflows/coverage-upload.yml` が記録します（今は Actions を無効にしているので動きません。ステップ内で env が揃っているときだけ upload。未設定は skip）。詳細は `node scripts/upload-coverage-record.mjs --help`。

## コード行数の記録

画面 `/code-lines`（表示と削除のみ）に、プロジェクトをリポジトリとみなしてプロダクトコードとテストコードの行数を記録します。数えるのは git の追跡中ファイルの、空白だけの行を除いた行です。

```sh
# 数えるだけ（ログインも送信もしない）
node scripts/upload-code-lines-record.mjs --dry-run --dir /path/to/repository

# 投稿（ブランチとコミットは git から取る。未コミットの変更があれば --commit が必要）
node scripts/upload-code-lines-record.mjs --dir /path/to/repository --project-id 1
```

環境変数: `SCRUM_BOARD_BASE_URL`、`SCRUM_BOARD_LOGIN_NAME`、`SCRUM_BOARD_LOGIN_PASSWORD`、`CODE_LINES_PROJECT_ID`。このリポジトリの `.github/workflows/code-lines-upload.yml` は `main` への push ごとに記録しますが、今は Actions を無効にしているので動きません（プロジェクト ID は `CODE_LINES_PROJECT_ID`、無ければ `COVERAGE_PROJECT_ID`。未設定は skip）。対象の拡張子と除外、テストコードの判定は `scripts/count-code-lines.mjs` を参照してください。

## パフォーマンス計測記録のアップロード

計測ツールから `POST /api/perf-records?projectId=` へ投稿できます（画面 `/perf` は表示専用）。

```sh
node scripts/upload-perf-record.mjs --file record.json --project-id 1
```

`--file` の JSON は `{ "label", "samples": [{ "path", "medianMs", ... }], "note?", "source?" }`。プロジェクト ID は `--project-id` または `PERF_PROJECT_ID` / `COVERAGE_PROJECT_ID`。認証 env はカバレッジアップロードと同型。詳細は `node scripts/upload-perf-record.mjs --help`。

## 検証

```sh
cd backend
go test -race ./...
go vet ./...
```

```sh
cd frontend
npm test -- --watch=false
npm run build
```

smokeは実DBでCRUD、ステータス変更、部分更新、Unicode、列の追加、重複列、不正入力、削除後の404を確認します。ボード等の API はアプリログイン（Cookie）が追加で必要なため、smoke を動かす場合は事前ログインで `sb_session` を付与してください。テストアイテムは削除しますが、追加した列`Smoke`は次の実行でも使うため残します。削除したタスク番号は再利用しないため、実行のたびに番号が1つ消費されます。普段使いのスタック（既定のポート8080 / 4200）では実行せず、プロジェクト名とポートを変えた使い捨てのスタックに対して、プロジェクトルートから実行してください。

```sh
MYSQL_PORT=3317 API_PORT=8081 WEB_PORT=4201 docker compose -p scrumboard-smoke up -d --build
API_URL=http://127.0.0.1:8081 python3 scripts/smoke.py
# Web側のAPI転送（nginx経由）も確認
API_URL=http://127.0.0.1:4201 python3 scripts/smoke.py
docker compose -p scrumboard-smoke down -v
```

`-p scrumboard-smoke` のスタックは専用のデータボリュームを持つため、`down -v` は使い捨て側だけを削除します。`-p` を付け忘れると普段使いのデータボリュームを削除するので、必ず付けてください。初期サンプルアイテムを削除・移動した状態などでは、初期サンプルを前提とする検査に注意してください。

### マージの前の検査

脆弱性（`govulncheck`、`npm audit`）、秘密情報（`gitleaks`）、デプロイの設定の検査です。GitHub Actions を無効にしているため、`dependency-vuln` と `secret-scan` のワークフローの代わりに、main に入れる前に手元で実行します。Git と Docker が必要で、数分かかります。

```sh
git fetch origin && git rebase origin/main
./scripts/security-checks.sh
```

検査するのはコミット済みの内容（`HEAD`）と、その履歴です。Dependabot やほかの人の PR は、手元に取り出さずに、main で番号を指定して検査します。main より古い PR は断られるので、先に rebase します（Dependabot は、PR に `@dependabot rebase` と書く）。

```sh
git switch main && git pull
git fetch origin pull/<番号>/head
./scripts/security-checks.sh FETCH_HEAD
```

コミットの中身は、認証情報を渡さない使い捨てのコンテナの中だけで動かします。コミットが検査のスクリプトや設定を変えたり消したりしていると、最後にそのファイル名を表示するので、差分を読んでください。

`gitleaks` が誤って見つけたものは、まだ main に無いコミットなら、そのコミット自体を書き直して消します（履歴を全部調べるので、後のコミットで直しても消えません。ほかの人の PR は、作った人に直してもらいます）。既に main にあるものだけ、本物の秘密情報ではないことを確かめてから、表示された `Fingerprint` をそのまま `.gitleaksignore` に書きます。コミットの番号を除いた形では書きません。後から同じ行に入った本物も見逃すためです。

## 今後の拡張とMVPの範囲

今回はローカル学習用・単一ボードの構成です。アプリにはセッションログインとロール／ACL があります（詳細は最短起動節と `SECURITY.md`）。複数テナント、リアルタイム共同編集などは含みません。各サービスはホストのループバックアドレスにだけ公開します。

アイテム数の上限は、管理者以外が作ったプロジェクトだけにあります（2,000 件。管理者の操作は除きます）。一覧は一括取得なので、大規模データに進む段階でページングや仮想スクロールを追加できます。同時編集は最後の保存が優先です。

拡張の例:

- ボードIDとスプリントIDを追加
- 更新競合の検出とより細かい認可を追加
- DBマイグレーションツールを導入

依存監査ではAngular CLI配下の開発ツールにmoderateの指摘が残っています（glob/minimatch系）。互換性のないCLIへの強制ダウングレードは行っていません。配信用コンテナにはNode.js/CLIを含めず、ビルド済み静的ファイルだけを配置します。

公式資料: [Angular互換表](https://angular.dev/reference/versions)、[Go標準HTTP](https://pkg.go.dev/net/http)、[MySQLドライバー](https://pkg.go.dev/github.com/go-sql-driver/mysql)、[MySQL 8.4](https://dev.mysql.com/doc/refman/8.4/en/)。

APIへ直接、不正なUTF-8や片側だけのサロゲートエスケープを送った場合は、Go標準JSONデコーダーが置換文字`�`に変換します。このような破損入力の厳密な拒否は今後の改善事項です。通常の画面入力では発生しません。

## タスク番号と既存DBの移行

画面の `ITEM-001` などはAPIの `number` を表示します。`number` は詳細URLにも使い、`id` は内部の識別子として更新・削除に使用します。例として `id: 18, number: 3` のアイテムは `/items/3` で `ITEM-003` と表示されます。画面は `GET /api/items/by-number/3` で取得した内部IDを使って保存・削除します。

API起動時に `item_numbers` と `item_number_sequence` を冪等に作成し、未採番アイテムを作成日時・内部ID順で採番します。既存アイテムのID・本文・ステータス・日時は書き換えません。サンプルだけのDBではサンプルが1、その後の最初の作成が2になります。作成失敗は番号を消費せず、削除した番号は再利用しません。再起動・編集・ステータス移動でも一度発行した番号を維持します。

既存データのある環境では、APIを止めてバックアップを取得してから更新してください。移行はAPI公開前に実行され、失敗した場合は起動を中止します。旧版と新版のAPIを混在させず、新版が採番を終えてから公開します。バックフィルと新規採番は同じカウンター行をロックし、トランザクションで番号とアイテムを一緒に確定します。初期SQLの再実行やデータボリュームの削除は不要です。

旧版へコードを戻しても `items` 本体は維持できますが、旧画面のURLと番号表示は内部ID方式へ戻ります。番号表の削除・再作成は番号の同一性を失うため行わないでください。

実MySQLの採番テストは、使い捨てDB `scrumboard_numbering_test` と `scrumboard_numbering_test_fresh` が必要です。`KANBAN_TEST_DSN` が未指定ならskipし、別名のDBは拒否します。テストはこの2つのDB内のテーブルだけをリセットします。

```sh
cd backend
KANBAN_TEST_DSN='scrum:scrum_dev@tcp(127.0.0.1:3308)/scrumboard_numbering_test?parseTime=true' go test -race -count=1 ./...
```

利用中の `scrumboard` では実行せず、専用のMySQLコンテナにテストDBと権限を用意してください。SQLの行ロックについては [MySQL公式資料](https://dev.mysql.com/doc/refman/8.4/en/innodb-locking-reads.html) を参照できます。

既存DBの更新前バックアップ例（SQLファイルはGit除外の `backups/` に保存）:

```sh
umask 077
mkdir -p backups
docker compose stop api
docker compose exec -T db sh -c 'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" exec mysqldump --default-character-set=utf8mb4 -uroot --single-transaction --databases "$MYSQL_DATABASE"' > "backups/scrumboard-$(date +%Y%m%d-%H%M%S).sql"
```

ダンプの終了コードとSQLファイルが正常であることを確認してから、`docker compose build --pull api web` と `docker compose up -d api web` で更新します。ダンプに失敗した場合は更新せず `docker compose start api` で元のAPIを再開してください。UTF-8の文字列を照合するSQLクライアントにも `--default-character-set=utf8mb4` を指定します。

画面URLは表示番号として解釈します。旧画面URLを内部IDとして推測するフォールバックは行いません。例えば `/items/18` はタスク番号18のアイテムを表し、内部ID18のアイテムを意味しません。

### アイテムとGitHub PRの紐付け

アイテム詳細のプロパティでGitHub PRのURLを追加・削除・並べ替え（ドラッグまたは上下ボタン）できます。1アイテムに複数URLを登録でき（件数上限なし）、削除で解除します。APIからは `prUrls` 配列の部分更新が可能です（[OpenAPI](docs/openapi.yaml)）。関連アイテムも同様に並べ替えできます。

非公開リポジトリのPRのタイトルは、`GITHUB_TOKEN`で読めても表示せず、`owner/repo#番号`を出します。読む権限の無い人にも見えるためです。

URLは起動時に `backend/internal/kanban/pr_link.go` が準備する補助表 `item_pr_links` に保存します（1アイテム複数行）。既存のアイテム・番号は変更しません。既存DBの更新では、APIを停止してバックアップを取り、新しいAPIとWebへ切り替えてください。起動時に旧スキーマ（1アイテム1行）から自動移行します。MySQLボリュームの削除や再初期化は不要です。古いAPIに戻してもURLデータは補助表に残りますが、古い画面では表示できません。

更新前のバックアップから復元する場合は、ダンプに含まれない補助表が取り残されないよう、復元の前にAPIを止めて補助表を削除してください。取り残された行は、復元で戻ったアイテムやその後に作ったアイテムと内部IDが重なり、別のアイテムにPR URLや番号が付くおそれがあります。`project_tech_docs`（プロジェクトの技術情報）、`project_members`（プロジェクトの参加者）、`project_invitations`（プロジェクトへの招待）、`user_active_projects`（利用者ごとの使用中のプロジェクト）、`user_hidden_projects`（利用者ごとの、選択の一覧から隠したプロジェクト）、`user_ai_daily_usage`（利用者ごとのAIの今日の件数）、`user_signups`（自分で登録した利用者）、`user_oauth_accounts`（Apple と X のアカウントの連携）に残った行も、内部IDが重なった別のプロジェクトや利用者に適用されるおそれがあります。`trial_users`（お試しの利用者）に行が残ると、内部IDが重なった本物の利用者が、お試しとして消されるおそれがあります。`project_board_settings`（プロジェクトごとの表示の設定）、`user_list_filters`（絞り込み）、`user_header_menus`（ヘッダーメニュー）に行が残ると、復元した設定より優先されます。更新後に保存したPR URLは失われ、番号は次のAPI起動時に作成日時・内部ID順で採番し直されます。

```sh
docker compose stop api
docker compose exec -T db sh -c 'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" exec mysql --default-character-set=utf8mb4 -uroot "$MYSQL_DATABASE" -e "SET FOREIGN_KEY_CHECKS=0; DROP TABLE IF EXISTS item_history, item_pr_links, item_numbers, item_number_sequence, project_tech_docs, project_invitations, project_members, user_active_projects, user_hidden_projects, user_ai_daily_usage, user_signups, trial_users, user_oauth_accounts, project_board_settings, user_list_filters, user_header_menus;"'
docker compose exec -T db sh -c 'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" exec mysql --default-character-set=utf8mb4 -uroot' < backups/<更新前のダンプ>.sql
docker compose start api
```

### 詳細の自動保存

アイテム詳細には保存ボタンがありません。タイトル・説明は入力が600ms止まると自動保存し、入力し続けても最大2秒ごとに保存します。入力欄を離れたときとステータス変更は即時保存します。GitHub PRの追加・削除は操作のたびに即時保存します。日本語変換中の本文は確定まで送信しません。

保存中も編集を続けられ、変更した有効な項目だけを順番にPATCHします。不正入力はそのまま残し、他の有効な項目は保存します。通信失敗では入力を保持し「再試行」を表示します。アプリ内の移動では保存完了を待ち、不正入力や失敗が残れば破棄確認します。リロード・タブ終了でも未保存時はブラウザーの標準確認を使います。未保存の入力をオフラインで永続化する機能は含みません。

### 変更履歴

詳細画面の「変更履歴」から、作成とタイトル・説明・ステータス・PR URLの変更前後を確認できます。自動保存とAPI更新のどちらも同じトランザクションで履歴を残し、値が変わらない再送では増えません。50件ずつ追加表示します。アイテムを削除すると、そのアイテムの履歴も削除されます。

起動時の `backend/internal/kanban/history_migration.go` が補助表 `item_history` を準備し、履歴のない既存アイテムには「履歴機能導入時の状態」を一度だけ保存します。過去の初期値を推定するものではありません。過去記録の復元は `backend/cmd/import-history` と `history_import.go`、画面は `frontend/src/app/item-history.*` を参照してください。

復元記録は「復元した記録」と注記・根拠PRで通常の変更と区別します。バックアップ間の差分は観測時刻であり、正確な操作時刻や途中の全変更を保証しません。作成日時しか分からない場合は初期本文を捏造しません。復元方法とJSON形式は `backend/cmd/import-history` および `history_import.go` を参照してください（HTTP API ではないため OpenAPI 外）。

バックアップを戻すと履歴もその時点へ戻ります。上記の復元手順で補助表を削除する場合、更新後に記録した履歴も失われます。通常の更新でボリュームやテーブルを初期化する必要はありません。

## 本番へのデータ移行（ローカル → Cloud SQL）

ローカル Compose の MySQL に溜まったアイテムを Cloud SQL へ載せる手順です。**インポートが終わってから**、DB 内テキストに残っている `http://127.0.0.1:4200` / `http://localhost:4200` を本番オリジンへ置き換えます。

### 1. ローカルからダンプを取得

API を止めてから、既存 README のバックアップ例と同様に `mysqldump` します（`/docker-entrypoint-initdb.d` の再実行は不要です）。

```sh
umask 077
mkdir -p backups
docker compose stop api
docker compose exec -T db sh -c 'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" exec mysqldump --default-character-set=utf8mb4 -uroot --single-transaction --databases "$MYSQL_DATABASE"' > "backups/scrumboard-cloud-$(date +%Y%m%d-%H%M%S).sql"
```

終了コードと出力ファイルの先頭（`CREATE DATABASE` など）を確認してから次へ進みます。

### 2. Cloud SQL へインポート

Cloud SQL for MySQL 8 上に、本番と同じ DB 名・ユーザー（例: `scrumboard` / `scrum`）を用意したうえでインポートします。公式の [Cloud SQL への SQL インポート](https://cloud.google.com/sql/docs/mysql/import-export/importing) に従い、GCS 経由または `gcloud sql import sql` でアップロードしてください。インスタンスが起動していること、文字セットは `utf8mb4` であることを確認します。

**アイテム #42 の実施記録:** 一時的な authorized network + `mysql` クライアント（TCP）でインポートした。手順の正本は `docs/superpowers/specs/2026-11-15-prod-data-deploy-design.md`。実施結果は `docs/production-deploy-status.md`。GCS は未使用。

### 3. オリジン置換 CLI（インポート後・必須）

本番の `PUBLIC_ORIGIN`（末尾スラッシュなし、例: `https://scrum-board-xxxxx.asia-northeast1.run.app`）を **必ず** 設定してから `rewrite-origins` を実行します。未設定・空は更新せず非0終了です。

対象カラム: `items.title` / `items.description` / `item_history.note` / `item_history.evidence_url` / `command_templates.template`（`{{url}}` プレースホルダはそのまま。展開済み localhost のみ置換）。

**最初は必ずドライラン**で件数を確認します。

```sh
cd backend
export PUBLIC_ORIGIN='https://YOUR-SERVICE.asia-northeast1.run.app'
# Cloud SQL Auth Proxy または Cloud Shell 経由の接続例（DSN は環境に合わせる）
export KANBAN_IMPORT_DSN='scrum:YOUR_DB_PASSWORD@tcp(127.0.0.1:3306)/scrumboard?parseTime=true'
go run ./cmd/rewrite-origins --dry-run
go run ./cmd/rewrite-origins
```

`KANBAN_IMPORT_DSN` の代わりに `DB_USER` / `DB_PASSWORD` / `DB_NAME` と、Cloud SQL ユニックスソケットなら `DB_SOCKET=/cloudsql/PROJECT:REGION:INSTANCE` も使えます（API サーバーと同じ規則）。TLS 必須の外部 DB に `KANBAN_IMPORT_DSN` で接続するときは、DSN に `tls=true` を付けます（`DB_TLS` は DSN には効きません）。`DB_*` を使うなら `DB_ADDRESS` と `DB_TLS=true` を設定します。

置換は冪等です（同じ localhost パターンが無ければ更新 0 件で成功）。インポート直後に本番 URL が決まっていない場合は、Cloud Run を一度デプロイして `PUBLIC_ORIGIN` を確定してから CLI を走らせてください。

## 本番デプロイ（GCP: Cloud Run + Cloud SQL）

本番は `deploy/Dockerfile`（nginx + Go API）でアプリのログイン画面を直接配信します。移行前にアプリのアカウントでログインできることと、公開設定のチケット、添付、ロードマップの公開範囲を確認してください。公開設定でもチケット・添付・ロードマップにはログインが必要です。CLI はログインで取得した Cookie または API キー、MCP はアプリで発行したユーザー API キーを設定してから切り替えてください。従来の入口用パスワードをアプリに流用しないでください。既存の Secret Manager の旧シークレットは削除せず、ロールバックの必要がなくなってから整理してください。

### 前提

- [Google Cloud SDK（`gcloud`）](https://cloud.google.com/sdk/docs/install) が入り、`gcloud auth login` 済み
- 課金が有効な GCP プロジェクト（`GCP_PROJECT` に自分のプロジェクト ID を必ず指定。スクリプトに本番既定は無い）
- ローカルに Docker（イメージのビルド・push 用）

### 1. API の有効化

プロジェクトで次を有効にします（初回のみ数分かかることがあります）。

```sh
export GCP_PROJECT=YOUR_GCP_PROJECT_ID   # 必須。自分のプロジェクト ID に置き換える
gcloud services enable \
  run.googleapis.com \
  sqladmin.googleapis.com \
  artifactregistry.googleapis.com \
  servicenetworking.googleapis.com \
  cloudscheduler.googleapis.com \
  --project="$GCP_PROJECT"
```

**`max_allowed_packet`（動画・AIチャットの添付）:** AI チャットの添付は動画（1 本 25MiB まで）も DB に保存し、その INSERT は `max_allowed_packet` に依存します。ローカル Compose の `mysql:8.4` の既定（64MiB）で足ります。Cloud SQL では 32MiB 以上にしてください（例: `gcloud sql instances patch scrumboard-mysql --database-flags=max_allowed_packet=33554432 --project="$GCP_PROJECT"`。再起動を伴います）。

### 2. Cloud SQL（MySQL 8・最小構成）

小規模利用なら Enterprise エディションの `db-f1-micro` など最小ティアから始めます（新規プロジェクトでは `--edition=enterprise` が必要なことがあります）。**常時起動のためクレジットを継続消費**します。試験後はインスタンス停止または削除でコストを抑えてください（README 末尾「停止・削除」）。

例（パスワードは強いランダム値を自分で生成し、Git やチャットに載せない）:

```sh
export GCP_REGION=asia-northeast1
gcloud sql instances create scrumboard-mysql \
  --database-version=MYSQL_8_4 \
  --edition=enterprise \
  --tier=db-f1-micro \
  --region="$GCP_REGION" \
  --project="$GCP_PROJECT"
gcloud sql databases create scrumboard --instance=scrumboard-mysql --project="$GCP_PROJECT"
gcloud sql users create scrum \
  --instance=scrumboard-mysql \
  --password='STRONG_DB_PASSWORD' \
  --project="$GCP_PROJECT"
```

接続名は `PROJECT:REGION:scrumboard-mysql` 形式です（`gcloud sql instances describe scrumboard-mysql --format='value(connectionName)'`）。

ローカルデータがある場合は上記「本番へのデータ移行」の dump → インポート → `rewrite-origins` を行います。空の新規 DB なら、初回 API 起動時のマイグレーションと `database/init` 相当のスキーマをインポートするか、一度ローカルからダンプしたスキーマ＋サンプル無し SQL を流します。

### 3. Artifact Registry とイメージのビルド・デプロイ

リポジトリルートで `scripts/deploy-gcp.sh` を使います。必須環境変数（少なくとも `GCP_PROJECT`・DB の接続先（`CLOUDSQL_INSTANCE` か `DB_ADDRESS` のどちらか一方）・DB/AUTH/ADMIN/SCHEDULER 系）が欠けると **即終了** します。`.env.example` の GCP 行は例示のみで、スクリプトの本番既定ではありません。

**添付の上限とメモリ:** 添付は画像・PDF が 1 ファイル 5MiB、動画（MP4・WebM・MOV）が 25MiB までです。動画は縮小せずサーバーのメモリに読み込むため、Cloud Run のメモリは `deploy-gcp.sh` で 1Gi にしています（同時 4 枠 × 25MiB の約 3 倍に nginx の一時ファイルを含めた見積もり）。nginx がためる本文は、最大で約 376MiB（2MiB × 80 件 + 27MiB × 8 件）です。アップロードの本体上限は nginx `client_max_body_size` 27m、Cloud Run の 1 リクエスト上限 32MiB 以内です。27m で受けるのは、添付と「AIに聞く」の画像・動画のアップロードの 2 つの経路だけで、ほかは 2m です。nginx はログインの確認より前に本文をためるので、この 2 つの経路は同時に 1 つの IP から 4 件、サーバー 1 台で 8 件までにしています。超えると 503 を返します。

**秘密の正本は Secret Manager です。** `export` した `DB_PASSWORD` / `ADMIN_INITIAL_PASSWORD` / `SCHEDULER_JOB_TOKEN`（および任意の `ANTHROPIC_API_KEY`・`OPENAI_API_KEY`・`GITHUB_OAUTH_CLIENT_SECRET`・`APPLE_LOGIN_PRIVATE_KEY`・`X_LOGIN_CLIENT_SECRET`）はスクリプトが SM に載せる一時入力であり、Cloud Run の平文環境変数には残りません（`--set-secrets` + 平文の `--remove-env-vars`）。必須 3 秘密は **再デプロイでも毎回 require**（シード後もキーを残し、値はローテ可）。`ANTHROPIC_API_KEY` は **任意**: 非空なら SM（既定 `scrum-board-anthropic-api-key`）へ載せてマウントし、空なら `--set-secrets` から除外して既存マウントも外れます。画面管理の参照を設定した場合はそちらを使います。`OPENAI_API_KEY` も同じで、非空なら SM（既定 `scrum-board-openai-api-key`）へ載せてマウントし、空なら外れます。画面管理の参照は別途指定してください。`GITHUB_OAUTH_CLIENT_SECRET` も任意で、`GITHUB_OAUTH_CLIENT_ID` と両方あるときだけ SM（既定 `scrum-board-github-oauth-client-secret`）へ載せてマウントします。`APPLE_LOGIN_PRIVATE_KEY` も任意で、ほかの 3 つの `APPLE_LOGIN_*` とすべてあるときだけ SM（既定 `scrum-board-apple-login-private-key`）へ載せてマウントします。`X_LOGIN_CLIENT_SECRET` も任意で、`X_LOGIN_CLIENT_ID` と両方あるときだけ SM（既定 `scrum-board-x-login-client-secret`）へ載せてマウントします。

```sh
export GCP_PROJECT=YOUR_GCP_PROJECT_ID   # 必須。自分のプロジェクト ID に置き換える
export GCP_REGION=asia-northeast1
export CLOUDSQL_INSTANCE="${GCP_PROJECT}:${GCP_REGION}:scrumboard-mysql"
export DB_USER=scrum
export DB_PASSWORD='STRONG_DB_PASSWORD'   # → SM scrum-board-db-password
export DB_NAME=scrumboard
export AUTH_USER=kanban
export ADMIN_INITIAL_PASSWORD='STRONG_ADMIN_INITIAL_PASSWORD'  # 初期 admin。旧入口パスワードと別値 → SM scrum-board-admin-initial-password
# 任意: AI を有効にするときだけ。→ SM scrum-board-anthropic-api-key（平文 Cloud Run env には残さない）
# export ANTHROPIC_API_KEY='YOUR_ANTHROPIC_API_KEY'
# 任意: 「AIに聞く」で OpenAI も選べるようにするときだけ（先に「OpenAI を使う」の節を読む）。鍵は → SM scrum-board-openai-api-key。渡さずにデプロイすると外れる
# export OPENAI_API_KEY='YOUR_OPENAI_API_KEY'
# export OPENAI_MODEL=gpt-6-luna
# 任意: GitHub ログインを有効にするときだけ（2 つとも指定する）。secret は → SM scrum-board-github-oauth-client-secret
# export GITHUB_OAUTH_CLIENT_ID='YOUR_GITHUB_OAUTH_CLIENT_ID'
# export GITHUB_OAUTH_CLIENT_SECRET='YOUR_GITHUB_OAUTH_CLIENT_SECRET'
# 任意: Apple ログインを有効にするときだけ（4 つとも指定する）。鍵は → SM scrum-board-apple-login-private-key
# export APPLE_LOGIN_CLIENT_ID='YOUR_SERVICES_ID'
# export APPLE_LOGIN_TEAM_ID='YOUR_TEAM_ID'
# export APPLE_LOGIN_KEY_ID='YOUR_KEY_ID'
# export APPLE_LOGIN_PRIVATE_KEY="$(cat /リポジトリの外/AuthKey_YOUR_KEY_ID.p8)"
# 任意: X ログインを有効にするときだけ（2 つとも指定する。料金がかかるので、先に「X でログインする」の節を読む）。secret は → SM scrum-board-x-login-client-secret
# export X_LOGIN_CLIENT_ID='YOUR_X_CLIENT_ID'
# export X_LOGIN_CLIENT_SECRET='YOUR_X_CLIENT_SECRET'
# 任意: 会員登録を有効にするときだけ（先に「会員登録」の節を読む）。渡さずにデプロイすると無効に戻る
# export SIGNUP_ENABLED=true
# export SIGNUP_DAILY_LIMIT=100
# 任意: お試しを有効にするときだけ（先に「お試し」の節を読む）。渡さずにデプロイすると無効に戻り、使っている途中のお試しも止まる
# export TRIAL_ENABLED=true
# export TRIAL_DAILY_LIMIT=50
# 任意: 登録した人とお試しの人の、AI の合計の 1 日の件数を変えるときだけ。渡さずにデプロイすると 200 に戻る
# export AI_SELF_SIGNUP_DAILY_LIMIT=200
# 任意: SM リソース名の上書き
# export SECRET_ID_DB_PASSWORD=...
# export SECRET_ID_ADMIN_INITIAL_PASSWORD=...
# export SECRET_ID_ANTHROPIC_API_KEY=...
# export SECRET_ID_OPENAI_API_KEY=...
# export SECRET_ID_GITHUB_OAUTH_CLIENT_SECRET=...
# export SECRET_ID_APPLE_LOGIN_PRIVATE_KEY=...
# export SECRET_ID_X_LOGIN_CLIENT_SECRET=...
# 省略可: 未設定ならスクリプトが https://example.com で起動し、デプロイ後に実 URL へ自動更新する
# export PUBLIC_ORIGIN='https://scrum-board-xxxxx.asia-northeast1.run.app'

# 初回のみ（スクリプトも幂等に enable する）
gcloud services enable secretmanager.googleapis.com --project="$GCP_PROJECT"

./scripts/deploy-gcp.sh
```

スクリプトは `secretmanager.googleapis.com` を有効化し、必須 3 秘密（DB / AUTH / ADMIN / SCHEDULER。と非空なら Anthropic・OpenAI・GitHub OAuth・Apple の秘密鍵・X の Client Secret）を create / versions add します。

**ランタイム SA:** 既定 `${SERVICE_NAME}-runtime@${GCP_PROJECT}.iam.gserviceaccount.com`（account-id 全体は 6-30 文字のため、`SERVICE_NAME` は `-runtime` 分を含めこの上限に収まる長さにする。収まらない／既存 SA を使う場合は `RUNTIME_SERVICE_ACCOUNT`）。付与は `roles/cloudsql.client` と各シークレットの `roles/secretmanager.secretAccessor`。`gcloud run deploy --service-account=…` で載せ、プロジェクト既定の Compute SA は使いません。デプロイ実行者にはその SA への `roles/iam.serviceAccountUser`（actAs）が必要です（不足時は手動付与）。

Cloud SQL は **Unix ソケット** `DB_SOCKET=/cloudsql/INSTANCE_CONNECTION_NAME` で接続します。

**外部の MySQL 互換 DB（TiDB Cloud Starter など）を使う場合:** `CLOUDSQL_INSTANCE` を外し、`DB_ADDRESS=HOST:PORT` を設定してデプロイします（両方あるとスクリプトは止まります）。スクリプトは Cloud Run に `DB_ADDRESS` と `DB_TLS=true` を設定し、`--clear-cloudsql-instances` で Cloud SQL の接続を外し、ランタイム SA に `roles/cloudsql.client` を付けません（以前に付けた分は自動では外さないので、Cloud SQL を削除した後に手で外します）。TiDB Cloud Starter のユーザー名はクラスタごとの接頭辞付き（例: `xxxxxxxx.scrum`）です。Cloud SQL に戻すときは `DB_ADDRESS` を外して `CLOUDSQL_INSTANCE` を設定し、もう一度デプロイします。

```sh
unset CLOUDSQL_INSTANCE
export DB_ADDRESS='gateway01.ap-northeast-1.prod.aws.tidbcloud.com:4000'   # TiDB Cloud の接続画面の値
export DB_USER='xxxxxxxx.scrum'
export DB_PASSWORD='STRONG_DB_PASSWORD'   # → SM scrum-board-db-password（新しい版が追加される）
./scripts/deploy-gcp.sh
```

デプロイ後の確認例（値は出さない）。`RUNTIME_SA` は describe で得たメール、または `RUNTIME_SERVICE_ACCOUNT` / 既定 `${SERVICE_NAME}-runtime@${GCP_PROJECT}.iam.gserviceaccount.com`:

```bash
RUNTIME_SA="$(gcloud run services describe "$SERVICE_NAME" --region="$GCP_REGION" --project="$GCP_PROJECT" \
  --format='value(spec.template.spec.serviceAccountName)')"
echo "$RUNTIME_SA"   # 期待: 専用ランタイム SA（Compute 既定 …-compute@… ではない）
gcloud projects get-iam-policy "$GCP_PROJECT" \
  --flatten='bindings[].members' \
  --filter="bindings.role:roles/cloudsql.client AND bindings.members:serviceAccount:${RUNTIME_SA}" \
  --format='table(bindings.role, bindings.members)'
# 各マウント秘密（例: scrum-board-db-password）についても:
# gcloud secrets get-iam-policy SECRET_ID --project="$GCP_PROJECT" \
#   --flatten='bindings[].members' \
#   --filter="bindings.role:roles/secretmanager.secretAccessor AND bindings.members:serviceAccount:${RUNTIME_SA}"
```

アーカイブ・ゴミ箱 purge・セッション purge・recurring run の Cloud Scheduler ジョブは、デプロイ時には作成・実行されません。ゴミ箱 purge のジョブは、ゴミ箱の一覧が削除をしないため、実質必須です（#130）。セッション purge（`POST /api/sessions/purge`、ensure-sessions-purge-scheduler.sh、既定 03:20 Asia/Tokyo）はログイン時の機会削除もあるため必須ではありませんが、ログインが稀な環境では推奨です。 AIチャット未リンク画像 purge（`POST /api/ai-chat-images/purge`、ensure-ai-chat-images-purge-scheduler.sh、既定 03:40 Asia/Tokyo、TTL 24h）はログイン時掃除が無いため推奨です。お試しの purge（`POST /api/trials/purge`、ensure-trials-purge-scheduler.sh、既定 毎時 10 分）は、`TRIAL_ENABLED=true` にするなら必須です（[お試し](#お試し)）。ほかのジョブは必要なものだけ、デプロイ後に同じ `GCP_PROJECT` / `GCP_REGION` と Cloud Run の `SCHEDULER_JOB_TOKEN`、`PUBLIC_ORIGIN` を設定して個別スクリプトを実行してください（各 ensure スクリプト先頭でも `cloudscheduler.googleapis.com` を enable します。§1 の一覧は初回セットアップ用）。アーカイブは毎日 03:30（Asia/Tokyo）です。ゴミ箱 purge のジョブが無い環境では、保持期間（30 日）を過ぎた行は一覧に出なくなりますが、DB と添付の実体には残ります（ゴミ箱の一覧は読み取りだけで、削除しません）。

`SCHEDULER_JOB_TOKEN` は **32 バイト以上**（空白なし）が必須です。`openssl rand -hex 32` で作れます。短い値だとサーバーが起動に失敗し、`deploy-gcp.sh` と ensure スクリプトは gcloud を呼ぶ前に止まります（#337）。既存の Secret Manager の値が短くないかは、値を表示せずに長さだけで確かめます（32 より小さければ新しい版を作ってから再デプロイ）。

```sh
gcloud secrets versions access latest --secret="${SECRET_ID_SCHEDULER_JOB_TOKEN:-scrum-board-scheduler-job-token}" --project="$GCP_PROJECT" | tr -d '\n' | wc -c
```

```sh
# トークンはコマンド行に直書きしない
export GCP_PROJECT=...
export SCHEDULER_JOB_TOKEN="$(gcloud secrets versions access latest --secret=scrum-board-scheduler-job-token --project="$GCP_PROJECT")"
export PUBLIC_ORIGIN="$SERVICE_URL"
./scripts/ensure-trash-purge-scheduler.sh
./scripts/ensure-archive-scheduler.sh
./scripts/ensure-recurring-run-scheduler.sh
```

**イメージタグとハードニング:** `deploy/Dockerfile` のベースイメージは digest 固定、API プロセスはコンテナ内の非 root ユーザーで起動します。`deploy-gcp.sh` は **クリーンな git 作業ツリー** 上で `git rev-parse HEAD` を Artifact Registry のタグにし、Cloud Run デプロイもその **SHA タグ** を参照します（`:latest` は併記 push のみ）。デプロイ／nginx／ルート `.dockerignore`／Actions ピン／stylesheet onload／GCP_PROJECT フォールバック／任意の AI の鍵の SM／添付バケットを直す前後で `./scripts/deploy-guards.sh`（`scripts/check-*.sh` の全部と、その `--selftest`。`envsubst` が必要）を実行してください。1 つだけなら、そのスクリプトを直接実行します。ロールバックは過去のコミット SHA タグを `--image` に指定して再デプロイします。

**`PUBLIC_ORIGIN`:** entrypoint は `http://` / `https://` 必須（`placeholder.invalid` は拒否）。未指定時は一時値 `https://example.com` で起動し、`deploy-gcp.sh` がデプロイ後にサービス URL へ自動更新します。リンクコピーと `rewrite-origins` の置換先はこの値と一致させます。

`.env` に本番秘密を書かないでください。移行後は DB / 初期 admin の値をローテすることを推奨します（DB ユーザー変更は Cloud SQL 側とセット）。不要な旧リビジョンは削除すると、過去メタデータに残った平文 env の露出面を減らせます。

検証（最新リビジョンに平文が無いこと）:

```sh
gcloud run services describe scrum-board \
  --region="$GCP_REGION" --project="$GCP_PROJECT" \
  --format='yaml(spec.template.spec.containers[0].env)'
# DB_PASSWORD / ADMIN_INITIAL_PASSWORD に value: 平文が無く、secret 参照であること
# ANTHROPIC_API_KEY・OPENAI_API_KEY を渡してデプロイした場合も value: 平文が無く、secret 参照であること（空ならキー自体が無い）
```

### 4. 動作確認

```sh
# HTML はログイン画面のために配信され、ボード API は認証が必要
curl -sS -o /dev/null -w '%{http_code}\n' "$SERVICE_URL/"   # 200（HTML）
curl -sS -o /dev/null -w '%{http_code}\n' "$SERVICE_URL/api/board"  # 401（アプリ JSON）

# アプリログイン Cookie（初期シード時は ADMIN_INITIAL_PASSWORD。変更後は admin の現在のパスワード）
# パスワードは argv に出さず stdin で渡す。
curl -sS -c /tmp/sb.ck -b /tmp/sb.ck \
  -H 'Content-Type: application/json' \
  --data-binary @- "$SERVICE_URL/api/auth/login" <<EOF
{"loginName":"$AUTH_USER","password":"$ADMIN_INITIAL_PASSWORD"}
EOF
curl -sS -b /tmp/sb.ck "$SERVICE_URL/api/board" | head

# ヘルスチェックは認証なしで 200（nginx の /health。Cloud Run は /healthz を予約するため使わない）
curl -sS -o /dev/null -w '%{http_code}\n' "$SERVICE_URL/health"
```

`ADMIN_INITIAL_PASSWORD` は users が空の初回シードに使われます。`deploy-gcp.sh` は再デプロイでも同変数を require するため、キーは残し値をローテし、Secret Manager / IAM で閲覧を制限してください（アプリ側でパスワード変更後はシード値と一致しなくてよい）。

ブラウザでサービス URL を開き、アプリのログイン画面からボードに進めること、ユーザー画面でログアウトして再訪問するとログイン画面に戻ることを確認します。

### 5. 停止・削除（コスト管理）

試験終了後:

```sh
gcloud run services delete scrum-board --region=asia-northeast1 --project="$GCP_PROJECT" --quiet
gcloud sql instances patch scrumboard-mysql --activation-policy=NEVER --project="$GCP_PROJECT"
# 完全に不要なら:
# gcloud sql instances delete scrumboard-mysql --project="$GCP_PROJECT"
```

Artifact Registry の古いイメージも容量に応じて削除できます。

### デプロイ試行の記録

実環境での試行結果は `docs/production-deploy-status.md` を参照してください（成功 URL またはブロック理由）。

### 本番イメージのビルドキャッシュ

`./scripts/deploy-gcp.sh` は Docker BuildKit と buildx（Docker Desktop標準）を使い、`linux/amd64` のイメージをローカルへロードしてからpushします。Node/Goのビルド段はホストCPUで動き、GoはターゲットCPUへクロスコンパイルします。

同じbuilderではnpmダウンロード、Goモジュール、Goコンパイルのキャッシュを再利用します。ソースだけの変更では依存取得レイヤーを再利用し、Goの変更したパッケージとリンクだけを再実行します。キャッシュの削除・GC・builder変更後は依存を再取得します。`.dockerignore` はローカルの依存・ビルド成果物・秘密ファイルを本番ビルドコンテキストから除外します。

### web-devの再起動

`web-dev` は `node scripts/start-docker.mjs` で起動します。依存のmanifest/lock、Node/npmのバージョンとCPU、インストール済みlockが前回成功時と一致し、`npm ls --all` が成功すると `npm ci` を省略します。空ボリュームや不一致・依存欠落時は再インストールし、失敗した場合は画面サーバーを起動しません。

成功記録は依存用ボリューム内の `node_modules/.web-dev-install.json` に保存します。依存ファイル自体の破損などで再インストールしたい場合は、web-devを停止してからこの記録を削除して再起動してください。同じボリュームを複数のweb-devで同時に更新しないでください。変更検知は1000ms間隔でポーリングします（CPU負荷は環境によって変わります）。起動処理のテストは `cd frontend && npm run test:docker-start` です。

### APIキーの対象プロジェクト

設定の「API キー」で全プロジェクトか特定のプロジェクトを選んで発行します。外部ツールが1プロジェクトだけを使う場合は限定キーを選んでください。対象の指定を省略しても、そのプロジェクトに限定されます。[対応する操作と発行API](docs/api.md#api-キーの発行と対象範囲)を参照してください。

更新時は先にAPIサーバーを更新し、起動時に追加される user_api_keys.project_id を保持してください。既存キーは全プロジェクト用です。旧版に戻すと限定キーは照合に失敗し、専用発行経路も使えません。旧版への切り戻し時もこの列は削除しないでください。

### Google でログインする

既存ユーザーが従来の方法でログインし、設定画面で自分の Google アカウントを選択して連携します。次回からログイン画面の Google ボタンを使えます。連携先は1人1アカウントで、登録後の変更・解除は画面からはできません。メールアドレスの一致による登録や既存の Firebase UID の変更は行いません。

1. [Google Identity Services の設定手順](https://developers.google.com/identity/gsi/web/guides/get-google-api-clientid)に沿って、ウェブアプリケーション用 OAuth クライアントを作成します。承認済みの JavaScript 生成元にアプリの正確なオリジンを登録します。ローカル開発ではポート番号も合わせてください。
2. Compose の環境変数または Cloud Run のデプロイ時に `GOOGLE_CLIENT_ID` を設定します。クライアントシークレットは不要です。未設定ならボタンは表示されず、通常ログインと既存の Firebase 設定は変わりません。
3. 設定画面で連携後、ログアウトして Google ログインを確認します。未連携の別アカウントでログインできないことも確認してください。

### GitHub でログインする

既存ユーザーが従来の方法でログインし、設定画面の「GitHub と連携」で自分の GitHub アカウントを連携します。次回からログイン画面の「GitHub でログイン」を使えます。連携先は1人1アカウントで、登録後の変更・解除は画面からはできません。ユーザーの自動作成とメールアドレスの一致による登録は行いません。

1. GitHub の Settings → Developer settings → OAuth Apps で OAuth App を作成します。Authorization callback URL は `<PUBLIC_ORIGIN>/api/auth/github/callback` です（ローカル開発ではブラウザで開くオリジンをポート番号まで合わせます。Docker Compose ではそのオリジンを `COMPOSE_PUBLIC_ORIGIN` に指定します）。
2. サーバーに `GITHUB_OAUTH_CLIENT_ID`・`GITHUB_OAUTH_CLIENT_SECRET`・`PUBLIC_ORIGIN` を設定します。3 つがそろわない間は無効です。`scripts/deploy-gcp.sh` で配備する場合は前の 2 つを環境変数で渡すと、client secret は Secret Manager に登録してマウントされます。渡さずに配備すると無効に戻ります。
3. 設定画面で連携後、ログアウトして GitHub ログインを確認します。未連携の別アカウントでログインできないことも確認してください。

アクセストークンは利用者の確認にだけ使い、保存しません。scope は要求しません。PR タイトル取得に使う `GITHUB_TOKEN` とは別の設定です。

### Apple でログインする

GitHub と同じく、既存ユーザーが設定画面の「Apple と連携」で自分の Apple Account を連携すると、次回からログイン画面の「Appleでサインイン」を使えます。連携先は 1 人 1 アカウントで、登録後の変更・解除は画面からはできません。ユーザーの自動作成は行わず、名前とメールアドレスは受け取りません。

**本物の Apple での動作はまだ確かめていません。** テストは偽の Apple で行いました。有効にしたら、下の 5 を必ず行ってください。

1. [Apple の手順](https://developer.apple.com/help/account/capabilities/configure-sign-in-with-apple-for-the-web/)に沿って、Apple Developer で次を用意します。
   - Sign in with Apple を有効にした App ID
   - その App ID に関連付けた Services ID。ドメインに `PUBLIC_ORIGIN` のホスト、戻り先に `<PUBLIC_ORIGIN>/api/auth/apple/callback` を登録します。`scripts/deploy-gcp.sh` で配備する場合は、配備の後に表示される `PUBLIC_ORIGIN` を登録し、その URL で開きます。
   - Sign in with Apple 用の秘密鍵（`.p8`）。リポジトリの外に置きます。
2. ログイン画面のボタンを、[Apple のデザインの決まり](https://developer.apple.com/design/human-interface-guidelines/sign-in-with-apple)に合わせます。今のボタンには Apple のロゴが無く、決まりを満たさない可能性が高いです。日本語の文言も確かめてください。
3. サーバーに `APPLE_LOGIN_CLIENT_ID`（Services ID）・`APPLE_LOGIN_TEAM_ID`・`APPLE_LOGIN_KEY_ID`・`APPLE_LOGIN_PRIVATE_KEY`（`.p8` の中身）を設定します。鍵は、改行を `\n` と書いた 1 行でも渡せます。その場合も引用符で囲みます。`scripts/deploy-gcp.sh` で配備する場合は、配備のたびに 4 つとも環境変数で渡します（鍵は Secret Manager に登録してマウントします）。1 つでも渡さないと無効に戻ります。
4. 有効になるのは、4 つと `PUBLIC_ORIGIN` がそろったときだけです。`PUBLIC_ORIGIN` は https のドメイン名に限ります（Apple が localhost と IP アドレスを受け付けないため、ローカルでは使えません）。Docker Compose では、代わりに `COMPOSE_PUBLIC_ORIGIN` に書きます。一部だけのときや鍵を読めないときは、起動のログに理由が出ます。
5. 設定画面で連携し、ログアウトして Apple でログインします。未連携の別アカウントでログインできないことと、Apple の画面でやめるとログイン画面に戻ることも確かめます。失敗するときはログの `apple oauth failed` を見ます。`invalid_client` は Services ID・チーム ID・鍵の ID・鍵の誤り、`wrong nonce` は Apple の応答がこの実装の想定と違うことを表します。何も出ていないときは、`PUBLIC_ORIGIN` と同じ URL で開いているかを確かめます。

間違えて連携したときや、チームの変更で連携が効かなくなったときは、バックアップを取ってから、利用者のログイン名を指定して連携を消します。本人が設定画面で連携し直せます。

```sql
DELETE a FROM user_oauth_accounts a JOIN users u ON u.id = a.user_id
WHERE a.provider = 'apple' AND u.login_name = '<ログイン名>';
```

### X でログインする

GitHub と同じく、既存ユーザーが設定画面の「X と連携」で自分の X アカウントを連携すると、次回からログイン画面の「X でログイン」を使えます。連携先は 1 人 1 アカウントで、登録後の変更・解除は画面からはできません。ユーザーの自動作成は行いません。X の画面ではポストを見る権限も求められますが（利用者の確認に X が必要としています）、読み取るのは利用者の ID だけです。

**本物の X での動作はまだ確かめていません。** テストは偽の X で行いました。有効にしたら、下の 5 を必ず行ってください。

**X の料金がかかります。** ログインか連携のたびに、利用者の情報を 1 回読み取ります（2026 年 12 月の時点で 1 回 0.010 ドル。最新の額は X の料金の説明で確かめてください）。アプリの回数制限は失敗だけを数えるので、全体の額は抑えられません。[会員登録](#会員登録)を有効にしていると、外部の人も連携を繰り返して読み取りを起こせます。支出の上限に達すると、全員が X でログインできなくなります。

1. X の Developer Console で、残高を用意し、**支出の上限を先に設定します。**
2. アプリを作り、OAuth 2.0 を有効にします。種類は「Web App」（Client Secret を使うもの）、戻り先（Callback URI）は `<PUBLIC_ORIGIN>/api/auth/x/callback` です。戻り先は 1 文字でも違うと断られます。`scripts/deploy-gcp.sh` で配備する場合は、配備の後に表示される `PUBLIC_ORIGIN` を登録し、その URL で開きます。
3. サーバーに `X_LOGIN_CLIENT_ID` と `X_LOGIN_CLIENT_SECRET`（OAuth 2.0 の Client ID と Client Secret。API Key とは別）を設定します。`PUBLIC_ORIGIN` とそろったときだけ有効です。Docker Compose では、代わりに `COMPOSE_PUBLIC_ORIGIN` に書きます。`scripts/deploy-gcp.sh` で配備する場合は、配備のたびに 2 つとも環境変数で渡します（Client Secret は Secret Manager に登録してマウントします）。渡さないと無効に戻ります。
4. 手元で試すときは、`localhost` ではなく `127.0.0.1` を使います（X の指定）。`COMPOSE_PUBLIC_ORIGIN`、X に登録する戻り先、ブラウザーで開く URL の 3 つを、ポート番号まで同じにします。`COMPOSE_PUBLIC_ORIGIN` はほかのログインにも効くので、変えた後に `localhost` で開くとパスワードのログインも断られます。GitHub に `localhost` で登録した戻り先なども `127.0.0.1` に変えてください。
5. 設定画面で連携し、ログアウトして X でログインします。未連携の別アカウントでログインできないことと、X の画面でやめるとログイン画面に戻ることも確かめます。X の画面にエラーが出て戻らないときは、Client ID と戻り先（手順 2）を確かめます。戻ってから失敗するときは、ログの `x oauth failed` を見ます。`x user lookup: status …` は、Developer Console の残高と支出の上限を先に確かめます。`x token exchange: status …` は、Client ID・Client Secret・戻り先の誤りを疑います。これが無く、監査ログの `auth.login`（`auth_method=x`）に `failure` があれば、連携していないアカウント、無効にした利用者、X の画面でやめた場合のどれかです。`locked` は失敗の回数の上限です。`x login` か `x link` のエラーは、データベースなどサーバー側の失敗です。どれも無いときは、`PUBLIC_ORIGIN` と同じ URL で開いているかを確かめます。

間違えて連携したときは、バックアップを取ってから、利用者のログイン名を指定して連携を消します。本人が設定画面で連携し直せます。

```sql
DELETE a FROM user_oauth_accounts a JOIN users u ON u.id = a.user_id
WHERE a.provider = 'x' AND u.login_name = '<ログイン名>';
```

### OpenAI を使う

「AIに聞く」で、Claude のほかに OpenAI のモデルを選べるようにできます。鍵はサーバーに 1 つだけ設定し、人ごとには持ちません。OpenAI の鍵がなければ OpenAI の候補は出ず、OpenAI へは何も送りません。

設定画面の「『AIに聞く』に表示するモデル」で、自分のアカウントに表示する候補を選べます。別の端末でも同じ設定を使い、他の利用者には影響しません。初期状態は全件表示です。1件以上を選び「表示モデルを保存」を押すと、次にチャットを開いたときに反映されます。古い画面から非表示のモデルへ送信すると再選択が必要です。再表示するには同じ画面でチェックを戻します。鍵を一時的に読めなくても非表示の設定は残ります。新しく追加したモデルは表示されます。

「AIモデル」には、各社の既定モデルと、`ANTHROPIC_CHAT_MODELS`・`OPENAI_CHAT_MODELS` にカンマ区切りで指定したチャット専用の追加モデルが並びます。画像、ツール、推論設定が利用できる契約済みのモデル名だけを指定してください。空欄・重複は除きます。1件だけならその名前を表示します。選択は利用者ごとにこのブラウザーに記録され、送信待ちの質問は送信ボタンを押した時点のモデルを使います。

候補はサーバー設定で決まり、API キーの利用権限や残高は照会しません。モデルごとの利用権限と料金を確認してください。ボードの AI クレジットはトークン上限で、API 事業者のクレジット残高とは異なります。[ChatGPT の対象プランの API クレジット](https://help.openai.com/en/articles/20001626-api-credits-benefit-for-eligible-chatgpt-subscriptions)を使う場合は、特典を有効化して連携した組織のキーを登録します。[Claude の API 料金](https://support.claude.com/en/articles/9876003-why-is-claude-api-usage-billed-separately-from-my-paid-claude-plan)も別途確認してください。GPT-5.2 Pro、5.4 Pro、5.5 Pro は推論強度を medium にし、5.5 Pro は回答全体を受け取ってから表示します。

**設定する前に決めること**

- **送るもの:** OpenAI を選んだ質問では、質問、その会話のやりとり、添付した画像、答えるために読んだアイテムの内容が OpenAI へ送られます。「Todoアイテムの作成」で OpenAI を選ぶと、校正する下書きが OpenAI へ送られます。画面にもその案内が出ます。`store: false` を付けて送りますが、不正利用の監視のための記録は、OpenAI に最大 30 日残ります。
- **選べる人:** ログインした全員です（会員登録した人と、お試しの人を含みます）。1 日の件数（1 人 20 件。会員登録した人とお試しの人は、合計でも 200 件。どちらも既定）と利用上限は、Claude と共通です。
- **費用:** アプリは件数とトークンを数えますが、料金は数えません。先に OpenAI の管理画面で費用の上限を決めてください（[docs/ai-ops-limits.md](docs/ai-ops-limits.md)）。

**手順**

**設定画面から Claude・OpenAI の鍵を保存する場合**

管理者が「設定」で提供元ごとに共有キーを管理できます。通常のチャット、項目のチャット、校正、AI 起票が同じ Claude キーを使います。

1. Google Cloud Secret Manager にこの用途だけの空のシークレットを作ります。実行サービスアカウントには、そのシークレットに限って Secret Manager Secret Accessor と Secret Manager Secret Version Adder を付与します。アプリは実行環境の認証情報を使います。
2. Claude は `ANTHROPIC_CHAT_SECRET=projects/PROJECT_ID/secrets/SECRET_ID`、OpenAI は `OPENAI_CHAT_SECRET` に同形式の参照を指定します。両方を使う場合は同じプロジェクト表記で別々のシークレットを指定します。該当する `ANTHROPIC_API_KEY`、`OPENAI_API_KEY` のマウントを外してデプロイします。バージョン番号や鍵の値は保存先に含めません。再デプロイのたびに保存先・既定モデル・追加モデルの設定を渡してください。
3. 管理者として「設定」の提供元別の欄で、未登録またはキー自体の失効・期限切れなどが確認された場合だけ「キーを保存」を押せます。公式のモデル一覧取得で現キーと新キーの認証を調べ、新キーが認証された場合だけバージョンを追加します。推論は行わず、モデル個別の利用可否や契約は判定しません。鍵の値は再表示しません。「AIに聞く」を開き直すと新しい候補を確認できます。読み取り失敗時に環境変数の鍵へは切り替えません。
4. 有効なキーは上書きできません。状態が不明な場合（権限不足、利用制限、反映待ちなど）も保存できません。「状態を再確認」で読み直してください。停止時はキーを失効させ、保存先と環境変数の鍵の両方を外します。

**環境変数で鍵を渡す場合**

1. OpenAI の管理画面で、このアプリ専用のプロジェクトと API キーを作ります。
2. ローカルでは `.env` の `OPENAI_API_KEY` に書き、`docker compose up -d` で反映します。本番では `scripts/deploy-gcp.sh` を動かすときの環境変数で渡し、最後に出る `OpenAI:` の行で、有効かどうかを確かめます。どちらも、別の用途でシェルに `export` した `OPENAI_API_KEY` があるとそれを使います。使いたくないときは、先に `unset OPENAI_API_KEY` してください。
3. モデルを変えるときだけ `OPENAI_MODEL` を渡します。画像の入力、ツール、`low` の推論に対応したモデルが必要です。
4. 起動したら、「AIに聞く」で確かめます。候補が複数あれば「AIモデル」で OpenAI のモデルを選び、送り先の案内を確認します。普通の質問、アイテムを探す質問、画像を付けた質問に答えが返ることと、Claude の鍵もあるときは、途中で Claude から切り替えた会話でも返ることを確かめます。**このアプリは、偽の OpenAI を相手にしたテストだけで作ってあり、本物とはまだ通信していません。**

**差し替えと取り消し**

- 本番では、デプロイのたびに `OPENAI_API_KEY` と `OPENAI_MODEL` を渡します。渡さないと外れ、OpenAI は選べなくなります。
- 差し替えるときは、新しい鍵を渡してデプロイし、答えが返ることを確かめてから、古い鍵を OpenAI の管理画面で消します。
- やめるときは、渡さずにデプロイします。鍵が漏れたおそれがあるときは、先に OpenAI の管理画面で鍵を消してください（その間、OpenAI を選んだ質問は失敗し、Claude は使えます）。
- `ANTHROPIC_API_KEY` が無く OpenAI の鍵だけのときも「AIに聞く」は使えます。「Todoアイテムの作成」の校正は OpenAI のモデルで行えますが、AI での起票・アイテム単位のチャットは使えません。

### 会員登録

`SIGNUP_ENABLED=true` にすると、ログイン画面に「アカウントを作る」が出て、誰でもログイン名とパスワードでアカウントを作れます。既定は無効です。`true` 以外の値と、Firebase のログインを設定した環境では無効のままです。`scripts/deploy-gcp.sh` はデプロイのたびに環境変数を置き換えるので、有効にしておく間は毎回渡してください。

登録した人は一般の利用者（`member`）で、自分で作った、または追加されたプロジェクトだけを使えます。登録できるのは、24 時間で、同じ接続元から 5 人、全体で 100 人（`SIGNUP_DAILY_LIMIT`、1〜10000）までです。

次の制限は、会員登録が無効でも適用します。管理者の操作と、管理者が作ったプロジェクトには、件数と容量の上限はありません。

- 管理者以外が作れるプロジェクトは 3 件まで。
- 管理者以外が作ったプロジェクトに入れられるのは、アイテムが 2,000 件（アーカイブとゴミ箱を含む）、繰り返しルールが 20 件（止めているルールを含む）まで。
- 管理者以外が持てる API キーは、失効したものを除いて 1 人 20 本まで。失効したキーの行は、1 人につき新しい 20 行ほどだけを残し、次に発行するときに古い行を消す（管理者の分も消す）。
- 1 人が保存できる添付は、管理者以外が作ったプロジェクトの分を合わせて 100 MiB まで（アーカイブとゴミ箱のアイテムの分と、「AIに聞く」の画像と動画を含む）。送っていない画像と動画は、1 日たつと消します（次に画像を送るときか、容量が足りないとき）。
- 非公開リポジトリの PR のタイトルは表示しない。
- AI の全体の使用量と上限は、管理者だけが見られる。ほかの人には、自分の今日の残りと、使えないときの理由だけを見せる。
- 共通のコマンドのテンプレートは、管理者と、管理者が作ったプロジェクトの参加者だけが見て選べる（作成者の記録が無い古いプロジェクトは、管理者が作ったものとして扱う）。
- リンクの題名と PR のタイトルを外部へ取りに行くのは、1 人につき 1 時間に各 60 回まで。PR のタイトルは、管理者以外の全員の合計でも 1 時間に 1,000 回まで。管理者には、この上限が無い。取ってから 10 分以内の題名を使う分は数えない。

**公開する前に決めること。** 次の点は、知らない人が使うと困ることがあります。

- AI の費用: 登録した人とお試しの人が 1 日に使える件数は、合わせて 200 件（`AI_SELF_SIGNUP_DAILY_LIMIT`）までです。早い者勝ちなので、1 つの接続元から作った 5 アカウントで使い切れます。使い切っても、管理者と、管理者が追加した人の AI は止まりません。ただし、累計のトークンの上限は全員に共通で、使い切ると管理者を含む全員の AI が止まります。
- 上限に近づいたときの通知: 件数は設定画面で見られますが、通知は届きません。通知が要るなら、[ログから作ります](docs/ai-ops-limits.md#上限に近づいたことに気づく)。
- 招待: 知らない人からも招待が届き、プロジェクトの名前と表示名が見えます。相手は断れます。管理者が招待した人を無効にすると、その人の招待は止まります。
- 容量: 件数と添付の上限は上のとおりです。コメント、ロードマップの項目、スプリント、カバレッジなどの記録の数には、上限がありません。
- ゴミ箱の掃除: ゴミ箱のアイテムは 30 日で画面から消えますが、掃除のジョブ（`POST /api/trash/purge`）が動くまで、件数と添付の上限に数えます。公開するときは、このジョブを必ず作ってください。
- 上限に達したとき: 参加者 1 人が、プロジェクトのアイテムとルールの枠を使い切れます。見える人を絞ったアイテムは、プロジェクトの作成者にも見えず消せないので、管理者が消します。繰り返しルールは、画面に知らせずに止まります（ログに `recurring run skipped: item limit` が出ます）。
- 題名の取得が上限に達したとき: 画面には知らせません。取ってある題名は 1 時間まで表示し、無ければ PR は `owner/repo#番号`、リンクはホスト名で表示します。PR が 11 件以上あるアイテムを開いたままにすると、10 分ごとの取り直しで 60 回に達します。ログには、1 人の上限は `title fetches: person limit reached`（`kind` が `pr` か `link`、`user_id` が利用者の ID）、全員の合計は `title fetches: shared limit reached` が、1 時間に 1 回まで出ます。回数はサーバーのインスタンスごとに数えるので、2 台で動いている間は最大で 2 倍になります。直近の 1 時間にどちらのログも無いのに番号のままの PR は、非公開か削除済みか、GitHub から取れていないと考えられます（お試しの利用者と、アイテムの 51 件目以降の PR は、いつも番号です）。
- コマンドのテンプレート: 管理者のプロジェクトに招待した人には、会員登録した人でも見えます。登録した人を管理者にすると、その人のプロジェクトの参加者にも見えます。管理者を一般の利用者に戻すと、その人のプロジェクトだけに参加している人には見えなくなります。

登録した人の一覧:

```sql
SELECT u.id, u.login_name, u.display_name, u.disabled, s.created_at
FROM user_signups s JOIN users u ON u.id = s.user_id ORDER BY s.created_at;
```

止めるときは、`SIGNUP_ENABLED` を外してデプロイします。登録済みの人はそのまま使えます。個別に止めるには、ユーザー画面で無効にします。無効にした人のプロジェクトの繰り返しルールは動き続けるので、要らなければ管理者がそのプロジェクトで止めてください。

この機能より前の版へ戻すときは、次の順に行います。前の版には、プロジェクトの数、アイテムとルールの件数、1 人あたりの添付の容量、題名を取りに行く回数の上限と、非公開リポジトリのタイトルの対策がありません。さらに前の版は、全員に全部のプロジェクトを見せます。

1. `SIGNUP_ENABLED` を外してデプロイし、登録を止める。
2. 登録した人を無効にする: `UPDATE users SET disabled = 1 WHERE id IN (SELECT user_id FROM user_signups);`
3. 前の版へ戻す。

### お試し

`TRIAL_ENABLED=true` にすると、ログイン画面に「登録せずに試す」が出て、誰でもアカウント無しで試せます。押すたびに、その人専用の一時的な利用者と見本のプロジェクトを作り、24 時間で消します。既定は無効です。会員登録やほかのログインの設定とは関係なく使えます。

有効にする手順:

1. `TRIAL_ENABLED=true` を渡して `scripts/deploy-gcp.sh` を実行する。環境変数はデプロイのたびに置き換わるので、有効にしておく間は毎回渡す。
2. 掃除のジョブを作る。画面で「24時間で消えます」と案内するので、**必ず**作る。ほかの定期ジョブと同じ `SCHEDULER_JOB_TOKEN` が Cloud Run に設定されていることを確かめ、同じ値を `export` してから実行する（取り出し方は、上の Cloud Scheduler の説明にある）。

   ```sh
   GCP_PROJECT=... PUBLIC_ORIGIN="$SERVICE_URL" ./scripts/ensure-trials-purge-scheduler.sh
   ```

始められるのは、24 時間で、同じ接続元から 5 回、全体で 50 回（`TRIAL_DAILY_LIMIT`、1〜1000）までです。1 つのお試しで、変更は 500 回、AI は合わせて 3 回までです。

お試しでは、添付と画像の追加、参加者の追加と招待、API キー、外部アカウントの連携、パスワードの変更、リンクと PR のタイトルの取得、共通のコマンドのテンプレート、AI の全体の使用量は使えません。繰り返しルールと毎週のスプリントは設定できますが、実行はしません。お試しの利用者とそのプロジェクトは、管理者の一覧や検索には出ません。

**公開する前に決めること。**

- AI の費用: AI への依頼は、最大で 1 日に 150 件（50 × 3）増えます。会員登録した人の分と合わせて、1 日 200 件（`AI_SELF_SIGNUP_DAILY_LIMIT`）を超えません。累計のトークンの上限はほかの利用者と共通で、使い切ると管理者を含む全員の AI が止まります。上限に近づいたときの通知は、[会員登録](#会員登録)と同じです。
- 接続元の数え方: 学校や会社などの 1 つの回線からは、24 時間で 6 人目から始められません。

調べるとき（順に、始めた日ごとの数、期限を 2 時間以上過ぎて残っている数、AI を使った回数）:

```sql
SELECT DATE(created_at) AS day_utc, COUNT(*) FROM trial_users GROUP BY day_utc ORDER BY day_utc;
SELECT COUNT(*) FROM trial_users WHERE expires_at < UTC_TIMESTAMP() - INTERVAL 2 HOUR;
SELECT COALESCE(SUM(used), 0) FROM user_ai_daily_usage WHERE kind = 'trial';
```

消したお試しは数に入りません。2 つ目が 0 でなければ、掃除のジョブが動いているかを確かめてください。

止めるときは、`TRIAL_ENABLED` を外してデプロイします。使っている途中のお試しもすぐに止まり、次の掃除で、期限を待たずにすべて消えます。

この機能より前の版へ戻すときは、次の順に行います。前の版には、お試しの期限と制限が無く、お試しのプロジェクトが管理者の一覧に出ます。

1. `TRIAL_ENABLED` を外してデプロイする。
2. `POST /api/trials/purge` を呼び（掃除のジョブを手動で実行する）、`SELECT COUNT(*) FROM trial_users;` が 0 になったことを確かめる。
3. 掃除のジョブ（`scrum-board-trials-purge`）を止める。前の版には、この経路が無い。
4. 前の版へ戻す。
