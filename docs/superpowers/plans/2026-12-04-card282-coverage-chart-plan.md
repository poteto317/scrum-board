# #282 プラン
1. `frontend/src/app/coverage-chart.ts`: `buildCoverageChartModel(records)`（ASC、points、polyline、ariaLabel）。
2. `coverage.html/css/ts`: loading/error 以外で model があれば SVG。導入文更新。
3. `coverage-chart.spec.ts`: 空・1点・複数。`coverage.spec.ts` で SVG/`aria-label` の有無。

検証: `cd frontend && node scripts/run-ng-test.mjs --include=src/app/coverage-chart.spec.ts --include=src/app/coverage.spec.ts`
