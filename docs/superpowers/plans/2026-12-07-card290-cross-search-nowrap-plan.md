# #290 プラン

設計: `docs/superpowers/specs/2026-12-07-card290-cross-search-nowrap-design.md`

制約: CSS のみ。`.ai-chat-cross-project` に `white-space: nowrap` と `flex-shrink: 0` の両方。HTML・prefs・送信は触らない。E2E・ピクセル断言なし。

## タスク

1. [x] `frontend/src/app/project-ai-chat.css` の `.ai-chat-cross-project` に `white-space: nowrap;` と `flex-shrink: 0;` を追加する。
2. [x] `frontend/scripts/check-dialog-modal-open-css.mjs` で `project-ai-chat.css` を読み、`.ai-chat-cross-project` の `white-space: nowrap` と `flex-shrink: 0` を `ruleDeclares` で固定する（#290。ファイル先頭コメントにも追記）。
3. [x] 検証: `cd frontend && npm run test:css-contract && node scripts/run-ng-test.mjs --include='**/project-ai-chat.spec.ts'` が緑。
