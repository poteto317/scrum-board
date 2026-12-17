# カード 340 設計書: プロジェクト AI チャットの SSE が本番の配線で flush されるようにする

カード: https://scrum-board-ajs5phscdq-an.a.run.app/items/340?project=1

## 問題

`backend/cmd/server/wiring.go` の `withRouteTimeouts` は、`POST /api/projects/{id}/ai-chat` を `http.TimeoutHandler`（`ProjectChatRequestTimeout` = 50 秒）に通す。`TimeoutHandler` のライターは `http.Flusher` を持たず、応答を全部バッファする。そのため `ai_project_chat_sse.go` の `newProjectChatSSE` は `flusher` が `nil` になり、`delta` が 1 つも flush されない。画面には、最大で約 46 秒（モデル最大 4 回＋ツール実行の上限 40 秒、その後の usage 記録と保存）、何も出ず、完了後に `delta` と `done` が一括で届く。#183・#218 の「回答をストリーミング表示する」が本番で効いていない。SSE のテストは `TimeoutHandler` を通さない `NewHandler` 直で、本番の配線を試していない。

## 実装の事実（読んで確かめたこと）

- `withRouteTimeouts` は、経路ごとに 3 つの `TimeoutHandler`（既定 15 秒、添付 60 秒、プロジェクトチャット 50 秒）を持ち、添付の内容の GET とプロジェクトチャットの画像の内容の GET は `TimeoutHandler` を通さず `inner` へ直接渡す。後者の理由は「`TimeoutHandler` は応答を全部メモリに溜める」こと（#188）で、ハンドラーが `ResponseController` で期限を持つ。
- SSE かどうかの判定は `kanban` の非公開関数 `projectChatWantsStream`（`stream=1` のクエリ、または `Accept` に `text/event-stream`）。呼び出しは `ai_project_chat_post.go` の 1 か所と、そのテスト。
- `projectChatContext` は、リクエストの `context` に期限があれば `期限 − projectChatAfterModelReserve`（usage 記録 3 秒＋保存 `createReserve`）と `maxProjectChatDuration`（40 秒）の小さいほうを、チャットの上限にする。期限がなければ 40 秒だけで、後処理の予約を引かない。クライアントが切れてもチャットは止めない（`context.WithoutCancel`）。
- `http.Server` は `WriteTimeout: 60s`、`ReadTimeout: 60s`。nginx は 60 秒待つ。
- `kanban` の `ResponseWriter` のラッパーは `bumpingWriter`（`revision_bump.go`）だけで、`Flush` と `Unwrap` を持つ。本番の配線で `TimeoutHandler` 以外に flush を止めるものは見つかっていない。
- `askProjectChat` は SSE のとき `delta` に `stream.writeDelta` を渡し、実チャッターの `messageCall` は `delta` が error を返すと、すぐモデル呼び出しを打ち切って返す。これまで書き込みは `TimeoutHandler` のバッファに入るだけで失敗しなかったので、この経路は本番で通っていない。
- `withRevisionBump` は最初の最終ステータス（`Flush` や最初の `Write` を含む）の直前と、ハンドラーが戻った後の 2 回 bump する。チャットの POST はこの対象だが、`propose_*` のツールは提案を作るだけで、アイテムを書き換える経路は別（それぞれ自分で bump する）。
- 本番の配線は `main.go` の `buildHandler(repo, os.Getenv)` の戻りをそのまま `http.Server.Handler` に渡すもので、テストが `buildHandler` を通せば本番と同じ外側の連鎖になる。ハンドラー内で SSE の応答にするかを決める箇所は `projectChatWantsStream`（`postProjectAIChat` の 1 か所）だけ。
- 実チャッター（`aichat`）は `ChatWithToolsStreaming` を持ち、Anthropic のストリームから `delta` を出す。

## 決めたこと

1. **SSE の POST は `TimeoutHandler` を通さない。** `withRouteTimeouts` に、`isProjectAIChatPost(r) && kanban.ProjectChatWantsStream(r)` の分岐を足す。位置は、添付と画像アップロードの分岐の後、`isProjectAIChatPost` の分岐の直前（画像アップロードの経路の扱いを変えないため）。判定は `isProjectAIChatStreamPost(r)` として関数にし、単体でテストする。通常（SSE でない）のプロジェクトチャットの POST は、今までどおり 50 秒の `TimeoutHandler` に通す（応答が 1 回で返り、`TimeoutHandler` の 503 が意味を持つ）。
2. **SSE の判定のルールは 1 か所に持つ。** `kanban.projectChatWantsStream` を公開（`ProjectChatWantsStream`）して `wiring.go` から使う。ルールを `wiring.go` に写さない（片方だけ古くなるのを防ぐ）。
3. **期限は context で持つ。** SSE の分岐は、`r.Context()` に `ProjectChatRequestTimeout`（50 秒）の期限を付けたリクエストを `inner` に渡す（`context.WithTimeout` と `r.WithContext`、`defer cancel()`）。`inner` に渡す `ResponseWriter` はそのままで、ラップしない（`Flusher` を失わない）。これで `projectChatContext` は、`TimeoutHandler` のときと同じ計算（`期限 − 後処理の予約`、最大 40 秒）になり、予算が変わらない。`TimeoutHandler` の 503 の本文は SSE では意味がない（最初の flush 後は状態コードを変えられない）ので出さない。最初の書き込みの前の失敗（`hasTime` が偽のときの 502、入力の読み込み失敗、アドミッションの 429・503）は、SSE の要求でも従来どおり JSON の状態コードで返る（`TimeoutHandler` の 503 の本文は付かない）。最初の書き込みの後の失敗は、ハンドラーが既に持つ `error` イベントで返る。
4. **書き込み期限。** `http.Server` の `WriteTimeout`（60 秒）は書き込みを失敗させるだけで、ハンドラーは止めない。ハンドラーを止めるのは、`projectChatContext` の上限（40 秒、または期限 − 予約の小さいほう）と、DB 呼び出しの `r.Context()` の期限。`TimeoutHandler` を外すことで、パニックと詰まったハンドラーの扱いが `net/http` の既定になるが、`kanban` に `recover` する中間層はなく、これまでも `TimeoutHandler` が守っていたのはバッファと 503 だけ。`ResponseController` の追加の期限は足さない。
5. **本番の配線を通すテストを足す（完了条件）。** `buildHandler`（本番と同じ `withRouteTimeouts` と `NewHandler`、実チャッター、Anthropic の偽サーバー）を `httptest.NewServer` で動かし、偽サーバーは、`message_start`・`content_block_start`・最初の `content_block_delta`（テキスト）を送って `Flush` し、テストが解放するまで（`r.Context().Done()` も見て）残りの `content_block_delta`・`content_block_stop`・`message_delta`・`message_stop` を止める（`content_block_start` を省くと実チャッターが `invalid_output` にする）。準備は既存の `TestProjectChatFailingAfterAToolCallStillRecordsUsage` と同じ `projectChatRepo` を流用する。クライアントは読み取りに 5 秒の期限を付け、`TimeoutHandler` のままだとバッファされて期限で失敗する（50 秒ぶら下がらない）ようにする。クライアント側で `event: delta` が **`done` より前に、モデルの応答が終わる前に**届くことを読んで確かめる。同じテストが、`TimeoutHandler` のままだと失敗すること（変異）を確認する。
6. **既存のテストの更新。** `TestWithRouteTimeoutsPicksTheLimitByRoute` に、SSE の POST（`?stream=1`、`Accept: text/event-stream`）も 50 秒の期限が `context` に付くこと、`TimeoutHandler` を通らないことを、`Flush() error` を数える自前の writer を渡し、SSE の POST では `inner` が同じ writer（`Flusher` あり）を受け取り、SSE でない POST では別の writer（`TimeoutHandler` のもの、`Flusher` なし）を受け取ることで確かめる。SSE でない POST は今までどおり。
7. **文書。** `docs/openapi.yaml` の SSE の記述に、時間の上限（最大 50 秒）と、最初の書き込みの前の失敗は JSON の状態コード、後の失敗は `error` イベントで返ることを足す。`docs/verification.md` に確認項目を足す。

8. **書き込み失敗は握りつぶし、チャットは続ける。** flush を有効にしたことで初めて本番に出る退行（切断で質問が保存されない）の防止であり、同じプランに含める。 `projectChatSSE` は、書き込みか `Flush` が一度失敗したら（クライアントが切れた）、それ以降は、`delta`・`done`・`error` のどれも書かず（判定は `writeEvent` の先頭）、`Flush` の失敗は `http.NewResponseController` で検知する（`bumpingWriter` は `Flush()` だけだと内側の error に届かないので `FlushError` を足す）。最初の失敗の後は（最初の失敗で `slog` の警告を 1 回だけ出す）、`writeDelta` は nil を返す。読み取りの遅いクライアントで書き込みが詰まっても、usage 記録と保存は `WithoutCancel` と独自の短い期限で動くので、質問と答えは保存される。これで `delta` の失敗がモデル呼び出しを打ち切らず、質問と答えは保存される（`projectChatContext` の `WithoutCancel` の意図と合う）。テストは、書き込みが失敗する `ResponseWriter` で SSE のチャットを実行し、答えが保存されること（`appended` が 1）を確かめる。
9. **revision の bump。** SSE では最初の bump が最初の `delta` の時点（保存の前）になり、2 回目はハンドラーが戻った後になる。チャットはアイテムを書き換えず、`propose_*` の適用は別の経路が自分で bump するので、ボードの 304 に影響しない。

10. **テストの範囲。** 本番の配線を通すテストは `stream=1` のみ。`Accept: text/event-stream` と `stream=1` は同じ判定関数（`ProjectChatWantsStream`）を通るので、`Accept` 版は経路の単体テスト（6）で確かめる。「`TimeoutHandler` のままだと失敗する」ことの変異確認は 1 回きりで、恒久の保証は配線を通すテストそのものが担う。

## 範囲外

- 実ブラウザ・Cloud Run 上での表示タイミングの確認（カードの「未確認の点」）。nginx やその前段のバッファは別の確認。
- チャットの上限時間そのもの、モデルの呼び出し回数の見直し。
- SSE の再接続・ハートビート。
- 実チャッターが 1 回目の呼び出し（ツールがあるとき）で `delta` を出さないこと。実装中に分かった（`chatWithTools` の `callDelta`）。1 回目で答えが決まる質問は `done` だけで届く。別カードの候補とし、openapi と verification に書く。
