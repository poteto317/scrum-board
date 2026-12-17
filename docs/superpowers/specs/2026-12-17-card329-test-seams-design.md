# テスト用に差し替えるパッケージ変数を Option の仕組みに寄せる（カード #329）

## 目的

`backend/internal/kanban` で、テストが書き換えて `t.Cleanup` で戻しているパッケージ変数を、インスタンスごとの設定（`handler` の Option、`LinkPreviewResolver` のフィールド、`MySQLRepository` のフィールド）に移す。本番の動きは変えない。テストは同じ変数を共有しなくなり、`t.Parallel()` を付けても互いに影響しない。

## 対象

| パッケージ変数 | 使う側 | 移す先 |
| --- | --- | --- |
| `linkPreviewLookupIP`（`link_preview_ssrf.go`） | `ensureLinkPreviewHostPublic`、`dialLinkPreview` | `LinkPreviewResolver` が持つ `lookupIP`。検証と接続の関数は引数で受ける |
| `attachmentSlotWait`（`attachment_slots.go`） | `attachment_handler.go` の content 取得 | `handler.attachmentSlotWait` と `WithAttachmentSlotWait(d)` |
| `attachmentMaxProjectBytes`（`attachment.go`） | `MySQLRepository.CreateAttachment` | `MySQLRepository.MaxProjectAttachmentBytes`（0 は既定の 100 MiB） |
| `noteReorderMeasuredSQL`、`noteCompactMeasuredSQL`、`noteBacklogReorderMeasuredSQL` | `ReorderItems`、`compactColumnPositions`、`ReorderBacklog` | `MySQLRepository.Measure`（`SQLMeasure`、3 つのフック。零値は何もしない） |

## 決めたこと

- 呼び出し側のコード（`cmd/server` の `MySQLRepository{DB: db}`、`NewHandler(repo, opts...)`）は変えない。追加するのは省略できる Option と、零値が本番の設定になるフィールドだけ。
- `linkPreviewLookupIP` は、`ipLookupFunc` 型を導入し、`NewLinkPreviewResolver()` が `net.DefaultResolver.LookupIP` を渡す。`newLinkPreviewResolverWithClient`、`newLinkPreviewHTTPClientWithTransport`、`validateLinkPreviewURL`、`validateLinkPreviewURLContext` は検索関数を引数に取る。リダイレクトの検査（`CheckRedirect`）と接続（`DialContext`）は、同じ検索関数を閉じ込める。
- `MySQLRepository` は値で渡されコピーされる（`board_revision.go` の注記）。`Measure` もフィールドとしてコピーされ、各テストが自分のコピーにだけ設定する。`compactColumnPositions` と `execCompactPositionBatch` は、フックを引数で受ける。
- `card_order_observe.go` と `position_update_observe.go` は、1 つの `sql_measure.go`（型とフックの呼び出し）にまとめる。
- テストは、書き換えていた箇所を新しい Option やフィールドの指定に置き換え、`t.Parallel()` を付ける。付けた全テストを `-race` で実行する。
- 計測のテスト（MySQL が要るもの）は、`KANBAN_TEST_DSN` を指定して実行する。

## 範囲外

- 時刻（非テストのファイル 26 個・38 か所の `time.Now()`）。`clock` を `handler` に持たせても、リポジトリ層とバックグラウンドの処理には届かず、層をまたぐ変更になる。カードの完了条件（パッケージ変数の書き換えがテストから消える、並列に実行できる）にも要らない。別カードにする。
- 同じ型の別の変数 `sprintBatchSize`（`sprint.go`）と `sprintWeeklyNow`（`sprint_dates.go`）。呼び出しが `sprint.go` の多くの関数に広がり、このカードの 5 組とは変更理由が別。別カードにする。
- 本番の動き、API、SQL の変更。

## テスト

- 既存のテストが同じ結果で通る（書き換え先だけが変わる）。
- 各移行について、**元の変数を書き換えるやり方では並列にできない**ことを、新しい指定では並列に通ることで示す（`-race` つきの `t.Parallel()`）。
- 既定の値の確認: `attachmentSlotWait` の既定が 3 秒、`MaxProjectAttachmentBytes` の零値が 100 MiB、`Measure` の零値が何もしない。
- Option やフィールドの指定が各処理に効いていること（無視すると該当のテストが失敗する）を、変異で確かめる。
