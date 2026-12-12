# カード #320 実装プラン: 文字化け修復をページングで読む

設計書: docs/superpowers/specs/2026-12-12-card320-doubled-text-repair-paging-design.md

実 MySQL のテストは、使い捨ての MySQL（127.0.0.1:3399）に `KANBAN_TEST_DSN='scrum:scrum_dev@tcp(127.0.0.1:3399)/scrumboard_numbering_test?parseTime=true'` を付けて実行する（付けないとスキップ）。実 MySQL のテストは同じ DB を使うので並行して流さない（`-p 1`）。

再利用する既存のもの: `fresh()`、`request(h, ...)`、`memoryRepo` の `cards`、`doubledRepairResponse`、`collapseExactDoubledText`、`mysqlTestDB(t, "")`、`r.CreateProject`、`r.CreateItem(ctx, ItemInput{...})`、`mustExec`、`countingRoadmapRepo` の作法（`roadmap_export_batch_test.go`）。

## Task 0: 変更前の失敗の一覧を取る

- [ ] `backend/` で `KANBAN_TEST_DSN` を付けて `go test ./... -count=1 -p 1 2>&1 | grep -E '^--- FAIL' | sed 's/ (.*//' | sort > /tmp/base320.txt` を流し、失敗したテスト名を保存する（実装後は名前の差分で比べる。実行ごとに件数が揺れる既存の失敗がある）。

## Task 1: 骨組み（ビルドを通す。中身は空）

- [ ] `model.go` の `Repository` に `ListLivingItemsAfter(context.Context, int64, int) ([]Item, error)` を足す（契約を日本語でなく英語のコメントで書く: id > afterID、昇順、最大 limit、limit <= 0 はエラー）。まだ `ListLivingItems` は残す。
- [ ] `repository.go`: `MySQLRepository.ListLivingItemsAfter` を、何も返さない（`nil, nil`）本体で足す。
- [ ] `handler_test.go`: `memoryRepo.ListLivingItemsAfter` を、何も返さない本体で足す（既存の `listLivingFail` は残す）。
- [ ] `doubled_text_handler.go`: `ListLivingItems` の呼び出しを、`ListLivingItemsAfter(ctx, 0, doubledTextPageSize)` の 1 回に置き換える（ループは Task 3）。定数 `doubledTextPageSize = 200` もここで足す。骨組みでは何も返らないので `Scanned` は 0 になり、結果のテストは「読まない」ことで赤になる（旧実装を呼ぶままだと結果のテストが最初から緑になり、赤の確認にならないため）。

## Task 2: 失敗するテスト（赤の理由を確かめる）

- [ ] `doubled_text_page_test.go`（新規、MySQL 不要）:
  - 契約の表 `checkLivingItemsAfterContract(t, repo Repository, base int64, living []int64)`（`living` は昇順の生存の `id`。`base` は、それより小さい `id` を呼び出しの起点にする値で、`living` の最小 − 1。昇順、`limit`、`afterID` の境界、`limit <= 0` はエラー。除外は、呼び出し側が作った削除済み・アーカイブ済みの `id` が結果に出ないことで確かめる）を 1 つの関数にして、`memoryRepo`（`cards` を昇順でない順に入れる。`base` は 0）に流すテスト `TestMemoryListLivingItemsAfterContract` をここに書く。実 MySQL のテストは、同じ関数を呼ぶ。実 MySQL の `ListLivingItemsAfter` は全プロジェクト共通で、`mysqlTestDB` の DB に他のテストのアイテムがあってもよいように、作ったアイテムの最小 `id` − 1 を `base` にする（実 MySQL のテストは `-p 1` で流すので、作った後に増える行は無い）。
  - ラッパー `scriptedLivingRepo`（`*memoryRepo` を埋め込み、`ListLivingItemsAfter` の呼び出し（afterID、limit、返した件数）を記録し、`failOnCall`（何回目の呼び出しで失敗するか）と、`maxCalls`（呼び出しの上限。超えたらエラーを返す。カーソルが進まないバグで、テストが固まらずに赤になるようにする）、`stuckPage`（有効にすると、`afterID` 以下の `id` を返すページを返す）を持つ。順序を逆にする `reversed` と、全件を 1 ページで返す `ignoreSize` も持つ）。1 アイテムの `UpdateItem` の失敗は、既存の `memoryRepo.updateItemFail` / `updateItemFailID` を使う。
  - ヘルパー `seedDoubledItems(repo, living, doubledEvery)`: 生存のアイテムを `id` を 3 刻み（3, 6, 9, …）で `living` 件入れ、`doubledEvery` 件ごとに description を畳める本文（例 `あいうあいう`）にする。生存の 200 番目・201 番目、400 番目・401 番目の前後に畳める本文を置く。さらに、ページの境目の前後の `id`（間の欠番）に、本文が畳める削除済みのアイテムとアーカイブ済みのアイテムを置く（これらは本文が変わらず、`Scanned` に数えない）。
  - `TestRepairDoubledTextReadsInBoundedPages`: 450 件で 3 回、400 件で 3 回、0 件で 1 回。全呼び出しで `limit == doubledTextPageSize`、返した件数 ≤ limit。
  - `TestRepairDoubledTextPagedResultMatchesWholeRead`: 450 件の `dryRun: true` と `dryRun: false` の結果（`Scanned`、`DescriptionRepaired`、`ItemIDs`、`Repairs` の順）を、期待値（畳める id の一覧を別に数えて作る。実装から読まない）と比べる。`dryRun: false` のあと、畳めるアイテムの本文が畳まれ、ほかは変わらないこと。`dryRun: true` は本文が変わらないこと。
  - `TestRepairDoubledTextFailsOnALaterPage`: 2 回目の呼び出しで失敗させると 500。レスポンスに部分結果が無い。1 ページ目の畳める本文は畳まれたままで、2 ページ目以降は変わらない。`slog.SetDefault` で記録用のハンドラに差し替え（テスト後に戻す）、メッセージ `repair-doubled-text: stopped after a failed page read` と、属性 `applied`・`failed`・`appliedIds`・`failedIds`・`afterId` が出ることを確かめる。
  - `TestRepairDoubledTextLogCapsTheIds`: 書いた件数が 51 件以上のとき、`appliedIds` が先頭の 50 件に打ち切られ、`applied` は実際の件数のままであること。1 ページ目に `UpdateItem` が失敗するアイテムを混ぜ、その `id` が `failed` に出ること、500 でも続行されたことも確かめる。
  - `TestRepairDoubledTextStopsWhenTheCursorDoesNotAdvance`: ラッパーが `afterID` 以下の `id` を返すページ（または昇順でないページ）を返すと、有限回の呼び出しで 500 になる。
  - 骨組みでは `Scanned` が 0 になる。赤の理由は、テストごとに実際の挙動で確かめる: 呼び出し回数のテストは「1 回しか呼ばない（450 件で 3 回にならない）」、結果のテストは「`Scanned` が 0」、後のページの失敗のテストは「2 回目の呼び出しが無く 200 が返る」、進まないカーソルのテストは「検査が無く 200 が返る」。どれもビルドエラーではない。
  - ログのテストは、既存の作法（`refined_handler_test.go` と `cmd/server/wiring_test.go` の `slog.SetDefault` の復元。標準 `log` の出力先も変わるので、そちらも元に戻す）で書き、`t.Parallel()` を使わない。カーソルの検査による中断でも、同じログが出ること（`TestRepairDoubledTextStopsWhenTheCursorDoesNotAdvance` が確かめる）。
- [ ] `doubled_text_page_integration_test.go`（新規、実 MySQL）: `TestMySQLListLivingItemsAfter`。専用のプロジェクト（`CreateProject`）に、`CreateItem(ctx, ItemInput{ColumnID: 1, ProjectID: …, Title: …})` で 7 件作り、1 件を `DeleteItem` で論理削除、1 件をアーカイブ（`mustExec` で `UPDATE items SET archived_at=UTC_TIMESTAMP(6) WHERE id=?`）、1 件にラベルを付ける（`CreateLabel(ctx, LabelInput{...})` でラベルを作り、`ItemInput.LabelIDs`（内部用。`LabelIDsRaw` ではない）に渡して作る）。上の契約の表を実 MySQL に流し、さらにラベルの付与を確かめる。骨組みでは何も返さないので赤。`TestMySQLListLivingItemsAfterPlan`: 他のテストの行が残っていても揺れないよう、1 万行程度を入れて `ANALYZE TABLE items` した後に、`livingItemsAfterSQL` を `EXPLAIN` し、全行の `Extra` に `Using filesort` が無いこと（`rows.Columns()` で列名を取り、`sql.NullString` で読む。#319 の `explainSearch` を再利用できれば再利用する）。

## Task 3: 実装

- [ ] `MySQLRepository.ListLivingItemsAfter`: `limit <= 0` はエラー。SQL は定数 `livingItemsAfterSQL = "SELECT "+cardFields+" FROM items c FORCE INDEX (PRIMARY) JOIN item_numbers n ON n.item_id=c.id WHERE c.deleted_at IS NULL AND c.archived_at IS NULL AND c.id > ? ORDER BY c.id LIMIT ?"` に切り出し、本体と `EXPLAIN` のテストの両方で使う（テスト側に複製しない。#319 の `projectItemSearchSQL` と同じ作法）。`scanCard` で読み、`rows.Close()` の後に `attachLabels`。
- [ ] `memoryRepo.ListLivingItemsAfter`（`handler_test.go`）: `listLivingFail` を返す。生きていてアーカイブされていないアイテムを集めて `id` で整列し（`cards` は map で、順序が無いため）、`id > afterID` を `limit` 件まで。`limit <= 0` はエラー。`memoryRepo.ListLivingItems` は消し、`weekly_report_memory_test.go` は `listAllLiving` に載せ替える。
- [ ] `doubled_text_handler.go`: 定数 `doubledTextPageSize = 200`。ページを回す関数と、1 アイテムの修復の関数に切り出す。読んだページの `Item` は処理後に持たない。ページを回すのは `repairAllDoubled`、1 件の修復は `repairDoubledItem`、畳む判定は純粋関数 `planDoubledRepair`（直接のテストを持つ）。ページを受け取ったら、先頭の `id` が `afterID` より大きく、ページ内が昇順であることを検査する純粋関数 `validateLivingPage`（表のテストを持つ）を置き、外れたらエラーにして止める。`repairDoubledText` は認可・`dryRun` の解釈・返事だけにする。途中のページの読み取りの失敗は、書いた分の `id` を `slog` に残して `fail(w, err)` を返す（部分結果はレスポンスに含めない。挙動と、再実行で続きが済むことをコメントに書く）。1 件の `UpdateItem` の失敗は、従来どおり `FailedItemIDs` に積んで続ける。
- [ ] `ListLivingItems` を `Repository` と `MySQLRepository` から消す。
- [ ] `docs/openapi.yaml` の `repair-doubled-text` の説明（27 行目の「一覧取得失敗のみ 5xx」）と、既存の `'500'` の説明（「一覧取得など走査開始前の失敗」）を直す（読み取りの失敗の 5xx は、前のページが書き換え済みのことがある、再実行で残りが直る、上限に達した本文は再実行でさらに畳まれる）。

## Task 4: 検証

- [ ] `gofmt -l <変更したファイル>`（ディレクトリ全体には使わない）、`go vet ./...`。
- [ ] 新しいテストを `-run` で流し、`-v` で SKIP でないことを確かめる。
- [ ] 変異の確認: ① ページの大きさを `doubledTextPageSize` でなく大きな値にする → 上限のテストが赤。② 次の `afterID` を更新しない → ラッパーの `maxCalls` を超えてエラーになり、結果のテストと有限回のテストが赤（`-timeout` では止めない）。③ ページの終わりの判定を `len(items) < limit` から `len(items) == 0` にする → 呼び出し回数のテストが赤（400 件は 3 回のままだが、450 件は 4 回になる）。④ SQL の `c.id > ?` を `>=` にする → 実 MySQL のテストが赤。⑤ `LIMIT` を外す → 実 MySQL のテストが赤。⑥ 失敗を握りつぶす（エラーを無視して続ける）→ 失敗のテストが赤。⑦ カーソルの検査を外す → 進まないカーソルのテストが赤（`maxCalls` で有限回）。⑧ `afterID += limit` にする → 3 刻みの `id` のデータで結果のテストが赤。⑨ 昇順の検査だけ外す → 昇順でないページのテストが赤。⑩ `livingItemsAfterSQL` を `filesort` が出る形（`ORDER BY c.title`）にする → 計画のテストが赤。
- [ ] `EXPLAIN` で `ListLivingItemsAfter` の SQL に `filesort` が出ないことを確かめ、結果を PR に書く。
- [ ] `go test ./... -count=1 -p 1`（実 MySQL 付き）。失敗したテスト名を `/tmp/base320.txt` と比べ、新しい失敗が無いこと。
- [ ] `docs/` と `README` を `ListLivingItems`、`repair-doubled-text`、`一覧取得失敗` で grep し、記述があれば合わせる（`docs/openapi.yaml` を含む）。
