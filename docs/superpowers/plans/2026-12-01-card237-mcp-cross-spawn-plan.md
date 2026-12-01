# #237 mcp cross-spawn 更新 — 実装プラン

## Goal
mcp の critical cross-spawn を 7.0.7+ にし、CI `npm-audit-mcp` 相当（Node 26 / npm ci / audit omit=dev）を緑に、mcp test/build も緑。

## 気をつける知見
- 依存更新は lock と検証をセット
- スコープを mcp/ に閉じる
- audit fix は最小差分のみ残す

## Tasks

### Task 1: ベースラインと修正適用（mcp/・Node 26 相当）
- [x] Node 26 相当で `cd mcp && npm ci && npm audit --omit=dev` / `npm ls cross-spawn --all` を記録（local node v26.13.1、baseline critical 1）
- [x] 手順固定: `npm audit fix` のみで cross-spawn **7.1.2**。無関係差分なし・overrides 不要
- [x] SDK bump 不要。lock のみ更新

### Task 2: ローカル検証（Node 26・CI audit 手順 + 受け入れ2）
- [x] Node 26 相当であることを確認してから実行（v26.13.1）
- [x] CI `npm-audit-mcp` 相当: `cd mcp && npm ci && npm audit --omit=dev` → 0
- [x] 受け入れ2（CI 外）: `npm ls cross-spawn --all` → 7.1.2 のみ
- [x] `npm test`（56 pass）次いで `npm run build` OK

### Task 3: 差分確認
- [x] 依存更新の `git diff --name-only` が mcp の package-lock のみ。設計・プラン docs は同 PR 可
- [x] 採用版 7.1.2 を記録

### Task 4: PR 後の CI
- [ ] PR 作成後に `npm-audit-mcp` が成功することを確認（受け入れ5）
