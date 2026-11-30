# カード #222: Angular 21→22 実装プラン

> **For agentic workers:** 設計 `docs/superpowers/specs/2026-11-30-card222-angular22-design.md` に従う。変更は `frontend/` のみ。`--legacy-peer-deps` / `--force` / audit ignore / 新規 overrides / ゲート緩和はしない（L-1380 / L-1537）。OpenAPI 非接触（L-974）。

**Goal:** `@angular/*` を 22.3.x に一括更新し、ローカルゲートと CI 5 本を通してマージする。

**Design:** `docs/superpowers/specs/2026-11-30-card222-angular22-design.md`

**知見:** L-1380, L-974, L-1537

### Task 1: 一括更新
- [x] 作業ブランチ作成（ローカル Node は CI と同じ 24 系を使う）
- [x] `frontend` で `npx ng update @angular/core@22 @angular/cli@22`（必要なら `@angular/cdk@22`）。失敗時は全 `@angular/*` を `^22.3.0` に揃えて `npm install`。それでも ERESOLVE なら手抜きせず結果に理由を残し別 Todo（L-1537）
- [x] Angular 必須の同梱 peer（typescript / rxjs / zone.js 等）のみ伴走し、要求範囲へ揃えたことを確認。新規 overrides を足さない

### Task 2: 破壊的変更の最小修正
- [x] `npm test` / `npm run build` の失敗を Angular 22 必須の範囲で直す
- [x] 機能追加・ルーティング変更はしない（必要なら別 Todo）

### Task 3: 検証
- [x] `cd frontend && npm ci && npm audit --omit=dev && npm test && npm run build`
- [x] `package.json` の `@angular/*` がすべて `^22.3.` 系（21.x 残存なし・22.3.x 帯）
- [x] audit が Angular 外で赤なら設計の失敗表どおり別カード（本カードで無関係 bump しない）

### Task 4: 完了
- [x] 設計結果節・#222 description 更新
- [x] PR 作成。`git diff --name-only origin/main...HEAD` が `frontend/`（＋本カードの docs）に限定されていることを確認
- [x] CI 5 本を個別確認（`gh pr view <n> --json statusCheckRollup`）: `deploy-guards`, `gitleaks`, `govulncheck`, `npm-audit-frontend`, `npm-audit-mcp` が SUCCESS → `gh pr merge --rebase`
- [x] #184 #186 #188 #190 #191 を close（未 close なら）
