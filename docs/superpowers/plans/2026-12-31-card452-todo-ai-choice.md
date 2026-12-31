# Todoアイテム作成で使う AI を選べるようにする 実装プラン（#452）

**Goal:** 「Todoアイテムの作成」でも「使うAI」を選び、選んだ AI が下書きを校正する。
**設計書:** `docs/superpowers/specs/2026-12-31-card452-todo-ai-choice-design.md`
**検証:** `cd backend && go test ./...`、`cd frontend && npm test && npm run build`
**知見:** L-1014（失敗時もトークン数を返し記録する）、L-7828（送り先の案内は実際の送信と一致）

## Task 1: `aiformat.FromChatter`

- [x] `backend/internal/aiformat/chatter_formatter.go` と `_test.go`
  - `func FromChatter(c kanban.ProjectChatter) kanban.ItemFormatter`
  - `Format`: `draft` を JSON にし、`c.ChatWithTools(ctx, systemPrompt, []kanban.ChatTurn{{Role: kanban.AIRoleUser, Body: json}}, nil, nil, 1)`。
  - エラーはそのまま返し（`FormatFailure` を満たす）、`in`・`out` もそのまま返す。
  - 出力は前後の空白を除き、全体が ```` ``` ````（`json` の指定も）で囲まれていれば外して、既存の `parse` に渡す。
- [x] テスト: 正常（指示文・下書き・道具なし・1 回を確認）、囲み付き、不正な出力（トークン数が残る）、chatter の失敗（トークン数が残る）。

## Task 2: kanban の選択

- [x] `ai_project_chat_models.go`: `ProjectChatModel` に `Formatter ItemFormatter`。`func (list projectChatModels) canFormat() bool`。`ai_chat_selection_test.go` のキーなしの `ProjectChatModel{provider, name, c}` はキー付きに直す。
- [x] `ai_project_chat_post.go`: `admitProjectChat` のモデル解決（非表示の取得、`withStoredClaude`/`withStoredOpenAI`、`visible`、`choose`）を `resolveChatModel(ctx, userID, provider, name) (handler, ProjectChatModel, visible, error)` 相当に切り出し、チャットと校正で使う。チャットの応答は変えない。
- [x] `refined_handler.go`: proofread は専用の型 `struct{ Draft; Provider *string; Model *string }`（`json:"provider"`・`json:"model"`）で読む。`refined` は `Draft` のまま。検証はチャットの `decodeProjectChatRequest` と同じ規則・文言（共通の関数にする）。指定があるときは、選んだモデルの `Formatter` を使う（無ければ 503「選んだAIは設定されていません。」、非表示・一覧に無い組は 400）。指定が無いときは今と同じ（`h.formatter == nil` で 503）。以降の上限・利用量・混雑の制限は共通。
- [x] `ai_credits_handler.go`: `FormatConfigured = h.formatter != nil || visible.canFormat()`。`ai_chat.go` のコメントも直す。
- [x] テスト（`refined_provider_test.go` など）: provider だけ／両方／どちらも無い、model だけ・知らない provider・空の provider（`"provider":""`）・空の model は 400、非表示は使わない、鍵の無い会社は 503 で別の会社の formatter が呼ばれない、Claude 未設定でも openai 指定は通る、保存した鍵の OpenAI を使える、利用量の記録（provider を指定した校正で formatter がトークン付きのエラーを返すと 502 になり、そのトークン数が記録され、1 日の回数にも数える）、`refined` に provider を付けると 400、`formatConfigured`。

## Task 3: サーバーの組み立て

- [x] `cmd/server/wiring.go`: `openAIChatModels` と `projectChatModels` の各モデルに `Formatter: aiformat.FromChatter(<出力上限 8192 の aichat.New / openaichat.New>)`。
- [x] テスト: 全モデルに `Formatter` が付き、校正の呼び出しの出力上限が 8192（偽の API サーバーで本文の `max_tokens` / `max_output_tokens` を確認）。

## Task 4: 画面

- [x] `api-item.ts`: `proofreadItem(draft: {title; description; provider?: AIProvider; model?: string})`、戻りは `{title; description}`。
- [x] `project-ai-todo.ts`: `createChatTodo`・`createChatTodoWithImages` に任意の `ai?: {provider: AIProvider; model?: string}` を足し、校正の依頼にだけ付ける（`createItem` には渡さない）。
- [x] `project-ai-chat.ts`:
  - `canProofread`: `formatConfigured !== false && chatModels?.length !== 0`。
  - `createTodo`: `aiChoice.provider()` があれば `{provider, model: selected()?.model || undefined}`。
  - `providerNotice`: `todoMode` のときは、`canProofread()` が `false` なら空、そうでなければ `providerNotice(resolved, 'todo')`。
- [x] `project-ai-chat-provider-copy.ts`: `providerNotice(resolved, purpose)` で、todo の OpenAI は「下書きを OpenAI へ送ります。」。
- [x] `project-ai-chat.html`: select の `[disabled]="todoMode() && (!canProofread() || creatingTodo())"`（`canProofread` を protected に）。コメントの「Todo の作成では AI に聞かない」を直す。
- [x] テスト（`project-ai-chat-provider.spec.ts` の `is off while a Todo is created` は、「select は有効」「OpenAI なら校正の送り先を表示」に書き換える）: 選択欄の有効・無効、依頼に `provider`・`model` が付く／付かない（前の版のサーバー）、`chatModels: []` は校正を頼まない、案内の表示。

## Task 5: 文書

- [x] `docs/api.md`・`docs/ai-ops-limits.md`・`README.md`（OpenAI へ「送るもの」も）・`.env.example`（「校正と起票には使いません」）・`SECURITY.md`（OpenAI へ送る内容）。`proofread` は任意の `provider`・`model`（400・503）を受け、`openai` を選ぶと下書きが OpenAI へ送られる。`refined` は Claude のまま。
