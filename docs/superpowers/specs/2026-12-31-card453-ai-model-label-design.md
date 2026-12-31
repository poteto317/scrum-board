# 「使うAI」を「AIモデル」にする（#453）設計

## 目的

「AIに聞く」の選択欄の見出し「使うAI」を「AIモデル」にする。

## 仕様

利用者に見える「使うAI」と、コメントの呼び名（空白入りの「使う AI」を含む）を「AIモデル」に置き換える。

- `frontend/src/app/project-ai-chat.html`: 選択欄の見出し。
- `backend/internal/kanban/ai_project_chat_post.go`: 400 の文言「選んだモデルは使えません。使うAIを選び直してください。」を「選んだモデルは使えません。AIモデルを選び直してください。」にする（画面に出る。校正の 400 も同じ定数）。
- `frontend/src/app/project-ai-chat-provider.spec.ts`: 上の文言を使うテスト。
- `frontend/src/app/project-ai-chat-provider-choice.ts`: コメントの呼び名。
- `frontend/src/app/project-ai-chat.ts`: コメント「使う AI の選択」。
- `README.md`: 手順の呼び名（2 か所）。

## 範囲外

- 要素の `name`・CSS のクラス名・API の項目名（`provider`・`model`）は変えない。
- 過去の設計書と実装プラン（`docs/superpowers/`）は書き換えない。

## テスト

- 選択欄の見出しが「AIモデル」であることを Angular のテストで固定する。
- 400 の文言を使う既存のテストは、新しい文言にする。
