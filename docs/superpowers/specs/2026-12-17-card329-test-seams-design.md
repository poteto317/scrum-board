# テスト用に差し替えるパッケージ変数を Option の仕組みに寄せる（カード #329）

## 目的

`backend/internal/kanban` で、テストが書き換えて `t.Cleanup` で戻しているパッケージ変数を、インスタンスごとの設定（`handler` の Option、`LinkPreviewResolver` のフィールド、`MySQLRepository` のフィールド）に移す。本番の動きは変えない。テストは同じ変数を共有しなくなり、`t.Parallel()` を付けても互いに影響しない。

## 対象

| パッケージ変数 | 使う側 | 移す先 |
| --- | --- | --- |
| `linkPreviewLookupIP`（`link_preview_ssrf.go`） | `ensureLinkPreviewHostPublic`、`dialLinkPreview` | `LinkPreviewResolver` が持つ `lookupIP`。検証と接続の関数は引数で受ける |
| `attachmentSlotWait`（`attachment_slots.go`） | `attachment_handler.go` の content 取得 | `handler.attachmentSlotWait` と `WithAttachmentSlotWait(d)` |
| `attachmentMaxProjectBytes`（`attachment.go`） | `MySQLRepository.CreateAttachment`、テスト用のインメモリ実装（`attachment_memory_test.go`） | `MySQLRepository.MaxProjectAttachmentBytes`（0 以下は既定の 100 MiB）。インメモリ実装（`memoryRepo`）にも同じ名前のフィールド |
| `noteReorderMeasuredSQL`、`noteCompactMeasuredSQL`、`noteBacklogReorderMeasuredSQL` | フックを呼ぶ箇所: `ReorderItems`、`execCardReorderBatch`、`lockCardsInColumns`、`ReorderBacklog`、`lockBacklogPositions` の呼び出し元、`execBacklogReorderBatch`、`compactColumnPositions`、`execCompactPositionBatch` | `MySQLRepository.Measure`（`SQLMeasure`、3 つのフック。零値は何もしない）。メソッドはそのまま使い、自由関数は呼び出し元が `func()` を引数で渡す |
| `time.Now()`（handler 層の 7 ファイル 13 か所: `auth_handler.go`・`auth_middleware.go`・`sessions_handler.go`・`users_handler.go`・`attachment_handler.go`・`roadmap_export_handler.go`・`ai_project_chat_image_handler.go`） | handler のメソッド | `handler.clock`（`func() time.Time`、既定は `time.Now`）と `WithClock(f)`。`h.now()` で呼ぶ |

## 決めたこと

- `NewHandler` が既定値を初期値として置き（`attachmentSlotWait: 3*time.Second`、`clock: time.Now`）、Option は渡された値をそのまま設定する。`WithAttachmentSlotWait(0 以下)` は、既存の `withAttachmentSlot` の意味どおり「待たずに 503」になる（`WithAttachmentConcurrency` のように既定へ戻さない。テストで使う値が 0 以下になる場面がなく、既存の意味を保つため）。`WithClock(nil)` は無視する。
- 呼び出し側のコード（`cmd/server` の `MySQLRepository{DB: db}`、`NewHandler(repo, opts...)`）は変えない。追加するのは省略できる Option と、零値が本番の設定になるフィールドだけ。
- `linkPreviewLookupIP` は、`ipLookupFunc` 型を導入し、`NewLinkPreviewResolver()` が `net.DefaultResolver.LookupIP` を渡す。`newLinkPreviewResolverWithClient`、`newLinkPreviewHTTPClientWithTransport`、`validateLinkPreviewURL`、`validateLinkPreviewURLContext` は検索関数を引数に取る。リダイレクトの検査（`CheckRedirect`）と接続（`DialContext`）は、同じ検索関数を閉じ込める。
- `MySQLRepository` は値で渡されコピーされる（`board_revision.go` の注記）。`Measure` もフィールドとしてコピーされ、各テストが自分のコピーにだけ設定する。`compactColumnPositions` と `execCompactPositionBatch` は、フックを引数で受ける。
- フックの呼び出し回数は、移行の前後で同じ（計測のテストが固定している）。
- `card_order_observe.go` と `position_update_observe.go` は、1 つの `sql_measure.go`（型とフックの呼び出し）にまとめる。
- テストは、書き換えていた箇所を新しい Option やフィールドの指定に置き換え、`t.Parallel()` を付ける。付けた全テストを `-race` で実行する。
- 計測のテスト（MySQL が要るもの）は、`KANBAN_TEST_DSN` を指定して実行する。

## 範囲外

- 時刻のうち、リポジトリ層と起動後のバックグラウンド処理の `time.Now()`（19 ファイル 26 か所。非テストの全体は 26 ファイル 39 か所で、うち handler 層の 7 ファイル 13 か所だけを対象にする）。リポジトリのメソッドは時刻を `UserBySessionID(ctx, id, now)` のように引数で受けるものが多く、残りは層をまたぐ変更になるため、カードの要件のうち「handler に clock を持たせる」までをこのカードで行い、それより下の層は別カードにする。
- 同じ型の別の変数 `sprintBatchSize`（`sprint.go`）と `sprintWeeklyNow`（`sprint_dates.go`）。呼び出しが `sprint.go` の多くの関数に広がり、このカードの対象とは変更理由が別。別カードにする。
- 本番の動き、API、SQL の変更。

## テスト

- 既存のテストが同じ結果で通る（書き換え先だけが変わる）。
- 並列にできるのは、`mysqlTestDB` で共有の DB を作り直さず、時間の待ちにも頼らないテスト（リンクプレビューの検索関数、添付の容量上限、`WithClock` のテスト）。これらに `t.Parallel()` を付け、`-race` で通す。元のやり方（変数の書き換え）では並列にすると競合することは、実装前に 1 つのテストへ `t.Parallel()` を付けて `-race` で失敗させて確かめる。
- 並列にしないもの: SQL 計測の 3 つのテスト（共有の DB のテーブルを `DROP` して作り直すため。書き換えは消えるが、並列は別の話）と、`time.Sleep` の待ちに頼る添付の待ち時間の 2 つのテスト。
- 既定の値の確認: `NewHandler` の `attachmentSlotWait` が 3 秒、`MaxProjectAttachmentBytes` の零値が 100 MiB（インメモリと MySQL の両方の容量上限のテスト）、`Measure` の零値が何もしない、`clock` の既定が `time.Now`。
- Option やフィールドの指定が各処理に効いていること（無視すると該当のテストが失敗する）を、変異で確かめる。
- 計測のテスト（MySQL が要るもの）と MySQL の容量上限のテストは、`KANBAN_TEST_DSN` を指定して実行する。
