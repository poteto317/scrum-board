# カード #224: mcp ツールチェーン（TS7 / vitest5 / @types-node26）設計

## 背景

#221 から切り出した mcp の開発依存メジャー。Dependabot 断片 PR #183（typescript 7）、#187（vitest 5）、#189（@types/node 26）。#183 の CI 失敗ジョブ名は `npm-audit-mcp` だが、中身は audit 後の regression（`tsc` / `NodeJS`・`process` 型欠落）。L-1538（断片）と同型で、ツールチェーンは一括が安全。

**前提:** #223 マージ済みで CI / ローカル検証の Node は 26。

## 決めたこと（推奨案採用）

### スコープ境界

| やること | やらない |
|--|--|
| **`mcp/` のみ**: `package.json` + lock で typescript 7・vitest 5・@types/node 26 を一括更新 | Dependabot 断片 PR の個別マージ |
| `mcp/tsconfig.json` に `compilerOptions.types: ["node"]` を必須で入れる | `frontend/`・`backend/`・`.github/workflows`・OpenAPI（L-974） |
| Node 26 で `cd mcp && npm ci` → `npm test` → `npm run build` → `npm audit --omit=dev` | audit ignore / `--legacy-peer-deps` / 無関係な依存の緑化（L-1380） |
| 完了後 Dependabot #183 / #187 / #189 を close | mcp ランタイム依存（sdk / zod）のメジャー |

### 方針

1. 本カード 1 PR。Dependabot 断片はマージせず、完了後 close。
2. TypeScript 7 + `@types/node` でも `types` 未指定だと Node グローバル型が載らず `tsc` が落ちる（#183 の実因）。**`types: ["node"]` は必須**。大規模 rewrite は別カード。
3. `engines.node` は `>=24` のまま（CI は Node 26。ランタイム制約の引き上げは必須ではない）。
4. マージ条件: CI 5 本 SUCCESS（`deploy-guards`, `gitleaks`, `govulncheck`, `npm-audit-frontend`, `npm-audit-mcp`）のうえ **`gh pr merge --rebase`**。
5. 直してよいのはツールチェーン必須修正のみ。無関係 prod 依存のバンプで audit を緑にしない。

### 失敗時

| 種別 | 扱い |
|--|--|
| テスト大量失敗 | Vitest 5 互換の最小修正。大規模は別 Todo |
| `tsc` / Node 型欠落 | `types: ["node"]` を先に直す。それでも API 破壊が本カード範囲外なら defer Todo。ignore しない |
| `npm-audit-mcp` 内 regression（test/build）失敗 | ジョブ名に惑わされず test/build を直す |
| `npm audit` がツールチェーン外の prod 依存で赤 | ignore しない（L-1380）。本カードで触れない依存なら defer Todo |

## 受け入れ

1. mcp の typescript / vitest / @types/node がそれぞれ 7 / 5 / 26 系、かつ `tsconfig` に `types: ["node"]`
2. **Node 26** で `cd mcp && npm ci && npm test && npm run build && npm audit --omit=dev` 成功
3. PR CI 5 本 SUCCESS で `gh pr merge --rebase`
4. Dependabot #183 / #187 / #189 close

## 知見

| ID | 守ること |
|--|--|
| L-1380 | ignore / ゲート緩和 / 無関係依存の緑化をしない。ツールチェーン必須修正のみ |
| L-1537 | 衝突・失敗を本カードの手修復で押し通さない。範囲外は defer |
| L-1538 | 断片 Dependabot を個別マージしない。一括後 close |
| L-974 | OpenAPI を触らない |

## 結果（実装後に追記）

#### ローカル検証
- typescript 7.0.2 / vitest 5.1.2 / @types/node 26.6.11、`types: ["node"]`
- Node 26: `npm ci` / `npm test`（56）/ `npm run build` / `npm audit --omit=dev`（0）
- lock は dev 3 件に伴う transitive 更新を含む（prod 依存の意図的バンプはなし）

#### PR 後（Task 3）
- CI 5 本・Dependabot #183 #187 #189 close
