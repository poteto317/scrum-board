# 実装プラン: #302 MCP stdio 公開ツール登録・呼び出しテスト

設計: `docs/superpowers/specs/2026-12-10-card302-mcp-stdio-tools-tests-design.md`

知見: L-060, L-001, L-002, L-1882, L-1932

## Task 0 — 準備
- [ ] ブランチ `cursor/mcp-stdio-tools-tests-f56e`（作業中）
- [ ] `cd mcp && npm ci`（必要なら）

## Task 1 — モック HTTP ヘルパ
- [ ] 新規テストファイルは **1 ファイル**（例: `mcp/src/stdio-tools.test.ts`）にまとめ、`node:http.createServer` で `127.0.0.1:0` を立てる（並列 suite での `dist` clean 競合を避ける）
- [ ] ルート:
  - `GET /api/items/by-number/8` → 200 + JSON アイテム（固定 fixture）
  - `PATCH /api/items/by-number/8/status` → 成功時 200 + JSON／エラー時 500（ケースで切替）
- [ ] 受信した method / url / body を記録し、assert 可能にする（L-060）
- [ ] 成功応答は `Content-Type: application/json`
- [ ] `beforeEach` で応答モードを成功既定に戻し、記録したリクエストをクリア（ケース間リーク防止）

## Task 2 — stdio クライアント起動（L-1882）
- [ ] `beforeAll` 順: モック listen → `mockOrigin = \`http://127.0.0.1:${port}\``（`localhost` / `::` を使わない）→ **毎回** `execFile('npm', ['run', 'build'], { cwd: mcpRoot })` → `StdioClientTransport` + `Client` connect
- [ ] `mcpSrcDir`（`import.meta.url` 基準の `mcp/src`）から `mcpRoot`（`mcp/`）と `dist/index.js` の絶対パスを組み立てる。起動は `command: process.execPath`、`args: [absolutePathToDistIndex]`
- [ ] `env` は `{ SCRUM_BOARD_BASE_URL: mockOrigin }` のみ（`process.env` スプレッド禁止、AUTH なし）
- [ ] `afterAll` で client / transport / モック HTTP を閉じる

## Task 3 — listTools / callTool ケース
- [ ] listTools: `tools.map(t => t.name).sort()` を設計の 8 名（sorted）と `toEqual`。`get_item.inputSchema.required` に `number`、`update_status.inputSchema.required` に `number` と `status`
- [ ] get_item 成功: args `{ number: 8 }`。モック GET 到達 + `content[0].text === JSON.stringify(mockItem)` + `isError` 非真
- [ ] update_status 成功: args `{ number: 8, status: 'Doing' }`。モック PATCH + body `{ status: "Doing" }` + `isError` 非真
- [ ] update_status API エラー（L-001, L-002）: 同 args、モック 500 → `isError === true` かつ `content[0].text` に `HTTP 500` を含み、`internal_error` を含まない

## Task 4 — 検証
- [ ] `cd mcp && npm test`（既存 56 + 新規）。stdio スイートの `beforeAll` build が正（別途 `npm run build` は任意確認）
- [ ] 本番 `mcp/src` は原則変更しない（新規テストのみ）。カバレッジ数値の改善は非 AC

## 対象外（設計どおり）
- 全ツール callTool、InMemory を受け入れ代替、index リファクタ、Abort、実 API／Basic
- Vitest の `src` カバレッジ上昇を成功条件にすること