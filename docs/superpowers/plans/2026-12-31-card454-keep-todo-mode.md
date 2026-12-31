# Todo の作成後もチェックを保つ 実装プラン（#454）

**Goal:** Todo を作成しても「Todoアイテムの作成」のチェックを保つ。
**設計書:** `docs/superpowers/specs/2026-12-31-card454-keep-todo-mode-design.md`
**検証:** `cd frontend && npm test && npm run build`

## Task 1

- [x] `frontend/src/app/project-ai-chat.spec.ts`: 作成の成功後に `todoToggle(f).checked` が `false` であることを期待する箇所を `true` にする。チェックを入れ直さずに 2 件続けて作れるテストを足す。失敗することを確かめる。
- [x] `frontend/src/app/project-ai-chat.ts`: `createTodo` の成功時の `this.todoMode.set(false)` を消す。
