# #286 プラン

設計: `docs/superpowers/specs/2026-12-04-card286-password-button-css-design.md`

制約: 新規 CSS クラスなし・E2E なし。password submit のみ `.primary`。logout-all 等の他ボタンは対象外。

1. [x] `settings.html` の password submit に `class="primary"`。
2. [x] `settings.spec.ts` 既存パスワード節テストで `.primary` を 1 断言。
3. [x] `cd frontend && node scripts/run-ng-test.mjs --include='**/settings.spec.ts'` が緑。
