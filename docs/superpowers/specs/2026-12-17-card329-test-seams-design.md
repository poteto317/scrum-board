# テスト用に差し替えるパッケージ変数を Option の仕組みに寄せる（カード #329）

## 目的

`backend/internal/kanban` で、テストが書き換えて `t.Cleanup` で戻しているパッケージ変数を、インスタンスごとの設定（`handler` の Option、`LinkPreviewResolver` のフィールド、`MySQLRepository` のフィールド）に移す。本番の動きは変えない。テストは同じ変数を共有しなくなり、`t.Parallel()` を付けても互いに影響しない。

## 対象

| パッケージ変数 | 使う側 | 移す先 |
| --- | --- | --- |
| `linkPreviewLookupIP`（`link_preview_ssrf.go`） | `ensureLinkPreviewHostPublic`、`dialLinkPreview` | `LinkPreviewResolver` が持つ `lookupIP`。検証と接続の関数は引数で受ける |
| `attachmentSlotWait`（`attachment_slots.go`） | `attachment_handler.go` の content 取得 | `handler.attachmentSlotWait` と `WithAttachmentSlotWait(d)` |
| `attachmentMaxProjectBytes`（`attachment.go`） | `MySQLRepository.CreateAttachment`、テスト用のインメモリ実装（`attachment_memory_test.go`） | `MySQLRepository.maxProjectAttachmentBytes`（0 以下は既定の 100 MiB）。インメモリ実装（`memoryRepo`）にも同じ名前のフィールド |
| `noteReorderMeasuredSQL`、`noteCompactMeasuredSQL`、`noteBacklogReorderMeasuredSQL` | フックを呼ぶ箇所: `ReorderItems`、`execCardReorderBatch`、`lockCardsInColumns`、`ReorderBacklog`、`lockBacklogPositions` の呼び出し元、`execBacklogReorderBatch`、`compactColumnPositions`、`execCompactPositionBatch` | `MySQLRepository.measure`（`sqlMeasure`、3 つのフック。零値は何もしない）。メソッドはそのまま使い、自由関数は呼び出し元が `func()` を引数で渡す |
| `time.Now()`（レシーバが `handler` のメソッド内の 17 か所。`auth_handler.go` 3、`auth_middleware.go` 5、`password_max_age.go` 2、`ai_project_chat_image_handler.go`・`ai_project_chat_post.go`・`ai_rate_limit.go`・`roadmap_export_handler.go`・`scheduler_job_auth.go`・`sessions_handler.go`・`users_handler.go` 各 1。実装前に `func (h handler)` 内を数え直して一致を確かめる） | handler のメソッド | `handler.clock`（`func() time.Time`）と `WithClock(f)`。`h.now()` は `clock` が nil のとき `time.Now()` を返す。除外は I/O や context の期限だけ（`attachment_handler.go` の `deadline`。固定時計で期限がずれて動きが変わるため）。`ai_project_chat_image_repo.go:49` などリポジトリ層は範囲外 |

## 決めたこと

- **`handler` の零値は本番の動き**にする（テストが `handler{repo: repo}` を直接作るため）。`clock` が nil なら `h.now()` は `time.Now()`、`attachmentSlotWait` が 0 なら content 取得の待ちは 3 秒。`WithAttachmentSlotWait(d)` は `d <= 0` を負の値（待たずに 503。既存の `withAttachmentSlot` の意味）として保存する。`WithClock(nil)` は無視する。
- 呼び出し側のコード（`cmd/server` の `MySQLRepository{DB: db}`、`NewHandler(repo, opts...)`）は変えない。追加するのは省略できる Option と、零値が本番の設定になるフィールドだけ。
- `linkPreviewLookupIP` は、`ipLookupFunc` 型を導入し、`NewLinkPreviewResolver()` が `net.DefaultResolver.LookupIP` を渡す。`newLinkPreviewResolverWithClient`、`newLinkPreviewHTTPClientWithTransport`、`validateLinkPreviewURL`、`validateLinkPreviewURLContext` は検索関数を引数に取る。リダイレクトの検査（`CheckRedirect`）と接続（`DialContext`）は、同じ検索関数を閉じ込める。
- `MySQLRepository` は値で渡されコピーされる（`board_revision.go` の注記）。`Measure` もフィールドとしてコピーされ、各テストが自分のコピーにだけ設定する。`compactColumnPositions` と `execCompactPositionBatch` は、フックを引数で受ける。
- フックの呼び出し回数は、移行の前後で同じにする。現行の計測テストは上限と増え方しか見ないので、移行の前に経路ごとの件数を実測し、その値と一致することを確かめるテストを足してから移行する。
- `sqlMeasure` 型と reorder のフックは `card_order_observe.go`、compact と backlog のフックは `position_update_observe.go` に残し（ファイルの統合はしない。後者の冒頭コメントにある計測の境界の記述も残す）、各ファイルの変数を `measure` 経由の呼び出しに直す。冒頭コメントは新しい構成に合わせて直す。
- 追加するフィールドは小文字（非公開）にする。差し替えるのは同じパッケージのテストだけで、`cmd/server` から見える API を増やさない。
- テストは、書き換えていた箇所を新しい Option やフィールドの指定に置き換え、`t.Parallel()` を付ける。付けた全テストを `-race` で実行する。
- 計測のテスト（MySQL が要るもの）は、`KANBAN_TEST_DSN` を指定して実行する。

## 範囲外

- 時刻のうち、リポジトリ層と起動後のバックグラウンド処理の `time.Now()`（19 ファイル 26 か所。非テストの全体は 26 ファイル 39 か所で、うち handler 層の 7 ファイル 13 か所だけを対象にする）。リポジトリのメソッドは時刻を `UserBySessionID(ctx, id, now)` のように引数で受けるものが多く、残りは層をまたぐ変更になるため、カードの要件のうち「handler に clock を持たせる」までをこのカードで行い、それより下の層は別カードにする。
- 同じ型の別の変数 `sprintBatchSize`（`sprint.go`）と `sprintWeeklyNow`（`sprint_dates.go`）。呼び出しが `sprint.go` の多くの関数に広がり、このカードの対象とは変更理由が別。別カードにする。
- 本番の動き、API、SQL の変更。

## テスト

- 既存のテストが同じ結果で通る（書き換え先だけが変わる）。
- 並列にできるのは、`mysqlTestDB` で共有の DB を作り直さず、時間の待ちにも頼らないテスト（リンクプレビューの検索関数、添付の容量上限、`WithClock` のテスト）。これらに `t.Parallel()` を付け、`-race` で通す（`t.Setenv` を使うテストには付けられないので、対象に混ざっていないか確かめる）。元のやり方（変数の書き換え）では並列にすると競合することは、実装前に 1 つのテストへ `t.Parallel()` を付けて `-race` で失敗させて確かめる。
- MySQL 側の容量上限のテストは並列にしない（`mysqlTestDB` が共有の DB を作り直すため）。
- 並列にしないもの: SQL 計測の 3 つのテスト（共有の DB のテーブルを `DROP` して作り直すため。書き換えは消えるが、並列は別の話）と、`time.Sleep` の待ちに頼る添付の待ち時間の 2 つのテスト。
- 配線の対応表（各設定が効いていることを、テストまたは変異で確かめる）:
  - 検索関数（`lookup` は必須の引数にし、nil のフォールバックは置かない）: 検証（`ensureLinkPreviewHostPublic`）、リダイレクトの検査、接続（`dialLinkPreview`）の 3 経路それぞれ。注入した関数を呼ばず `net.DefaultResolver` に戻すと失敗するテスト。`NewLinkPreviewResolver()` が `net.DefaultResolver.LookupIP` を渡すことの確認。
  - `attachmentSlotWait`: 短い値と長い値のテストが、Option を無視すると失敗する。
  - 容量上限: インメモリと MySQL の両方。
  - `measure`: 7 つの関数（`ReorderItems`、`execCardReorderBatch`、`lockCardsInColumns`、`ReorderBacklog`、`execBacklogReorderBatch`、`compactColumnPositions`、`execCompactPositionBatch`）が各 1 回以上呼ぶことを計測テストが固定する（`KANBAN_TEST_DSN` を指定して実行し、フックを外す変異で失敗することを確かめる）。
  - `clock`: 固定時計で出力や保存値が変わる箇所ごとのテスト、または箇所ごとの変異。
- 既定の値の確認（`handler{}` の零値で）: content 取得の待ちが 3 秒、`h.now()` が `time.Now()` に近いこと、`WithClock(nil)` が既定のままであること、`maxProjectAttachmentBytes` の零値が 100 MiB（インメモリと MySQL の両方の容量上限のテスト）、`measure` の零値が何もしない、`clock` の既定が `time.Now`。
- 完了条件は 2 つに分けて報告する: 「パッケージ変数の書き換えがテストから消えたこと」と「並列にした範囲」。
- 計測のテスト（MySQL が要るもの）と MySQL の容量上限のテストは、`KANBAN_TEST_DSN` を指定して実行する。
