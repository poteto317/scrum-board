# カード #223: Node 24→26 更新設計

## 背景

Dependabot PR #175（frontend/Dockerfile）と PR #178（deploy/Dockerfile）が `node:24-alpine` → `node:26-alpine`。Angular 22 は Node 26 を公式サポート。**知見 #178**（レッスン由来: CI 緑 ≠ イメージスキャン済み）は PR #178 とは別物。

## 決めたこと（推奨案採用）

### スコープ境界

| やること | やらない |
|--|--|
| `frontend/Dockerfile`・`deploy/Dockerfile`・`compose.yaml` の `web-dev` の Node を 26-alpine へ | mcp メジャー（#224） |
| `deploy` の **全 FROM（3 行）** の digest 固定を維持（Node 行も `@sha256:`） | 新規脆弱性スキャナ導入 |
| `.github/workflows/dependency-vuln.yml` の `npm-audit-frontend` / `npm-audit-mcp` の `node-version: "24"` → `"26"` | audit ignore / ゲート緩和（L-1380） |
| ローカルで frontend `npm ci` / `npm test` / `npm run build`（Node 26）。mcp はコード変更なし（CI の Node 26 + 既存 mcp ジョブのみ） | OpenAPI（L-974）、mcp の依存更新 |

### 方針

1. 本カード 1 PR。Dependabot PR #175 / PR #178 はマージせず、完了後 close。
2. deploy Node: `node:26-alpine@sha256:<multi-arch index digest>`。golang / nginx の既存 digest は触らない（3 行とも `@sha256:` のまま）。
3. frontend Dockerfile と compose `web-dev` はタグ `node:26-alpine`（digest 無し可）。
4. マージ条件: CI 5 本 SUCCESS — `deploy-guards`, `gitleaks`, `govulncheck`, `npm-audit-frontend`, `npm-audit-mcp` のうえ `--rebase`。

### 失敗時

| 種別 | 扱い |
|--|--|
| ビルド/テスト失敗 | Node 26 必須の最小修正。大規模は別カード |
| `npm-audit-*` 失敗 | ignore しない（L-1380）。Node 26 起因の依存修復が本カード範囲を超えるなら別 Todo |
| digest 取得不能 | カード未了。deploy をタグのみへ落とさない |

## 受け入れ

1. frontend/deploy/compose web-dev の Node が 26-alpine（deploy Node 行は digest 付き）
2. dependency-vuln の該当 2 ジョブの node-version が 26
3. frontend ローカル検証（Node 26）成功、PR CI 5 本 SUCCESS でマージ（知見 #178: これは Docker ベースの脆弱性スキャン完了を意味しない）
4. Dependabot PR #175 / PR #178 close

## 知見

| ID | 守ること |
|--|--|
| 知見 #178 | CI 緑 ≠ スキャン済み（PR #178 と混同しない） |
| L-1380 | ignore / ゲート緩和しない |
| L-974 | OpenAPI 非接触 |

## 結果（実装後に追記）

- frontend / deploy / compose `web-dev` → `node:26-alpine`（deploy Node 行は `@sha256:6bd9ab43…`）
- `dependency-vuln.yml` の `npm-audit-frontend` / `npm-audit-mcp` → `node-version: "26"`
- Node 26 で `npm test` が実験的 global `localStorage`（`--localstorage-file` 未指定だと undefined）により大量失敗 → `frontend/scripts/run-ng-test.mjs` が `NODE_OPTIONS=--localstorage-file=.angular/vitest-localstorage-<pid>.json` を Vitest worker に継承（終了時 unlink）。結合ロジックは `run-ng-test-node-options.mjs` + node:test。Node 26 / 24.15 とも 1707 passed、`npm run build` OK、hardening OK
- Dependabot PR #175 / #178 はマージ後 close 予定
