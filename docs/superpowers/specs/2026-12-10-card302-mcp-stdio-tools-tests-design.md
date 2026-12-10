# 設計: #302 MCP stdio 経由の公開ツール登録・呼び出しテスト

## 背景
週次カバレッジ点検 #300。MCP テストは 56 件通過するが、`mcp/src/tools.ts` の関数カバレッジは約 43%。`createToolHandlers` は直接テスト済みで、`registerTools` のコールバックと `mcp/src/index.ts` の stdio エントリーは通っていない。

**注:** 本カードの stdio 正本は子プロセスの `dist/index.js` を起動する。Vitest が測る `src/tools.ts` 行カバレッジは必ずしも上がらない。受け入れはプロトコル配線の固定であり、カバレッジ数値の改善は成功条件にしない（必要なら別カード／任意の InMemory）。

## 目標
MCP クライアントが **stdio** でサーバに接続し、公開ツール一覧・入力スキーマ取得と、代表ツールの成功／API エラー応答を固定する。本番 API・実認証情報には依存しない。

## 受け入れ条件（カード本文）
1. テスト用 HTTP サーバーを使い、MCP クライアントが stdio 接続で公開ツール一覧と入力スキーマを取得できる。
2. 代表の読み取り・更新ツールが正しいハンドラーに到達し、成功結果と API エラーを MCP 応答として返す。
3. 本番 API や実際の認証情報に依存しない。

## 方針
- **stdio 正本**: ビルド済み `mcp/dist/index.js` を `StdioClientTransport` で子プロセス起動し、`Client.listTools` / `Client.callTool` を使う（受け入れの「stdio 接続」を満たす）。
- **ビルド（L-1882）**: stdio スイートの `beforeAll`（または `test:stdio = build && vitest …stdio…`）で **毎回** `npm run build` する。ドキュメントだけの「事前に build」や mtime 判定に頼らない。グローバル `npm test` 全体を常に build 付きにする必要はない（単体が遅くなるため）。子プロセスは `node` + `dist/index.js` の絶対パス（または `cwd: mcp`）で起動する。
- **HTTP**: Vitest 内で `node:http.createServer` を `127.0.0.1:0` に立てる。成功応答は `Content-Type: application/json` + JSON ボディ（`createHttpClient` が `response.json()` するため）。
- **環境変数**: `StdioClientTransport` の `env` は `SCRUM_BOARD_BASE_URL` のみ上書きする。`process.env` をスプレッドしない（SDK が PATH 等をマージする。親の `SCRUM_BOARD_AUTH_*` を引きずらない）。`SCRUM_BOARD_AUTH_*` は渡さない。
- **代表ツール**: 読み取り `get_item`、更新 `update_status`（既存ハンドラ単体テストと揃える）。
- **本番コード**: 原則変更しない。`index.ts` は top-level で stdio 接続するため、stdio テストは spawn 経由。`registerTools` 単体の InMemory は任意の追加であり、受け入れの代替にはしない。
- **既存 `tools.test.ts`**: `createToolHandlers` の正本として残す。プロトコル配線の正本は新規 stdio テストに置く。

## 知見
- **L-060**: モック HTTP の method/path を assert し、代表ツールが正しいハンドラー経路に到達したことを固定する。
- **L-001**: API エラー時は MCP 結果の `isError === true` を確認し、成功扱いしない。
- **L-002**: 失敗形の取り違え防止（本カードでは HTTP 失敗文 `HTTP 500` と `safeTool` の `internal_error`）。
- **L-1882**: 検証が成果物に依存するなら、検証の前に毎回ビルドする（stdio → `dist`）。
- **L-1932**: Abort／reject 経路は本カード対象外。stdio 子プロセスの正常接続と callTool のみ。

## 公開ツール一覧（期待）
`list_projects`, `get_board`, `set_active_project`, `get_item`, `update_status`, `update_assignee`, `create_item`, `update_item`（計 8）

## テストケース
| ケース | 期待 |
| --- | --- |
| listTools | 名前集合がちょうど上記 8（sort 後 `toEqual`。余分も欠落も不可）。`get_item.inputSchema` の required に `number`。`update_status.inputSchema` の required に `number` と `status` |
| get_item 成功 | モックが `GET /api/items/by-number/8` を受け、JSON アイテムを返す。MCP 応答は `isError` が真でなく、`content[0].text === JSON.stringify(mockItem)` |
| update_status 成功 | モックが `PATCH /api/items/by-number/8/status` と body `{ status: "Doing" }` を受け、JSON を返す。MCP 応答は `isError` が真でない |
| update_status API エラー | モックが 500 を返す。MCP 応答は **`isError === true`** かつ本文に **`HTTP 500`** を含む。`safeTool` の `internal_error` 経路ではない（L-002） |

## 対象外
- 全 8 ツールの callTool 網羅（代表 2 + listTools で登録を担保）
- 実ホスト／Basic 認証付き E2E
- InMemoryTransport のみのテストを受け入れ代替とすること
- `index.ts` のリファクタ（抽出）— 必要になったら別カード
