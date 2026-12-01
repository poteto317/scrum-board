# #237 mcp cross-spawn 更新 — 設計

## 目的
`mcp/` の本番依存に残る critical `cross-spawn@7.0.0–7.0.6`（GHSA-ghv9-86vm-4v8m）を解消し、`npm audit --omit=dev` を 0 にする。CI の `npm-audit-mcp`（`mcp/` で `npm ci` 後の audit）失敗要因を潰す。

## 現状
- `@modelcontextprotocol/sdk@1.32.2` → transitive `cross-spawn@7.0.6`
- Advisory: Windows で batch 起動時のコマンドインジェクション
- `npm audit fix` で修正可能と報告

## 方針（決めたこと）
1. `cross-spawn` を **7.0.7+** にする最小変更のみ（`npm audit fix` で **7.1.2** に解決された場合はその版を採用。別途 overrides floor は必須としない）。手順は (a) `npm audit fix` 試行 → (b) 無関係差分を捨てる → (c) まだ 7.0.6 なら `overrides: { "cross-spawn": "^7.0.7" }` + `npm install`。
2. `@modelcontextprotocol/sdk` の直接 bump は、overrides 無しでは cross-spawn が上がらない場合のみ許可。それ以外は lock / overrides のみ。zod 等は更新しない。
3. 検証は CI と同じく Node 26 相当で、`mcp/` にて `npm ci` → `npm audit --omit=dev` → `npm test` → `npm run build`。

## 非ゴール
- frontend / Go の依存更新
- MCP の機能変更・API 変更
- Windows 固有の実行経路の追加テスト
- zod やその他無関係パッケージの更新

## 受け入れ
1. `cd mcp && npm ci && npm audit --omit=dev` が脆弱性 0（omit=dev のみ）
2. `npm ls cross-spawn --all`（または lock の resolved）が 7.0.7 以上のみ（7.0.0–7.0.6 が残らない）
3. `cd mcp && npm test && npm run build` が成功
4. 実装差分の依存更新は `mcp/package-lock.json` と必要なら `mcp/package.json` のみ（設計・プラン docs は feature フローの記録として同 PR に含めてよい）
5. PR 上で `npm-audit-mcp` が成功する（または同等のローカル再現）

## 知見メモ
- CI `npm-audit-mcp` は Node 26 + `npm ci` + `npm audit --omit=dev`。受け入れも同じ前提。
