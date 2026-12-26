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
| `SCRUM_BOARD_API_KEY` | ボード操作に必須 | 設定画面で発行したユーザー API キーを `X-Api-Key` で送信します。空白だけなら未設定です。空白なしの表示可能な ASCII 以外は `invalid_api_key` で起動を停止します。 |

**認証の移行。** ローカルでも本番でも API キーを指定してください。従来の `SCRUM_BOARD_AUTH_USER` と `SCRUM_BOARD_AUTH_PASSWORD` は無視されるため、設定から削除してください。

**API キーの作り方。** ブラウザの設定画面で発行します（平文は発行時に 1 度だけ表示されます）。MCP からは発行も失効もできません。パスワードの変更・ユーザーの無効化・全端末ログアウトでキーは失効します。

**平文 HTTP の制約。** API キーを送るとき、`SCRUM_BOARD_BASE_URL` は **`https:`** か、**ループバックの `http:`**（`localhost` / `127.0.0.1` / `::1`）に限ります。それ以外の `http:` では起動時に `insecure_auth_transport` で止まり、資格情報を送りません。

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
        "SCRUM_BOARD_BASE_URL": "http://127.0.0.1:4200",
        "SCRUM_BOARD_API_KEY": "sbk_xxxxxxxxxxxxxxxx"
      }
    }
  }
}
```

本番のボードに繋ぐときは、`SCRUM_BOARD_BASE_URL` を `https:` の URL にし、`env` に `SCRUM_BOARD_API_KEY`（下の値はダミー）を設定します。キーを書いた設定ファイルはコミットしないでください。

```json
"env": {
  "SCRUM_BOARD_BASE_URL": "https://<board-host>",
  "SCRUM_BOARD_API_KEY": "sbk_xxxxxxxxxxxxxxxx"
}
```


## ツール一覧

アイテム操作の入力は公開 `number` / 列名のみ（内部 item `id` は取らない）。`projectId` 省略時は、API キーの持ち主がサーバで選んでいる active project を使います（プロジェクト限定のキーでは、キーの対象）。

| ツール | 用途 | 主な引数 |
|--------|------|----------|
| `list_projects` | API キーの持ち主が参加しているプロジェクトの一覧（管理者は全件） | なし |
| `get_board` | 列・アイテム・settings（アイテムの説明は先頭 500 文字まで、`solution` は空文字。全文は `get_item`） | 任意 `projectId`（省くと使用中のプロジェクト） |
| `set_active_project` | アクティブプロジェクト切替（API キーの持ち主だけに効く。その人の画面も切り替わる。参加しているプロジェクトだけを指定できる） | **必須** `activeProjectId` |
| `get_item` | 番号で取得 | **必須** `number`；任意 `projectId` |
| `create_item` | 作成（列名を `GET /api/board/meta` から id 解決。`projectId` を指定すると、そのプロジェクトの列から選ぶ） | **必須** `title`, `description`, `column`；任意 `projectId`, `assignee` |
| `update_status` | 列名で移動 | **必須** `number`, `status`；**Todo から動かすときは必須** `assignee`（`Cursor` / `Claude` / `Codex` / `Antigravity` のうち自分に当たるもの）；任意 `projectId` |
| `update_assignee` | 担当者変更（空文字でクリア） | **必須** `number`, `assignee`；任意 `projectId` |
| `update_item` | フィールド部分更新 | **必須** `number`；任意 `projectId`（**解決用のみ**）とパッチ（`title` / `description` / `dueAt` / `closeReason` / `prUrls`）のうち 1 つ以上 |

`update_item` は get→`number`（と指定時 `projectId`）照合→正の内部 `id` で PATCH→応答の `id`/`number` 再照合します。`projectId` 引数は検索スコープのみ（所属変更は MCP MVP 外）。列移動は `update_status`、担当だけの変更は `update_assignee` を使います。

`create_item` は、列名を `projectId` のプロジェクトの列から選びます。ビルド済みの `dist` を使っている場合、更新を取り込んだ後に `mcp/` で `npm run build` をやり直してください。列はプロジェクトごとに分かれているため、古い `dist` で繋ぐと、`projectId` を指定しても使用中のプロジェクトの列から選んでしまいます。

失敗時は `isError: true` とし、`HTTP <status>` や `network_error` / `invalid_json` / `identity_mismatch` / `column_not_found` / `no_patch_fields` などの短い固定文のみ返します（秘密・生ボディは出しません）。`update_status` で必須の `assignee` が無いときは、`assignee_required` と直し方を返します。

## 不足 API

1. **`PATCH /api/items/by-number/{number}` の汎用部分更新が無い** — タイトル・説明・dueAt・closeReason・projectId・prUrls 等は内部 id の `PATCH /api/items/{id}` が必要。MCP は get→number 照合→id→PATCH で回避。
2. （必要なら実装後に増えたギャップも同じ節へ追記。API 実装は別カード。）
