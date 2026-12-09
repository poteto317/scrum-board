# Plan: #291 Todo 起票時に適用確認を出さない

設計: `docs/superpowers/specs/2026-12-09-card291-todo-create-skip-apply-confirm-design.md`

## Tasks

- [x] 1. `shouldAutoApplyProposal`: `item_create` のみ true（許可リスト）。`project-ai-proposal-rules.spec.ts` を更新
- [x] 2. `project-ai-chat.spec.ts`: 送信後 `item_create` は auto-apply（confirm なし）。混在で他 kind はしない。Undo 退行なし。履歴 GET はしない
- [x] 3. システムプロンプト + `propose_item_create` ツール説明を「応答直後に Todo 起票・Undo 可／他 propose は手動」に更新。Go テスト固定
- [x] 4. `docs/api.md`: `item_create` のみフロントが応答直後適用する旨を追記
- [x] 5. 検証: frontend 該当 vitest / backend 関連 go test

## 知見反映

- L-1598: kind 許可リスト（`item_create` のみ）
- #272: 他 kind は手動のまま

## 完了条件

設計の受け入れ・テスト方針を満たし、検証が緑。
