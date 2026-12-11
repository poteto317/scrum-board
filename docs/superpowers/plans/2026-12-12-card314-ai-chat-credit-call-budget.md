# カード #314 実装プラン: AI チャットの呼び出し回数を、上限の残りに合わせて絞る

設計書: docs/superpowers/specs/2026-12-12-card314-ai-chat-credit-call-budget-design.md

**Goal:** 受付時に読んだ利用量と 1 回の呼び出しの見積もりから、プロジェクトのチャットのモデル呼び出し回数を 1〜4 回に絞る。文書を実装に合わせる。

**検証コマンド:** `cd backend && gofmt -l <変更したファイル> && go vet ./internal/kanban && go test ./internal/kanban -count=1`

すべてのテストは `backend/internal/kanban` に置く。TDD: 各タスクでテストを先に書き、落ちることを確かめてから実装する。

## タスク 1: 予算の純粋な関数

- [ ] `ai_project_chat_budget_test.go`（新規）に `TestProjectChatModelCallBudget` を書く（`t.Run` の表）。`c` = 1 回分の見積もり（例 1000）。
  - 上限 nil → 4
  - 残り = `k×c` ちょうど（k = 1, 2, 4, 5）→ 1, 2, 4, 4
  - 残り = `k×c − 1`（k = 1, 2, 4, 5）→ 1, 1, 3, 4
  - 残り = 1 → 1
  - 残り = 0（used = limit）→ 1（防御）
  - 残り < 0（used > limit）→ 1（防御）
  - `perCallTokens` ≤ 0 → 防御として 1（呼び出し元は 1 以上を渡す）
- [ ] `ai_project_chat_budget.go`（新規）に実装する。

  ```go
  // projectChatModelCallBudget returns how many model calls a chat accepted with usage u may make,
  // given an estimate of one call's tokens. It is between 1 and maxProjectChatModelCalls.
  func projectChatModelCallBudget(u AIUsage, perCallTokens int64) int
  ```
  上限が nil なら `maxProjectChatModelCalls`。`remaining := *u.LimitTokens - u.UsedTokens()`。`perCallTokens <= 0` または `remaining < perCallTokens` なら 1。そうでなければ `remaining / perCallTokens` を `maxProjectChatModelCalls` で頭打ちにする。
- [ ] 1 回分の見積もりの関数も同じファイルに置く。

  ```go
  // projectChatCallEstimate is a lower bound of one model call's tokens: the estimated input
  // plus the most output one call may produce.
  func projectChatCallEstimate(system string, turns []ChatTurn, maxOutputTokens int64) int64
  ```
  `in, _ := EstimateAIUsageTokens(AIChatEstimateInput(system, turns))` を使い、`in + maxOutputTokens` を返す。テスト 1 行（入力 8 文字 + 出力 100 → 102）。

## タスク 2: 最大出力をハンドラーに持たせる

- [ ] `handler.go` の `handler` に `chatMaxOutputTokens int64` を足す。`NewHandler` の初期値は `int64(DefaultAIChatMaxOutputTokens)`。
- [ ] `WithAILimits` で `l.ChatMaxOutputTokens >= 1` のときだけ `h.chatMaxOutputTokens = int64(l.ChatMaxOutputTokens)`。コメントを「チャットのクライアント（aichat.New）に渡すほか、ハンドラーはチャットの呼び出し回数の見積もりに使う」に直す。
- [ ] テストはタスク 4 のハンドラーのテスト（上書きで予算が減る）で固定する。

## タスク 3: 受付で利用量を残す

- [ ] `ai_credits_handler.go` に `aiUsageUnlessCreditLimitReached(w, r, writeErr) (AIUsage, bool)` を追加する（`ok` が false なら応答済み）。`rejectIfAICreditLimitReached` は `_, ok := ...; return !ok` にする。ほかの呼び出し元は変えない。
- [ ] `ai_project_chat_post.go` の `projectChatAdmission` に `usage AIUsage` を足し、`admitProjectChat` は新しい関数を使って `a.usage` に入れる（`a` を作る前に読むので、読んだ値を変数に持ち、`a` の生成時に入れる）。
- [ ] 既存の上限のテスト（429 `ai_credit_limit`、回数制限より先）が通ること。

## タスク 4: 予算を呼び出しに渡す

- [ ] `askProjectChat` の末尾（`in` の後）に `maxModelCalls int` の引数を足し、3 か所の `maxProjectChatModelCalls` を置き換える。
- [ ] 呼び出し元（`postProjectAIChat`）で、`in` を組み立てたあと `budget := projectChatModelCallBudget(admission.usage, projectChatCallEstimate(in.system, in.turns, h.chatMaxOutputTokens))` を計算して渡す。
- [ ] ハンドラーのテスト（`ai_project_chat_budget_test.go`）:
  - `TestProjectChatCallsOnceWhenCreditNearlyUsed`: 上限 = 使用量 + 100（1 回分未満）。JSON の経路で `fakeProjectChatter.maxCalls[0] == 1`。
  - 同じ条件で SSE: 既存テストと同じく `request(h, http.MethodPost, projectChatPath(1)+"?stream=1", body)` で送り、200 と `event: done` を確かめてから `maxCalls[0] == 1`（ストリーマーを実装する `fakeProjectChatter`）。
  - 同じ条件で SSE、ストリーマーを実装しない偽物 → 1。偽物は `Chat` と `ChatWithTools` だけを持つ型 `nonStreamingProjectChatter{inner *fakeProjectChatter}` で、`*fakeProjectChatter` は埋め込まず名前付きのフィールドで持って委譲する（埋め込むと `ChatWithToolsStreaming` が昇格してストリーマー扱いになる）。
  - 上限 nil → 4（既存の挙動）。
  - `TestProjectChatBudgetUsesConfiguredMaxOutput`: 残りを固定値 10000 にする。既定（4096）では `10000 / (E+4096)` = 2（入力の見積もり `E` が 904 以下なら成り立つ）、16000 では `10000 < E+16000` なので 1。
    - 既定のハンドラーと `WithAILimits(AILimits{ChatMaxOutputTokens: 16000})`（ほかのフィールドは省略。1 未満は上書きされない）のハンドラーを、別々の `fresh()` で作る。
    - どちらも `AddAIUsage` で使用量（例 500）を入れ、上限 `lim := int64(10500); repo.SetAICreditLimit(ctx, &lim)` を入れてから（使用量は `repo.AddAIUsage(ctx, 1, 500, 0)`） 1 回だけ投稿する（`{"message":"q"}`）。
    - 偽物が受け取った `system`/`turns` から `E := projectChatCallEstimate(…, 4096) - 4096` を求め、`2*(E+4096) <= 10000 && 10000 < 3*(E+4096)` を `t.Fatalf` で前提として確かめる。
    - 3 つ目の場合として `WithAILimits(AILimits{})`（0 は上書きしない）のハンドラーも作る。
    - 期待: 既定は `maxCalls[0] == 2`、上書きは `maxCalls[0] == 1`、`AILimits{}` は 2。
  - 使用量はテストの `memoryRepo.AddAIUsage` で入れ、上限は `SetAICreditLimit` で入れる。
- [ ] 修正前（`maxProjectChatModelCalls` を渡したまま）で、JSON・SSE・ストリーマー無しの SSE の 3 本が、どれも `maxCalls=4` で落ちることを確かめる。
- [ ] `WithAILimits` の上書きの行を外すと、`TestProjectChatBudgetUsesConfiguredMaxOutput` が落ちる（上書き後も 2 になる）ことを確かめる（タスク 2 の上書きはこのテストの後に入れてもよい）。
- [ ] `WithAILimits` の `>= 1` の判定を外して常に代入すると、`AILimits{}` の場合が落ちることを確かめる。
- [ ] `admitProjectChat` で `a.usage` を入れないと、JSON の経路のテストが落ちることを確かめる。
- [ ] 定数 `maxProjectChatModelCalls` のコメントを「最大の回数（上限の残りで減る）」に直す。

## タスク 5: 文書

- [ ] `docs/ai-ops-limits.md`: 「トークンは、1 メッセージの全呼び出しの合計が…」の項に、「カードの目的（4 回分を使い切ってから計上される問題）は抑えるが、上限ちょうどで止めるものではない」の一文と、見積もりが小さく出る 3 つの理由（画像とツールの定義を数えない、日本語では文字数/4 が小さい、2 回目以降の増分が累積する）、呼び出し回数の絞り方（残り ÷ 1 回分の見積もり、1〜4 回）、残りが 1 回分未満ならツール（提案を含む）を使わずに 1 回で答えること、残る超過（見積もりは下限で誤差と増分の累積が残る、予算 1 の 1 回分、同時の受付はインスタンスごとに 4 件でインスタンス数に依存）を書く。同じ `docs/ai-ops-limits.md` の提案の節（「提案のツールは、上の…（モデル 4 回、…）の中で動く」の項）に、残りが少ないときは回数が減り、提案が出ないことがあると書き足す。
- [ ] `docs/openapi.yaml` のチャットの説明「モデルの呼び出しは 1 メッセージにつき最大 4 回。」に、「トークン上限の残りが少ないときは減る（1 回分未満ならツールを使わずに 1 回で答える）」を足す。ツールを使わないときは提案が出ないことも書く。

## タスク 6: 検証

- [ ] 検証コマンドと `go test ./... -count=1` を通す。

## 気をつける知見

- L-060（配線漏れをテストが検出しない）: 3 か所の呼び出しと `WithAILimits` の上書きをテストで固定する（タスク 4）。
- L-1983 / L-862（並行更新）: 計上は 1 文の加算なので取りこぼしは無い。同時の受付は範囲外として文書に書く。
