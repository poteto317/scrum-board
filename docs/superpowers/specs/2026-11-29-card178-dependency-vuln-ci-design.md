# 依存脆弱性の検知（#178）設計

## 背景

> セキュリティ[低] 依存ライブラリの脆弱性を調べる仕組みが CI にない

Dependabot は `github-actions` のみ。CI は `secret-scan.yml`（gitleaks + deploy-guards）だけで、`govulncheck` / `npm audit` が無い。Go・npm・Docker ベースの既知脆弱性に気付けない。

**完了条件:**

1. 依存更新の PR が Dependabot で自動作成される（gomod / npm / docker）。
2. 既知の脆弱性があると CI で分かる（ゲート失敗）。**ゲート対象は Go（govulncheck）と npm（frontend・mcp の `--omit=dev`）のみ。** docker ベースは Dependabot 更新に任せ、イメージスキャナ（Trivy 等）はスコープ外。

## 決めたこと（推奨を採用）

1. **CI:** 新規 `.github/workflows/dependency-vuln.yml`（`secret-scan` と責務分離）。
2. **ゲート:** 検出時はジョブ失敗（`continue-on-error` しない）。ignore リストは置かない。恒常赤になる場合は別カードで依存修復または方針変更を起票し、ゲートを緩めない（L-1380）。
3. **既存検出（初回緑化・同 PR 必須）:** Dependabot / workflow / ピン検査と一緒に、ゲートを初回から通すための修復もこの PR に含める。
   - Go: `actions/setup-go` に `go-version-file: backend/go.mod` と **`check-latest: true`**。stdlib 修正追従のため `backend/go.mod` に `toolchain go1.26.11`（govulncheck 緑化時点）を置く。
   - mcp: `@modelcontextprotocol/sdk` を zod 4 対応版へ上げ、直接依存 `zod` を `^4.6.6` 以上に更新。
4. **Dependabot docker:** カードどおり `deploy/` と `frontend/` のみ。`backend/Dockerfile` はスコープ外（Todo #215）。
5. **Action ピン:** 全 workflow の `uses:` は 40 桁 SHA。**`secret-scan.yml` と `dependency-vuln.yml` のすべての checkout に `persist-credentials: false`**。ピン検査を両ファイルに適用する。

## 方針

### Dependabot（`.github/dependabot.yml`）

既存の `github-actions`（週次）に加え、いずれも `interval: weekly`:

| ecosystem | directory |
| --- | --- |
| `gomod` | `/backend` |
| `npm` | `/frontend` |
| `npm` | `/mcp` |
| `docker` | `/deploy` |
| `docker` | `/frontend` |

### CI（`dependency-vuln.yml`）

トリガ: `push` / `pull_request` → `main`（secret-scan と同型）。

**ピンする Action（実装時に `gh` で SHA 再確認可）:**

| Action | タグ目安 | SHA（設計時点） |
| --- | --- | --- |
| `actions/checkout` | v4 | `11d5960a326750d5838078e36cf38b85af677262`（既存 secret-scan と同じ） |
| `actions/setup-go` | v5.6.0 | `d35c59abb061a4a6fb18e82ac0862c26744d6ab5` |
| `actions/setup-node` | v4.4.0 | `49933ea5288caeca8642d1e84afbd3f7d6820020` |

| ジョブ | 内容 |
| --- | --- |
| `govulncheck` | checkout（`persist-credentials: false`）→ setup-go（上記 + `check-latest: true`）→ `working-directory: backend` で `go run golang.org/x/vuln/cmd/govulncheck@ef4cb2f7cae47fe3e21fc596455f694951867b29 ./...`（v1.10.0 のコミット固定。Actions の 40hex 方針に揃える） |
| `npm-audit-frontend` | checkout → setup-node（**`node-version: "24"`**。engines 未定義のため deploy/frontend Dockerfile の node:24 に合わせる）→ `frontend` で `npm ci` → `npm audit --omit=dev`（脆弱性 1 件以上で非ゼロ＝失敗） |
| `npm-audit-mcp` | 同様（`mcp/`、Node 24）の audit に加え、同 PR の zod4 緑化回帰として `npm test` → `npm run build`（frontend は audit のみ） |

**permissions:** `contents: read`（secret-scan と同型。書き込み不要）。

**npm の対象範囲:** カード指定どおり `--omit=dev`（本番依存のみ）。devDependencies はこのゲートの対象外（意図的）。

ログに秘密を出さない（L-031）。advisory の必要最小限の要約は許容。

### ピン検査

`scripts/check-workflow-action-pins.sh` を拡張する。

- **検査対象:** `secret-scan.yml` と `dependency-vuln.yml` を毎回チェック（デフォルトで両ファイル。`WORKFLOW_ACTION_PINS_FILE` は単一上書き用に残してもよいが、deploy-guards からの呼び出しは**両ファイル**）。
- **deploy-guards:** 既存どおり当該スクリプトを `bash -n`・実行・`--selftest`。実行時に両 YAML を見るようにする。
- **secret-scan.yml:** pinned `uses` が **ちょうど 3**。各 checkout に `persist-credentials: false`。
- **dependency-vuln.yml:** すべての `uses` が `owner/repo@<40hex>`。`actions/checkout@` が 1 つ以上。各 checkout に `persist-credentials: false`。
- **selftest:** 上記両ファイル向けの期待（secret-scan=3 uses、dependency-vuln の SHA 形式・persist-credentials）を壊すフィクスチャで失敗することを固定。

### 実装の責務分割（コミット順の目安）

1. Dependabot 設定
2. `dependency-vuln.yml` + Action SHA
3. ピン検査スクリプト拡張 + secret-scan の `persist-credentials`
4. mcp sdk/zod 更新（初回緑化）
5. 設計・プラン docs

同一 PR に束ねる根拠: ゲートだけ先に入れると main が恒常赤になるため、初回緑化の修復は同 PR 必須。

### スコープ外

- `backend/Dockerfile` の Dependabot（#215）
- DB 監査テーブル、アプリ実行時の脆弱性スキャン、Dependabot auto-merge
- 画像の Trivy 等（カード未記載）
- ゲート緩和・audit ignore ファイル

## 知見

L-031 / Action SHA 固定・Dependabot actions 週次（#106） / L-1380（ignore 先送り禁止。修復不能時は別カード）
