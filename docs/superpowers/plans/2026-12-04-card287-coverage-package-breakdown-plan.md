# #287 プラン

設計: `docs/superpowers/specs/2026-12-04-card287-coverage-package-breakdown-design.md`

1. [x] BE: `CoveragePackage` / normalize / Prepared に Packages、単体テスト
2. [x] migrate + schema: `packages_json` JSON NULL、repo list/create、memory
3. [x] OpenAPI CoverageRecord / Create に packages
4. [x] FE: api 型、coverage 一覧に内訳表、intro 文言更新、spec
5. [x] `parse-go-cover-packages.mjs`（dirname 平均・80 truncate）+ upload が `--from-go-cover` で packages 送付
6. [x] 検証: `go test ./internal/kanban/ -run Coverage` / `cd frontend && node scripts/run-ng-test.mjs --include='**/coverage.spec.ts'` / `node --test scripts/parse-go-cover-packages.test.mjs`

制約: 手動フォームに packages 入力なし。チャートは触らない。
