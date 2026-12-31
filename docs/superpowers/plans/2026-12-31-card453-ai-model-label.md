# 「使うAI」を「AIモデル」にする 実装プラン（#453）

**Goal:** 利用者に見える「使うAI」を「AIモデル」にする。
**設計書:** `docs/superpowers/specs/2026-12-31-card453-ai-model-label-design.md`
**検証:** `cd backend && go test ./...`、`cd frontend && npm test && npm run build`

## Task 1: 画面と文言

- [x] `frontend/src/app/project-ai-chat-provider.spec.ts`: 選択欄の `label` の文言が「AIモデル」であるテストを足し、400 の文言を新しくする（先に失敗を確かめるのは見出しのテストだけ。400 の文言のテストは同じ文字列を返して比べるので、実装の前後で通る）。
- [x] `frontend/src/app/project-ai-chat.html`: 見出しを「AIモデル」にする。
- [x] `backend/internal/kanban/ai_project_chat_post.go`: `msgChooseChatModel` を「選んだモデルは使えません。AIモデルを選び直してください。」にする。
- [x] `frontend/src/app/project-ai-chat-provider-choice.ts` と `project-ai-chat.ts`（「使う AI の選択」）のコメントと `README.md` の 2 か所を直す。
- [x] `git grep -E "使う ?AI" -- . ":!docs/superpowers"` で、呼び名が残らないことを確かめる。
