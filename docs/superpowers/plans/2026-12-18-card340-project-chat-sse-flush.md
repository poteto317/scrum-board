# カード 340 実装プラン: プロジェクト AI チャットの SSE を TimeoutHandler から外す

設計書: `docs/superpowers/specs/2026-12-18-card340-project-chat-sse-flush-design.md`。気をつける知見: 本番の配線を通すテスト（直接ハンドラーを呼ぶテストだけでは、ラッパーが ResponseWriter を差し替える問題を見逃す）、判定のルールを 1 か所に持つ、ストリームのテストは「届く順序」を読む（終わってから全部を読まない）、`context` の期限と後処理の予約、書き込み失敗の扱い。

検証: `cd backend && go vet ./... && go test ./...`（MySQL のテストは `KANBAN_TEST_DSN='scrum:scrum_dev@tcp(127.0.0.1:3399)/scrumboard_numbering_test?parseTime=true'` と `-p 1`）。

コミットは 3 つに分ける。赤の確認はコミットせず作業ツリーで行う。
- (a) `kanban` の変更とそのテスト（`projectChatSSE` の書き込み失敗、`ProjectChatWantsStream` の公開、`bumpingWriter.FlushError`）。flush を有効にする前に、書き込み失敗でも質問が保存される修正が入っている順序にする（履歴のどの時点でも本番に退行を出さない）。
- (b) `wiring.go` の SSE の分岐、配線テスト、ルート表。
- (c) 文書（`openapi.yaml`、`verification.md`、設計書・プラン）。

## Task 0: ベースライン

- [ ] 前提: `docker ps --filter name=scrum-queue-mysql` で MySQL（127.0.0.1:3399）が動いていること（動いていなければ起動してから）。`cd backend && go test ./... -p 1` を DSN を付けて実行し、`--- FAIL` の名前の一覧を `base` として控える。

## Task 1: kanban の変更（コミット a）

- [ ] 先に失敗するテストを足し、変更前に赤を確認する。
  - `kanban` に、書き込みが失敗する `ResponseWriter` で SSE のチャットを実行し、答えが保存される（`appended` が 1）ことのテスト。chatter は、`delta` が error を返したらすぐ return する fake streamer（実チャッターの `messageCall` と同じ振る舞い。`aichat` は循環で import できない）にする。変更前は `appended` が 0 で赤になる。
  - `projectChatSSE` の単体テスト: 最初の失敗の後は、`delta`・`done`・`error` のどれでも書き込みの回数が増えず nil を返し、`slog` の警告は 1 回だけ（ログは既存のテストの方法で捕まえる）。`httptest.ResponseRecorder`（`Flush()` のみ）では `Flush` は nil になる。
  - `bumpingWriter` のテスト（`revision_bump_test.go`）: 内側の writer の `FlushError` の error が `http.NewResponseController` 越しに届く。
- [ ] 実装する。
  - `ai_project_chat_sse.go`: `projectChatWantsStream` を `ProjectChatWantsStream` に改名（公開、コメントを足す）し、`ai_project_chat_post.go` と `ai_project_chat_sse_test.go` の呼び出しを更新する。`projectChatSSE` に `broken` を持たせ、判定を `writeEvent` の先頭に置く（`broken` なら全イベントで書かず nil を返す）。`Flush` は `http.NewResponseController(w).Flush()` の error を見て（`http.ErrNotSupported` は失敗扱いにしない）、`flusher` フィールドと `w.(http.Flusher)` は廃止する。書き込みか `Flush` が失敗したら `broken` にし、最初の 1 回だけ `slog` の警告を出す。
  - `revision_bump.go`: `bumpingWriter` に `FlushError() error` を足す。`settle` の後、`http.NewResponseController(b.ResponseWriter).Flush()` の結果を返す（`ErrNotSupported` は nil）。既存の `Flush()` はそれを呼んで error を捨てる。`http.ResponseController.Flush` は `FlushError`、`Flusher`、`Unwrap` の順に探すので、`Flush()` だけでは内側の error に届かない。
- [ ] `go vet ./... && go test ./... -p 1`（DSN）が通り、失敗の一覧が `base` と同じ。

## Task 2: 配線の変更（コミット b）

- [ ] 先に配線テストを足して赤を確認する（`go test ./cmd/server -run TestProjectChatStreamReachesTheClientBeforeTheModelFinishes`）。
  - `TestProjectChatStreamReachesTheClientBeforeTheModelFinishes`: 偽の Anthropic サーバー（`httptest.NewServer`）は `text/event-stream` で `message_start`・`content_block_start`・最初の `content_block_delta`（テキスト）を送って `Flush` し、テストが門（チャネル）を閉じるまで（`r.Context().Done()` も見て）待ってから、残りの `content_block_delta`・`content_block_stop`・`message_delta`・`message_stop` を送る。`buildHandler(repo, getenv, option.WithBaseURL(fake.URL))` を `httptest.NewServer` で包み、`POST /api/projects/1/ai-chat?stream=1`（Cookie は `kanban.HandlerTestSessionID`、`projectChatRepo`。準備は `TestProjectChatFailingAfterAToolCallStillRecordsUsage` と同じ）を送り、本文を行ごとに読み、`event: delta` を読んだ時点で、偽サーバーを解放していない（`done` がまだ来ていない）ことを確かめてから門を閉じる。そのあと `event: done` が来る。読み取りには 5 秒の期限を付け、バッファされたままのときは期限で失敗にする。門は `sync.Once` で閉じる `defer` を、偽サーバーと配線のサーバーの 2 つの `Close` の `defer` より後に登録して（後に登録したものが先に実行される）、`Close` の前に必ず閉じる。
  - 存在しないプロジェクトへの `POST /api/projects/999/ai-chat?stream=1` が `buildHandler` 経由で 404 の JSON になるテスト（最初の書き込みの前の失敗は JSON）。
- [ ] `wiring.go` の `withRouteTimeouts`: `isProjectAIChatStreamPost(r)`（`isProjectAIChatPost(r) && kanban.ProjectChatWantsStream(r)`）の分岐を、添付と画像アップロードの分岐の後、`isProjectAIChatPost` の分岐の直前に足す。中身は `context.WithTimeout(r.Context(), kanban.ProjectChatRequestTimeout)` を付けたリクエストを、`w` をラップせずそのまま `inner` に渡し、`defer cancel()`。関数のコメントに、SSE が `TimeoutHandler` を通らない理由（バッファして `Flush` を止める、#340）と、期限を `context` で持つ理由を書く。
- [ ] `wiring_test.go` の単体テスト（分岐の関数ができてから足す）:
  - `TestWithRouteTimeoutsPicksTheLimitByRoute` に、SSE の POST（`?stream=1`、`Accept: text/event-stream`）で約 50 秒、`POST /api/projects/1/ai-chat-images?stream=1` が 60 秒、`POST /api/items/by-number/1/ai-chat?stream=1` が 15 秒、`GET /api/projects/1/ai-chat?stream=1` が 15 秒。
  - `isProjectAIChatStreamPost` の単体テスト（`stream=1`、`Accept`、SSE でない POST、他の経路の `stream=1`）。
  - `TestWithRouteTimeoutsDoesNotBufferTheProjectChatStream`: `Flush() error` を数える自前の writer を `withRouteTimeouts` に渡し、SSE の POST では `inner` が受け取る writer がそれと同一で `http.Flusher` を持つこと、SSE でない POST では同一でなく（`TimeoutHandler` の writer）`Flusher` を持たないことを確かめる。
- [ ] `go vet ./... && go test ./... -p 1`（DSN）が通り、失敗の一覧が `base` と同じ。

設計書の決めたこと 9（revision の bump）は理由の説明で、実装のタスクはない。

## Task 3: 文書（コミット c）

- [ ] `docs/openapi.yaml` の `POST /api/projects/{id}/ai-chat` の SSE の記述に、最大 50 秒の上限と、最初の書き込みの前の失敗は JSON の状態コード、後の失敗は `error` イベントで返ることを足す。
- [ ] `docs/verification.md` に、確認項目（本番の配線を通して `delta` が `done` より前に届くこと、通常の POST は今までどおり 50 秒の `TimeoutHandler`、書き込み失敗でも答えが保存されること、実ブラウザ・Cloud Run での表示は未確認）を足す。

## Task 4: 検証と変異

- [ ] 変異で、新しいテストが落ちることを確かめる（確かめたら戻す）: SSE の分岐の削除（`TimeoutHandler` のまま）、分岐から期限の付与を外す、判定を `stream=1` だけにする、SSE の分岐を画像アップロードの分岐より前に置く、`broken` の判定を外す、`FlushError` を足さない。
- [ ] `go vet ./...`、`gofmt -l` で自分のファイルが出ないこと、全体の失敗の一覧が `base` と同じであること。
