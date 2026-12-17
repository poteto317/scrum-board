# scrum-board-mcp

既存スクラムかんばん HTTP API の薄いラッパとして動く、stdio MCP サーバーです。Claude Code / Codex などからボード操作できます。

## 必要条件

- **Node.js 24+**（`package.json` の `engines.node` に合わせる）
- 動いているボード（既定: `http://127.0.0.1:4200`）

## セットアップ

```bash
cd mcp
npm install
npm run build
```

ビルド成果物は `dist/index.js` です。

## 環境変数

| 変数 | 必須 | 説明 |
|------|------|------|
| `SCRUM_BOARD_BASE_URL` | 任意 | ボード API のベース URL。未設定時は `http://127.0.0.1:4200`。末尾スラッシュは除去される |
| `SCRUM_BOARD_API_KEY` | 任意（本番は推奨） | ユーザーの API キー。設定すると全リクエストに `X-Api-Key` を付け、**Basic は送らない**（`SCRUM_BOARD_AUTH_*` が揃っていても無視する）。空・空白だけなら未設定。表示できる ASCII（空白なし）以外は起動時に `invalid_api_key`。詳細は下の節 |
| `SCRUM_BOARD_AUTH_USER` | 任意 | Basic Auth ユーザー。`SCRUM_BOARD_AUTH_PASSWORD` と両方あり、`SCRUM_BOARD_API_KEY` が無いときだけ `Authorization` を送る（その場合も `https:` かループバックの `http:` 必須） |
| `SCRUM_BOARD_AUTH_PASSWORD` | 任意 | Basic Auth パスワード。片方だけだと認証ヘッダは送らない |

**認証の選び方。** ローカル（`http://127.0.0.1:4200`）は認証なしで足ります。本番の `/api/` は、アプリの Cookie・API キー・アプリの Basic のどれかだけが有効で、**nginx のエッジの Basic（デプロイの `AUTH_USER` / `AUTH_PASSWORD`）は `/api/` を通りません**（SECURITY.md）。本番では `SCRUM_BOARD_API_KEY` を使ってください。`SCRUM_BOARD_AUTH_*` は、アプリの Basic（ユーザーの実パスワードを設定に置くことになるので非推奨）か、nginx が `/api` も守るローカルの構成向けです。エッジの資格情報を設定すると、本番の `/api/` で 401 になり、アプリの Basic の失敗カウンター（5 回で IP ごとに 15 分ロック）を消費します。

**API キーの作り方。** ブラウザの設定画面で発行します（平文は発行時に 1 度だけ表示されます）。MCP からは発行も失効もできません。パスワードの変更・ユーザーの無効化・全端末ログアウトでキーは失効します。

**平文 HTTP の制約。** API キー、またはユーザーとパスワードの資格情報を送るとき、`SCRUM_BOARD_BASE_URL` は **`https:`** か、**ループバックの `http:`**（`localhost` / `127.0.0.1` / `::1`）に限ります。それ以外の `http:` では起動時に `insecure_auth_transport` で止まり、資格情報を送りません。

**リダイレクトは追いません。** `fetch` は `redirect: 'manual'` で呼ぶので、`SCRUM_BOARD_BASE_URL` の先が 3xx を返すと `HTTP 3xx` の失敗になります（別のホストへ `X-Api-Key` が送られるのを防ぐため）。`SCRUM_BOARD_BASE_URL` には最終の URL を書いてください。

**`HTTP 401` のとき。** キーの誤り（形が違うキーも、起動時には止まらず 401 になります）、失効、連続 5 回の失敗による 15 分のロックのいずれかです。設定画面で新しいキーを発行して差し替えてください。間違ったキーのまま再起動を繰り返すと、その IP は一時的にロックされます。

## Claude Code / Codex 設定例

`<repo>` をこのリポジトリの絶対パスに置き換えてください。

```json
{
  "mcpServers": {
    "scrum-board": {
      "command": "node",
      "args": ["<repo>/mcp/dist/index.js"],
      "env": {
        "SCRUM_BOARD_BASE_URL": "http://127.0.0.1:4200"
      }
    }
  }
}
```

本番のボードに繋ぐときは、`SCRUM_BOARD_BASE_URL` を `https:` の URL にし、`env` に `SCRUM_BOARD_API_KEY`（下の値はダミー）を足します。キーを書いた設定ファイルはコミットしないでください。

```json
"env": {
  "SCRUM_BOARD_BASE_URL": "https://<board-host>",
  "SCRUM_BOARD_API_KEY": "sbk_xxxxxxxxxxxxxxxx"
}
```

アプリの Basic を使う場合は、代わりに `SCRUM_BOARD_AUTH_USER` / `SCRUM_BOARD_AUTH_PASSWORD` を足します（非推奨）。

## ツール一覧

アイテム操作の入力は公開 `number` / 列名のみ（内部 item `id` は取らない）。`projectId` 省略時はサーバの active project に委ねます。

| ツール | 用途 | 主な引数 |
|--------|------|----------|
| `list_projects` | プロジェクト一覧 | なし |
| `get_board` | 列・アイテム・settings（アイテムの説明は先頭 500 文字まで、`solution` は空文字。全文は `get_item`） | なし |
| `set_active_project` | アクティブプロジェクト切替 | **必須** `activeProjectId` |
| `get_item` | 番号で取得 | **必須** `number`；任意 `projectId` |
| `create_item` | 作成（列名を GET /api/board/meta から id 解決） | **必須** `title`, `description`, `column`；任意 `projectId`, `assignee` |
| `update_status` | 列名で移動 | **必須** `number`, `status`；任意 `projectId` |
| `update_assignee` | 担当者変更（空文字でクリア） | **必須** `number`, `assignee`；任意 `projectId` |
| `update_item` | フィールド部分更新 | **必須** `number`；任意 `projectId`（**解決用のみ**）とパッチ（`title` / `description` / `dueAt` / `closeReason` / `prUrls`）のうち 1 つ以上 |

`update_item` は get→`number`（と指定時 `projectId`）照合→正の内部 `id` で PATCH→応答の `id`/`number` 再照合します。`projectId` 引数は検索スコープのみ（所属変更は MCP MVP 外）。列移動は `update_status`、担当は `update_assignee` を使います。

失敗時は `isError: true` とし、`HTTP <status>` や `network_error` / `invalid_json` / `identity_mismatch` / `column_not_found` / `no_patch_fields` などの短い固定文のみ返します（秘密・生ボディは出しません）。

## 不足 API

1. **`PATCH /api/items/by-number/{number}` の汎用部分更新が無い** — タイトル・説明・dueAt・closeReason・projectId・prUrls 等は内部 id の `PATCH /api/items/{id}` が必要。MCP は get→number 照合→id→PATCH で回避。
2. （必要なら実装後に増えたギャップも同じ節へ追記。API 実装は別カード。）
