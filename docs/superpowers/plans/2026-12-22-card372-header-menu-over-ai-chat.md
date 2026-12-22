# ヘッダーのメニューを AI チャットのドックより前面にする 実装プラン

**Spec:** `docs/superpowers/specs/2026-12-22-card372-header-menu-over-ai-chat-design.md`

### Task 1

**Files:** `frontend/src/app/app.css`、`frontend/scripts/check-dialog-modal-open-css.mjs`

- [ ] 検査を先に足して失敗を確認する。`appCss` の `.app-header:has(.header-menu-popover, .project-select-list)` が `z-index: 14` を、`src/app/ai-chat-fab.css` の `.ai-chat-fab-root` が `z-index: 13` を持つことを `ruleDeclares` で確かめる。先頭コメントに #372 を足す。
- [ ] `app.css` の `.app-header` の直後に設計書の規則を足し、検査が通ることを確認する。
- [ ] 静的 HTML を修正前と後で撮影して比べる。
- [ ] `npm test`（`app.spec.ts` の `z-index: 5` の検査が通ること）、`npm run build`。
