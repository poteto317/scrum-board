# #289 プラン

設計: `docs/superpowers/specs/2026-12-07-card289-hide-ai-fab-when-open-design.md`

制約: 入口ボタンのみ `@if (!open())`。`showEntry` / `isAiChatRoute` / 送信 UI / CSS 位置の変更なし。受け入れ「送信を妨げない」は入口不在で充足（送信クリック E2E なし）。フォーカス復元テストは閉じたあと `entry(f)` を取り直す。

## タスク

1. [x] `frontend/src/app/ai-chat-fab.html`: 入口 `<button class="ai-chat-fab-entry">` を `@if (!open()) { ... }` で囲む（パネルの `@if (open())` とは独立）。
2. [x] `frontend/src/app/ai-chat-fab.spec.ts`:
   - 追加: 開いたあと `entry(f)` が `null`、閉じたあと再び非 null。
   - 修正: 「開く前の `btn` と `document.activeElement` の同一性」を使うケース（Esc 後フォーカス復元、dialog オープン時スキップ等）は、閉じ処理のあとに `entry(f)` を取り直してから比較する。
3. [x] 検証: `cd frontend && node scripts/run-ng-test.mjs --include='**/ai-chat-fab.spec.ts'` が緑。
