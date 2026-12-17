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
- [ ] `lookup` は必須の引数にし、nil のフォールバックは置かない（nil を渡すと呼び出し時に panic して見つかる）。次を全部直す: `withPublicDNS`、`newLinkPreviewResolverWithClient`（`link_preview_test.go` 4 か所、`link_preview_handler_test.go` 4 か所）、`newLinkPreviewHTTPClientWithTransport`（`link_preview_ssrf_test.go` 3 か所）、`validateLinkPreviewURL`（`link_preview_ssrf_test.go` 4 か所。`TestFEBERejectParity` を含む）。旧変数を直接書き換えるテストは `link_preview_ssrf_test.go` に 5 つある。`go vet ./...` が通ること。`grep -n 'nil)' ` で、`lookup` に nil を渡す呼び出しが無いことも確かめる。
- [ ] テスト: `withPublicDNS(t)` を、`publicLookup`（`93.184.216.34` を返す `ipLookupFunc`）に置き換える。`link_preview_ssrf_test.go`・`link_preview_test.go`・`link_preview_handler_test.go` は、書き換えを消して `lookup` を渡す。`t.Parallel()` を付ける。
- [ ] 新しいテスト（経路ごと）: 注入した関数の呼び出しを数え、(a) `validateLinkPreviewURL`、(b) `CheckRedirect`（既存の `TestLinkPreviewRedirectToPrivateRejected` を、注入した関数で私設 IP を返す形に流用する）、(c) `dialLinkPreview`（私設 IP を返す注入関数で `dialLinkPreview(lookup)` を直接呼び、接続が拒否される）が、それぞれ注入した関数を呼ぶことを確かめる。`NewLinkPreviewResolver()` の `lookupIP` が nil でないこと。
- [ ] 変異: `CheckRedirect` と `dialLinkPreview` のそれぞれで、`lookup` を `net.DefaultResolver.LookupIP` に戻してテストが失敗することを確かめる。
- [ ] コミット: `refactor(kanban): リンクプレビューの名前解決をリゾルバごとの設定にする`

## タスク 2: 添付の待ち時間（`attachmentSlotWait`）

- [ ] `attachment_slots.go`: `var attachmentSlotWait` を消し、`const attachmentContentSlotWait = 3 * time.Second` にする。`handler` に `attachmentSlotWait time.Duration`（零値は本番の動き = 3 秒）を足し、`func (h handler) contentSlotWait() time.Duration`（0 なら `attachmentContentSlotWait`、それ以外はそのまま。負の値は `withAttachmentSlot` が「待たずに 503」として扱う）を `attachment_handler.go` が使う。`WithAttachmentSlotWait(d)` は `d <= 0` を `-1` にして保存する。`contentSlotWait` の doc コメントに、「この型の 0 は既定の 3 秒。待たない（`attachmentSlotNoWait`）は負の値」と 1 行書く。
- [ ] テスト: `attachment_handler_test.go` の 2 つのテストは書き換えを消し、`WithAttachmentSlotWait(...)` を渡す（`time.Sleep` に頼るので `t.Parallel()` は付けない）。既定の確認は `handler{}.contentSlotWait() == 3*time.Second`、`WithAttachmentSlotWait(0)` で待ちが負になること。
- [ ] 変異: Option を無視（値を設定しない）して、短い待ちのテストが失敗することを確かめる。
- [ ] コミット: `refactor(kanban): 添付の待ち時間を handler の Option にする`

## タスク 3: 添付の容量上限（`attachmentMaxProjectBytes`）

- [ ] `attachment.go`: `var attachmentMaxProjectBytes` を消し、`const defaultMaxProjectAttachmentBytes int64 = 100 << 20` と、`func (r MySQLRepository) maxProjectBytes() int64`（`r.maxProjectAttachmentBytes > 0` ならそれ、なければ既定）にする。`MySQLRepository` に `maxProjectAttachmentBytes int64` を足す（`repository.go`）。`CreateAttachment` は `r.maxProjectBytes()` を使う。
- [ ] テスト: `handler_test.go` の `memoryRepo` に同じ名前のフィールドを足し、`attachment_memory_test.go` は `m.maxProjectBytes()` 相当（0 以下は既定）を使う。`TestAttachmentProjectQuota` は `repo.maxProjectAttachmentBytes = 100` を設定し、`t.Parallel()` を付ける。MySQL 側の上限のテストを足す（`mysql_test.go` の流儀で、`r.maxProjectAttachmentBytes` を小さくして 2 つ目の添付が `ErrAttachmentQuota` になる。共有の DB を作り直すので並列にしない）。零値が 100 MiB になること。コミット前に `KANBAN_TEST_DSN` を指定した実行を必ず行う。
- [ ] 変異: `CreateAttachment` で既定値を常に使うようにして、MySQL 側のテストが失敗することを確かめる（`KANBAN_TEST_DSN` を指定）。`attachment_memory_test.go` も既定値に固定して `TestAttachmentProjectQuota` が失敗することを確かめる。
- [ ] コミット: `refactor(kanban): 添付の容量上限をリポジトリごとの設定にする`

## タスク 4: SQL 計測のフック

- [ ] **移行の前に**、現行のコード（旧変数のまま）で、経路ごとの件数を実測する: 列内の入れ替え、列変更（`execCardReorderBatch` が 2 回）、列変更後の詰め直し（`compactColumnPositions`）、バックログ。実測値を `want` にして、各経路で `count == want` を確かめるテストを既存の計測テストに足し、移行前のコードで通ることを確かめてからコミットする（`test(kanban): SQL 計測の件数を経路ごとに固定する`）。
- [ ] `card_order_observe.go`: `type sqlMeasure struct{ reorder, compact, backlog func() }`（非公開）と、nil を許す 3 つのメソッドにする。reorder は `card_order_observe.go`、compact と backlog は `position_update_observe.go` に置き（統合しない。冒頭コメントの計測の境界の記述は残す）、3 つの `var note…` と旧 `count…MeasuredSQL` を消す。`MySQLRepository` に `measure sqlMeasure` を足す。冒頭コメントは新しい構成に合わせて直す。
- [ ] 呼び出し元（フックを呼ぶのは 7 つの関数）: `card_order.go` の `ReorderItems`（メソッド内の 2 か所は `r.measure.reorder()`）。`execCardReorderBatch`（`ReorderItems` が 2 回呼ぶので両方に `r.measure.reorder` を渡す）と `lockCardsInColumns` は末尾に `measure func()` 引数を足し、`measure != nil` のときに呼ぶ。`backlog.go` の `ReorderBacklog` は 4 か所（59・64・69・77 行）を `r.measure.backlog()` にし、`execBacklogReorderBatch` は引数で受ける。`card_position.go` の `compactColumnPositions` と `execCompactPositionBatch` は引数で受け、呼び出し元の `UpdateItem`（`func (r MySQLRepository)`）は `r.measure.compact` を渡す。旧シグネチャを直接呼ぶテストは無いが、`go vet` で確かめる。
- [ ] テスト: 3 つの計測テストは、`r.measure = sqlMeasure{reorder: func() { n++ }}` のように自分のコピーに設定する。零値のとき（フックが nil）に呼び出しが落ちないこと。
- [ ] 変異: 7 つの関数のフックの呼び出しを 1 つずつ消して、件数を固定した計測テスト（`KANBAN_TEST_DSN` を指定）が失敗することを確かめる。
- [ ] コミット: `refactor(kanban): SQL 計測のフックをリポジトリごとの設定にする`

## タスク 5: handler の時計

- [ ] `handler.go`: `clock func() time.Time` を足す（零値は本番の動き）。`WithClock(f)` は `f != nil` のときだけ設定する。`func (h handler) now() time.Time { if h.clock == nil { return time.Now() }; return h.clock() }`。`handler{repo: repo}` を直接作るテスト（`ai_project_chat_post_test.go`、`ai_project_chat_replace_test.go`、`ai_project_chat_conversation_test.go`、`revision_bump_test.go`）が `h.now()` 経由のメソッドを呼んでも通ることを、全体のテストで確かめる。
- [ ] 対象の洗い出し: 次の `awk` で `func (h handler)` 内の `time.Now()` を数え、設計書の 17 か所と一致することを確かめてから、すべて `h.now()` に置き換える（`attachment_handler.go` の `deadline` は、レシーバが handler の `time.Now()` の出力に含まれず、実時間の期限なので置き換えない）。
  ```sh
  cd backend/internal/kanban && for f in $(grep -l 'time\.Now()' $(ls *.go | grep -v _test)); do awk -v F=$f '/^func /{recv=($0 ~ /^func \(h handler\)/)} /time\.Now\(\)/{ if(recv) print F":"NR": "$0 }' $f; done
  ```
- [ ] テスト: 既定の確認は `handler{}.now()` が `time.Now()` に近いことと `WithClock(nil)` が既定のままであること。固定時計と進めた時計で、(a) セッションの期限（`UserBySessionID` が期限切れで 401）、(b) `sessions_handler.go` の掃除に渡す時刻、(c) ロードマップのエクスポートのファイル名、(d) `ai_project_chat_post.go` の時刻、が変わることを確かめる。`t.Parallel()` を付ける。既定が `time.Now` であること。
- [ ] 変異（17 か所すべて）: `h.now()` に置いた行を 1 つずつ `time.Now()` に戻して `go test ./internal/kanban/` を実行する小さなスクリプトを `.claude/dev-flow/script-candidates/` に書き、すべて失敗することを確かめる。落ちない箇所には、固定時計のテストを足してから再度確かめる。結果を「ファイル:行、対応するテスト」の表にして PR 本文に載せる。
- [ ] コミット: `refactor(kanban): handler が時計を持つようにする`

## タスク 6: 全体の検証

- [ ] `go vet ./... && go test ./...`（`KANBAN_TEST_DSN` あり・なしの両方）。`go test -race -count=1 ./internal/kanban/ -run '<並列にしたテスト>'`。
- [ ] テストから消えたことの確認: `grep -rnE "var (linkPreviewLookupIP|attachmentSlotWait|attachmentMaxProjectBytes|noteReorderMeasuredSQL|noteCompactMeasuredSQL|noteBacklogReorderMeasuredSQL)|^\s*(attachmentMaxProjectBytes|linkPreviewLookupIP|noteReorderMeasuredSQL|noteCompactMeasuredSQL|noteBacklogReorderMeasuredSQL)\s*=|attachmentSlotWait = (20|2)|count(Reorder|Compact|BacklogReorder)MeasuredSQL|withPublicDNS" backend` が 0 件。
- [ ] 旧名の記述: `grep -rn` の対象に `docs` とソースコメントも含める。ソースコメントの「tests may adjust」「tests may shorten」「Overridable in tests」と `handler.go` の `WithLinkPreviewResolver` の説明を新しい設計の言い方に直す。`docs/superpowers/` の過去のプラン・設計書は書き換えず、旧名が残るものに現在の構成を指す注記を 1 行足す必要があるかを確かめる。
- [ ] 並列にしたテストを `grep -ln 't.Parallel()'` から列挙し、その名前を `-run` に渡して `go test -race -count=1` を実行する。
- [ ] README や設計の文書に変数名の記述があれば直す（`grep` で確認）。
