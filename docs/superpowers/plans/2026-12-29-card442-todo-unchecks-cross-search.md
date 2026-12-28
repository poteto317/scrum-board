# #442 実装プラン

設計書: `docs/superpowers/specs/2026-12-29-card442-todo-unchecks-cross-search-design.md`

## 気をつける知見

- L-978: テンプレート駆動の入力は `disabled` でも `ngModel` の値が残る。DOM の `checked` と値の両方を確かめる。

## Task 1: Todo を入れたら横断検索を外す

ファイル: `frontend/src/app/project-ai-chat.ts`、`project-ai-chat.html`、`project-ai-chat.spec.ts`

- [x] `project-ai-chat.spec.ts` の `describe('cross-project search')` に失敗するテストを足す。`localStorage` に `CROSS_PROJECT_SEARCH_KEY` = `'1'` を入れて `setup()`。`createTodo` の DOM を `click()` し、`detectChanges()` と `await f.whenStable()` の後、横断検索の DOM の `checked` false・`disabled` true、`c.crossProjectSearch()` false、保存値 `'0'` を確かめる。もう一度 `click()` して、`checked` false のまま `disabled` false。`draft` を入れて送り、`postProjectAIChat` の横断の引数が false であることを確かめる。
- [x] `npx ng test --watch=false --include src/app/project-ai-chat.spec.ts` で、新しいテストが失敗することを見る。
- [x] `project-ai-chat.ts` に `setTodoMode(on: boolean)` を足す（`setCrossProjectSearch` の下）。`this.todoMode.set(on)` の後、`on` なら `this.setCrossProjectSearch(false)`。
- [x] `project-ai-chat.html` の Todo の `(change)` を `setTodoMode(todo.checked)` にする。
- [x] 同じコマンドで全部通ることを見る。

## Task 2: 検証と文書

- [x] `npm test` と `npm run build`（`frontend/`）が通る。
- [x] 本番用にビルドした画面を偽の API で開き、Todo を入れると横断検索のチェックが外れることを確かめる。
- [x] `docs/verification.md` に #442 の節を足す。
