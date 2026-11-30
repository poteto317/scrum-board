# カード #224: mcp ツールチェーン実装プラン

> **For agentic workers:** 設計 `docs/superpowers/specs/2026-11-30-card224-mcp-tooling-design.md` に従う。**Design:** 同パス。L-1380 / L-1537 / L-1538 / L-974。

**Goal:** mcp の typescript・vitest・@types/node をメジャー一括更新し、検証後マージする。

**知見:** L-1380, L-1537, L-1538, L-974

### Task 1: 依存一括（mcp/ のみ）
- [x] `typescript@7` / `vitest@5` / `@types/node@26` を入れ lock 更新
- [x] `mcp/tsconfig.json` に `compilerOptions.types: ["node"]`（必須）
- [x] Vitest 5 / tsc の最小互換修正（`types: ["node"]` のみで build/test 緑）

### Task 2: 検証（Node 26）
- [x] `cd mcp && npm ci && npm test && npm run build`
- [x] `npm audit --omit=dev` — 0 vulnerabilities

### Task 3: 完了
- [x] 結果節（ローカル検証）を設計に反映
- [ ] PR → CI 5 本 SUCCESS（`deploy-guards`, `gitleaks`, `govulncheck`, `npm-audit-frontend`, `npm-audit-mcp`）→ `gh pr merge --rebase`
- [ ] #183 #187 #189 close
- [ ] #224 solution
