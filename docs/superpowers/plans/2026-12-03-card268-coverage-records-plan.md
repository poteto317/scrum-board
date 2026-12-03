# カード #268 カバレッジ記録ページ 実装プラン

設計: `docs/superpowers/specs/2026-12-03-card268-coverage-records-design.md`

**Goal:** `/coverage` でアクティブプロジェクトのカバレッジ記録を list/create/delete。

**知見:** L-040（切替・mutate 世代）、L-001/L-044、L-002、L-901、L-653/L-408、L-934（`projectId`）、L-974（OpenAPI）。

**検証:** `cd backend && go test ./internal/kanban/ -run Coverage -count=1`。FE は `node scripts/run-ng-test.mjs` があればそれ、なければ `npx ng test` で coverage/app/header-menu。コミットはしない。

## ファイル

- `backend/internal/kanban/coverage_migrate.go` + Initialize in `cmd/server/main.go`
- `coverage.go`、`coverage_repo.go`、`coverage_handler.go`、`handler.go`
- `coverage_memory_test.go` + handler/repo テスト、`docs/openapi.yaml`
- `frontend/src/app/coverage.ts|html|css|spec.ts`、`api.ts`、`app.routes.ts`、`app.html`、`app.spec.ts`、`header-menu.ts` + spec

## Task 1: DB + repo + API（赤→緑）

- [x] migrate CASCADE + Initialize* + index
- [x] List(200)/Create/Delete + validation + 順序
- [x] handler tests ACL / projectId（L-901）+ memory
- [x] openapi（L-974）

## Task 2: Frontend page

- [x] CoveragePage + api（`projectId` クエリ）
- [x] switch reload + load/actionGeneration + endSwitch + busy + projectSwitching 無効（L-040）
- [x] sidebar 7 リンク + resolvePageKind + specs
- [x] 空一覧は成功の空配列（L-002）。成功後のみ一覧更新（L-001）

## 実施状況

実装済み（サブエージェント）。