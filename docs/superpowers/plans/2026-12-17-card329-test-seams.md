# テスト用の差し替えを Option に寄せる 実装プラン（カード #329）

**目的:** テストが書き換えるパッケージ変数を、インスタンスごとの設定に移す。本番の動きは変えない。

**設計:** `docs/superpowers/specs/2026-12-17-card329-test-seams-design.md`

**注意する知見:** L-060（省略できる指定と既定値のせいで配線漏れを検出できない。配線の対応表と変異で確かめる）、L-1084（SQL 計測のフック）、L-7792（比較の組を実行して確かめる）。

作業ディレクトリは `backend`。検証は `go vet ./... && go test ./...`、MySQL が要るテストは `KANBAN_TEST_DSN='scrum:scrum_dev@tcp(127.0.0.1:3399)/scrumboard_numbering_test?parseTime=true'` を付けて実行する。各タスクの最後に、そのタスクの範囲の変異を 1 つ以上入れてテストが失敗することを確かめ、戻す。コミットはシームごとに分ける。

## タスク 0: 元のやり方が並列にできないことを確かめる（RED）

- [ ] `link_preview_ssrf_test.go` の `linkPreviewLookupIP` を書き換える 3 つのテストに、一時的に `t.Parallel()` を付け、`go test -race -count=1 -run 'TestValidateLinkPreviewURL' ./internal/kanban/` が `DATA RACE` で失敗することを確かめ、戻す。結果を PR 本文に書く。

## タスク 1: 検索関数（`linkPreviewLookupIP`）

- [ ] `link_preview_ssrf.go`: `type ipLookupFunc func(ctx context.Context, network, host string) ([]net.IP, error)` を足し、`var linkPreviewLookupIP` を消す。`ensureLinkPreviewHostPublic(ctx, lookup, u)`、`validateLinkPreviewURLContext(ctx, lookup, raw)`、`validateLinkPreviewURL(lookup, raw)`、`dialLinkPreview(lookup) func(ctx, network, addr string) (net.Conn, error)`、`newLinkPreviewHTTPClientWithTransport(lookup, rt)`、`newLinkPreviewHTTPClient(lookup)` にし、`CheckRedirect` と `DialContext` が同じ `lookup` を使う。
- [ ] `link_preview.go`: `LinkPreviewResolver` に `lookupIP ipLookupFunc` を足す。`NewLinkPreviewResolver()` は `net.DefaultResolver.LookupIP` を渡す。`newLinkPreviewResolverWithClient(c, lookup)`（`c == nil` のときは `newLinkPreviewHTTPClient(lookup)`）。`Resolve` は `r.lookupIP` を使う。
- [ ] テスト: `withPublicDNS(t)` を、`publicLookup`（`93.184.216.34` を返す `ipLookupFunc`）に置き換える。`link_preview_ssrf_test.go`・`link_preview_test.go`・`link_preview_handler_test.go` は、書き換えを消して `lookup` を渡す。`t.Parallel()` を付ける。
- [ ] 新しいテスト（経路ごと）: 注入した関数の呼び出しを数え、(a) `validateLinkPreviewURL`、(b) `CheckRedirect`（リダイレクト先のホストが注入した関数で拒否される）、(c) `dialLinkPreview`（私設 IP を返す関数で接続が拒否される）が、それぞれ注入した関数を呼ぶことを確かめる。`NewLinkPreviewResolver()` の `lookupIP` が nil でないこと。
- [ ] 変異: `CheckRedirect` と `dialLinkPreview` のそれぞれで、`lookup` を `net.DefaultResolver.LookupIP` に戻してテストが失敗することを確かめる。
- [ ] コミット: `refactor(kanban): リンクプレビューの名前解決をリゾルバごとの設定にする`

## タスク 2: 添付の待ち時間（`attachmentSlotWait`）

- [ ] `attachment_slots.go`: `var attachmentSlotWait` を消し、`const attachmentContentSlotWait = 3 * time.Second` にする。`handler` に `attachmentSlotWait time.Duration` を足し、`NewHandler` の初期値を `attachmentContentSlotWait` にする。`WithAttachmentSlotWait(d)` は渡された値をそのまま設定する。`attachment_handler.go` は `h.attachmentSlotWait` を使う。
- [ ] テスト: `attachment_handler_test.go` の 2 つのテストは書き換えを消し、`WithAttachmentSlotWait(...)` を渡す（`time.Sleep` に頼るので `t.Parallel()` は付けない）。既定の確認: `NewHandler` の既定は 3 秒（テスト内で `handler` を直接作って確かめるか、`WithAttachmentSlotWait` を渡さない場合に待ち切って 503 になるまでの時間が 3 秒に近いことは測らず、`NewHandler` が組み立てた値をテスト用の取り出しで確認する。取り出しが要る場合は `NewHandler` を分けず、`handler` の組み立てを `newHandler(repo, opts...) handler` に切り出して `NewHandler` がそれを使う形にする）。
- [ ] 変異: Option を無視（値を設定しない）して、短い待ちのテストが失敗することを確かめる。
- [ ] コミット: `refactor(kanban): 添付の待ち時間を handler の Option にする`

## タスク 3: 添付の容量上限（`attachmentMaxProjectBytes`）

- [ ] `attachment.go`: `var attachmentMaxProjectBytes` を消し、`const defaultMaxProjectAttachmentBytes int64 = 100 << 20` と、`func (r MySQLRepository) maxProjectBytes() int64`（`r.maxProjectAttachmentBytes > 0` ならそれ、なければ既定）にする。`MySQLRepository` に `maxProjectAttachmentBytes int64` を足す（`repository.go`）。`CreateAttachment` は `r.maxProjectBytes()` を使う。
- [ ] テスト: `handler_test.go` の `memoryRepo` に同じ名前のフィールドを足し、`attachment_memory_test.go` は `m.maxProjectBytes()` 相当（0 以下は既定）を使う。`TestAttachmentProjectQuota` は `repo.maxProjectAttachmentBytes = 100` を設定し、`t.Parallel()` を付ける。MySQL 側の上限のテストを足す（`mysql_test.go` の流儀で、`r.maxProjectAttachmentBytes` を小さくして 2 つ目の添付が `ErrAttachmentQuota` になる）。零値が 100 MiB になること。
- [ ] 変異: `CreateAttachment` で既定値を常に使うようにして、MySQL 側のテストが失敗することを確かめる（`KANBAN_TEST_DSN` を指定）。
- [ ] コミット: `refactor(kanban): 添付の容量上限をリポジトリごとの設定にする`

## タスク 4: SQL 計測のフック

- [ ] `card_order_observe.go`: `type SQLMeasure struct{ Reorder, Compact, Backlog func() }` と、nil を許す 3 つのメソッド（`func (m SQLMeasure) reorder()` など）にする。3 つの `var note…` と `count…MeasuredSQL` を消す。`MySQLRepository` に `measure SQLMeasure` を足す。
- [ ] 呼び出し元: `card_order.go` の `ReorderItems`（メソッド内の 2 か所は `r.measure.reorder()`）、`execCardReorderBatch` と `lockCardsInColumns` は末尾に `measure func()` 引数を足し、`measure != nil` のときに呼ぶ。`backlog.go` の `ReorderBacklog` は `r.measure.backlog()`、`execBacklogReorderBatch` は引数で受ける。`card_position.go` の `compactColumnPositions` と `execCompactPositionBatch` は引数で受け、`repository.go:556` の呼び出し元は `r.measure.compact` を渡す。
- [ ] テスト: 3 つの計測テストは、`r.measure = SQLMeasure{Reorder: func() { n++ }}` のように自分のコピーに設定する。`position_update_observe.go` は消す。零値のとき（フックが nil）に呼び出しが落ちないこと。
- [ ] 変異: 8 つの呼び出し元のうち、1 つずつフックの呼び出しを消して、計測テストが失敗することを確かめる（代表で 3 つ。全部は行わず、各ファイル 1 つ）。
- [ ] コミット: `refactor(kanban): SQL 計測のフックをリポジトリごとの設定にする`

## タスク 5: handler の時計

- [ ] `handler.go`: `clock func() time.Time` を足し、`NewHandler` の初期値は `time.Now`。`WithClock(f)` は `f != nil` のときだけ設定する。`func (h handler) now() time.Time { return h.clock() }`。
- [ ] 対象の洗い出し: `awk` で `func (h handler)` 内の `time.Now()` を数える（設計書の対象。`attachment_handler.go` の `deadline` と `ai_rate_limit.go`・`password_max_age.go` のうち実時間や表示用のものは設計書の線引きに従い、対象外にする理由は PR 本文に書く）。対象を `h.now()` に置き換える。
- [ ] テスト: 固定時計と進めた時計で、(a) セッションの期限（`UserBySessionID` が期限切れで 401）、(b) `sessions_handler.go` の掃除に渡す時刻、(c) ロードマップのエクスポートのファイル名、(d) `ai_project_chat_post.go` の時刻、が変わることを確かめる。`t.Parallel()` を付ける。既定が `time.Now` であること。
- [ ] 変異: `auth_middleware.go` と `scheduler_job_auth.go` のそれぞれで `h.now()` を `time.Now()` に戻して、テストが失敗することを確かめる。
- [ ] コミット: `refactor(kanban): handler が時計を持つようにする`

## タスク 6: 全体の検証

- [ ] `go vet ./... && go test ./...`（`KANBAN_TEST_DSN` あり・なしの両方）。`go test -race -count=1 ./internal/kanban/ -run '<並列にしたテスト>'`。
- [ ] テストから消えたことの確認: `grep -rn "linkPreviewLookupIP\|attachmentSlotWait = \|attachmentMaxProjectBytes\|noteReorderMeasuredSQL\|noteCompactMeasuredSQL\|noteBacklogReorderMeasuredSQL" backend` が 0 件。
- [ ] README や設計の文書に変数名の記述があれば直す（`grep` で確認）。
