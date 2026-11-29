# 依存脆弱性 CI（#178）実装プラン

**Goal:** Dependabot で gomod/npm/docker 更新 PR を自動作成し、govulncheck と npm audit で既知脆弱性を CI ゲートする。

**Design:** `docs/superpowers/specs/2026-11-29-card178-dependency-vuln-ci-design.md`

**Lessons:** L-031 / #106 Action SHA / L-1380

**完了条件②の範囲:** Go + npm のみ。docker は Dependabot のみ（スキャナなし）。

---

### Task A: Dependabot

**Files:** `.github/dependabot.yml`

- [x] `gomod` `/backend`、`npm` `/frontend`・`/mcp`、`docker` `/deploy`・`/frontend` を週次で追加（既存 `github-actions` は残す）

### Task B: dependency-vuln workflow

**Files:** `.github/workflows/dependency-vuln.yml`

- [x] `permissions: contents: read`
- [x] **ゲート方針（L-1380）:** 各ジョブに `continue-on-error` を付けない。audit ignore ファイルを追加しない
- [x] ジョブ `govulncheck` / `npm-audit-frontend` / `npm-audit-mcp`
- [x] checkout `@11d5960a…` + `persist-credentials: false`
- [x] setup-go `@d35c59ab…` + `go-version-file: backend/go.mod` + `check-latest: true`
- [x] setup-node `@49933ea5…` + `node-version: "24"`（frontend/mcp）
- [x] `go run golang.org/x/vuln/cmd/govulncheck@ef4cb2f7cae47fe3e21fc596455f694951867b29 ./...`（backend・v1.10.0 commit）
- [x] frontend: `npm ci` → `npm audit --omit=dev`
- [x] mcp: `npm ci` → `npm audit --omit=dev` → `npm test` → `npm run build`（zod4 緑化の CI 回帰）

### Task C: ピン検査 + secret-scan

**Files:** `scripts/check-workflow-action-pins.sh`、`.github/workflows/secret-scan.yml`

- [x] `WORKFLOW_ACTION_PINS_FILE` 未設定時は **secret-scan.yml と dependency-vuln.yml の両方**に `check_file` する（単一パス上書きは従来どおり）
- [x] **secret-scan:** uses ちょうど 3；各 checkout の `with.persist-credentials: false`（`uses:` 行ではなく step の `with:` を見る）
- [x] **dependency-vuln:** 全 uses が 40hex；checkout ≥1；各 checkout に `persist-credentials: false`（secret-scan の件数検査を流用しない）
- [x] secret-scan.yml の両 checkout に `persist-credentials: false` を付与
- [x] `--selftest` を新期待に合わせる（欠落 SHA / persist-credentials 欠落で失敗）

### Task D: mcp 初回緑化

**Files:** `mcp/package.json`、`mcp/package-lock.json`、必要なら `mcp/src/**`

- [x] `@modelcontextprotocol/sdk` を zod4 対応の新版へ、`zod` を `^4.6.6` 以上へ
- [x] zod 4 の breaking があれば `mcp/src/**` を合わせて直す
- [x] `npm ci` → `npm audit --omit=dev` が 0
- [x] `npm test`（vitest）を通す

### Task E: 検証

- [x] `./scripts/check-workflow-action-pins.sh` と `--selftest`
- [x] `cd backend && go run golang.org/x/vuln/cmd/govulncheck@ef4cb2f7cae47fe3e21fc596455f694951867b29 ./...` が exit 0（失敗時は Go パッチ／依存更新で緑化）
- [x] `cd frontend && npm ci && npm audit --omit=dev`
- [x] `cd mcp && npm ci && npm audit --omit=dev && npm test && npm run build`
