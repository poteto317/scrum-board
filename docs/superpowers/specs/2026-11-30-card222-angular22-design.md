# カード #222: Angular 21→22 一括更新設計

## 背景

Dependabot が `@angular/cdk` / `forms` / `cli` / `compiler` / `build` を個別に 22.3.0 へ上げた PR（#184 #186 #188 #190 #191）がある。単体マージは peer（`@angular/common@^22` 等）で `npm ci` が ERESOLVE になり、`npm-audit-frontend` が失敗する。本体の `@angular/core` 等はまだ 21。

## 決めたこと（推奨案採用）

### スコープ境界

| やること | やらない（範囲外） |
|--|--|
| **`frontend/` のみ**: `@angular/*`（dependencies + devDependencies）を **22.3.x に一括**更新 | 個別 Dependabot PR をそのままマージ |
| Angular が要求する同梱 peer（例: typescript / zone.js / rxjs の必須バンプ）のみ伴走 | Node 24→26（#223）、mcp メジャー（#224）、無関係な npm ついで更新 |
| `package-lock.json` を整合させ、`npm ci` / `npm audit --omit=dev` / 既存 frontend 検証を通す | `--legacy-peer-deps` / `--force`、npm audit ignore、**新規** `overrides`、CI ゲート緩和（L-1380） |
| Angular 22 に必須のビルド／テスト修正のみ（破壊的変更の最小対応） | 機能追加・ルーティング変更・大規模テンプレ書き換え（別カード） |
| PR マージ後、#184 #186 #188 #190 #191 を人手で close（自動 close されていなければ） | `mcp/`・`backend/`・`.github/workflows`・OpenAPI（L-974）の変更 |

### 更新方針

1. 正本は **本カードの 1 PR**。Dependabot の断片 PR は使わない。
2. ターゲット: 全 `@angular/*` を **22.3.x**（Dependabot と同系。`^22.3.0`）に揃える。受け入れも 22.3.x。
3. 手順の推奨: `frontend` で `npx ng update @angular/core@22 @angular/cli@22`（必要なら `@angular/cdk@22`）。失敗時は手動で同一 22.3.x へ揃えて `npm install`。
4. Angular 必須の同梱更新は範囲内。それ以外のパッケージ更新は範囲外。
5. ローカルゲート: `npm ci`、`npm audit --omit=dev`、`npm test`、`npm run build`（いずれも `frontend/`）。
6. マージ条件: CI 5 本 SUCCESS — `deploy-guards`, `gitleaks`, `govulncheck`, `npm-audit-frontend`, `npm-audit-mcp`（出所: secret-scan / dependency-vuln）のうえ `gh pr merge --rebase`。

### 失敗時の扱い（いずれも ignore / legacy-peer-deps / 新規 overrides / ゲート緩和はしない）

| 失敗種別 | 次の扱い |
|--|--|
| peer / ERESOLVE | 一括揃えをやり直し。直せなければ結果に理由を残し、別 Todo |
| `npm audit --omit=dev` が Angular 外の prod 依存で赤 | Angular/公式 peer 以外は **別カード**へ。本カードで無関係パッケージを上げない |
| 破壊的 API が広範囲 | 最小修正で通る範囲だけ。機能・ルーティング変更が要るなら別カードへ切り出し |
| CI 5 本失敗 | ログ原因を直し再 push。緩和はしない |

### 手順

1. 設計／プランレビュー後、作業ブランチで一括更新
2. コンパイル／テストの破壊的変更を最小修正
3. ローカルゲートを通す
4. 文書結果節・#222 description を更新
5. PR 作成〜CI 5 本 SUCCESS 後に rebase マージ
6. #184 #186 #188 #190 #191 が open なら `gh pr close`（自動 close 済みなら確認のみ）

## 受け入れ

1. frontend の `@angular/*` が **22.3.x** に揃っている（21.x が残っていない）
2. `frontend` で `npm ci` と `npm audit --omit=dev` が成功
3. `frontend` で `npm test` と `npm run build` が成功
4. 本 PR の CI 5 本（上記）が SUCCESS で rebase マージ済み
5. #184 #186 #188 #190 #191 が close 済み（人手または Dependabot 自動）

## 知見

| ID | 守ること |
|--|--|
| L-1380 | ignore・ゲート緩和・無理な peer 無視で緑化しない。Angular 22 必須のビルド/テスト修正のみ許可。監査だけのための無関係変更は禁止 |
| L-974 | OpenAPI を触らない |
| L-1537 | 依存衝突を手抜きオプションで押し通さない（本カードは一括解決） |

## 結果（完了スナップショット）

- `@angular/*` → `^22.3.0` 一括（`ng update`）。typescript → `~6.0.3`（Angular 要求）
- マイグレーション: ChangeDetectionStrategy.Eager、`withXhr`、`$safeNavigationMigration`、tsconfig 診断など
- ビルド修正: `errorMessage` に optional `fallback` を追加し、`weekly-report.ts` から画面文言を渡す（既存の `||` 呼び出しは本カードでは触らない）
- `tsconfig.app.json` の nullish/optional 診断 suppress は `ng update` 公式マイグレーション（テンプレ全面修正は逸脱のため別カード）
- ローカル: `npm ci` / `npm audit --omit=dev` / `npm test` (1707) / `npm run build` 成功
- Dependabot #184 #186 #188 #190 #191: PR マージ後に close
