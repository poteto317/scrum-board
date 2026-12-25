# カード413 Done を 30 件までにし、超えた分をアーカイブへ移す 実装プラン

**目的:** Done の列に残るアイテムを 30 件までにし、超えた分を古い順にアーカイブする。

**設計書:** `docs/superpowers/specs/2026-12-26-card413-done-limit-design.md`

**気をつける知見:** L-7821（超過分を調べて消す処理にも上限）、L-959・L-1327（親の行をロックしてから数える。空の範囲のロックで詰まらせない）、L-1292（上限ちょうどと上限+1 の両方）、L-203（古い説明を残さない）

**テストの動かし方:** 実 MySQL 8.4 の使い捨ての DB を使い、`KANBAN_TEST_DSN` を付けて `go test`。変更前の結果は 1,554 件中 1,551 件が成功。残り 3 件は、この PC の環境による失敗で、この変更とは関係が無いので直さない（`TestRoutes` は改行が CRLF で取り出されるため。`TestMySQLArchiveDoneItemsIsIdempotentAndRestoreResetsDoneTime` は、Windows の時刻がマイクロ秒より細かく、MySQL の丸めと合わないため。`TestAppendAITurnTrimsOldestBeyond200` は、メモリーの並びが時刻の刻みに左右されるため）。新しいテストでは、時刻をマイクロ秒に丸めて比べる。

## Task 1: 超えた分を移す処理

**ファイル:** `backend/internal/kanban/archive_limit.go`（新規）、`archive_limit_integration_test.go`（新規）

- [x] 失敗するテストを書く（実 MySQL）。`fillDone(t, r, projectID, columnID, n)` は、上限の処理を通さないように `items` と `item_numbers` へ直接 INSERT し、`done_at` を 1 分ずつずらす（`CreateItem` で作ると、Task 2 の後は 30 件を超えて用意できない）。番号は `5000 + id` にして、採番や 2 回目の呼び出しとぶつからないようにする。
  - `ArchiveDoneOverflow`: 30 件では 0、31 件では最も古い 1 件。`done_at` が NULL のものを最初に、同じ時刻は id の小さい順に移す
  - 135 件（超過 105）を用意し、一度の呼び出しで 30 件になる。もう一度呼ぶと 0
  - 2 つのプロジェクトの Done がそれぞれ 30 件になる。Close の 31 件、ゴミ箱、アーカイブ済みは数えず、変えない
  - 移したアイテムの `archived_at` と履歴（`archivedAt` の 1 項目だけ）が付き、`updated_at` と `done_at` は同じ。付いているロードマップのノードの確認が外れる
- [x] 実装する。

```go
// doneColumnLimit is how many items a project's Done column keeps. Older ones are archived.
const doneColumnLimit = 30

// archiveDoneOverflowTx archives the oldest items of a Done column beyond doneColumnLimit, at most
// archiveBatchSize of them. entered are the items this transaction put into the column: they count as
// the newest, whatever done_at they kept. The caller holds lockColumnRows.
func archiveDoneOverflowTx(ctx context.Context, tx *sql.Tx, column Column, entered []int64, now time.Time) (int, error)

// ArchiveDoneOverflow brings every Done column down to doneColumnLimit, one batch per transaction.
func (r MySQLRepository) ArchiveDoneOverflow(ctx context.Context) (int, error)
```

  1. `column.role() != ColumnRoleDone` なら 0
  2. `SELECT COUNT(*) FROM items WHERE project_id=? AND column_id=? AND deleted_at IS NULL AND archived_at IS NULL`。30 以下なら 0
  3. `SELECT id … ORDER BY (id IN (…)), done_at IS NOT NULL, done_at, id LIMIT ?`（件数は、超えた数と `archiveBatchSize` の小さい方。`entered` が空なら最初の式を付けない）
  4. `UPDATE items SET archived_at=?, updated_at=updated_at WHERE id IN (…) AND deleted_at IS NULL AND archived_at IS NULL`。件数が違えばエラー
  5. `item_history` へ、1 回の INSERT で件数分を書く（`history.go` に `insertArchivedHistory(ctx, tx, ids, now)` を足す）
  6. `clearRoadmapVerifiedForItemIDsTx`

  `ArchiveDoneOverflow` は、超えている列を 1 回の問い合わせ（`GROUP BY … HAVING COUNT(*)>?`）で探す。列ごとに、`lockColumnRows` → ロックした一覧からその列を探す（消えていれば飛ばす）→ 上の処理 → コミット、を移した件数が 0 になるまで繰り返す。

## Task 2: Done へ入る操作につなぐ

**ファイル:** `repository.go`（`createItemInTx`、`UpdateItem`）、`card_order.go`（`ReorderItems`）、`trash.go`（`RestoreItem`）、`archive.go`（`RestoreArchivedItem`）、`archive_limit_integration_test.go`

- [x] 失敗するテストを書く。各経路で、30 件ある Done に 1 件入れると、入れたものが残り、最も古い 1 件が移る。29 件に入れると何も移らない。
  - 作成、状態の変更、プロジェクトの変更（移動先のプロジェクトの Done が減り、元は変わらない）、ドラッグ（応答に移ったものが無く、30 件）、ゴミ箱から戻す、アーカイブの解除、定期作成
  - 古い `done_at` を保ったまま入る 4 つの経路（Close からの状態の変更、Close からのドラッグ、別のプロジェクトの Done からの変更、ゴミ箱から戻す）のそれぞれで、列のどれよりも古いアイテムを入れても、それが残り、元の最も古い 1 件が移る
  - 31 件をまとめてドラッグすると、30 件だけ残る
  - Done が 33 件ある状態で、題名の編集、Done の中の並べ替え、Close への移動をしても、アーカイブは 0 件のまま（30 件以下で確かめると、誤って呼んでいても通る）
  - 超過が 100 件を超える列へ 1 件入れると、100 件だけ移る
  - 30 件ある列へ 8 個の goroutine から同時に入れても、エラーが無く、30 件になる
- [x] つなぐ。`createItemInTx` は履歴を書いた後、`UpdateItem` は `statusChanged || projectChanged` のとき最後に、`ReorderItems` は `moved` の行き先ごとに `listOrderedCards` の前に、`RestoreItem` と `RestoreArchivedItem` はコミットの前に呼ぶ。
- [x] 31 件を超える Done を `CreateItem` で用意している既存のテスト（`TestMySQLArchiveDoneItemsBatchesOver100`）は、10 日の処理を確かめるものなので、Close の列に変える。
- [x] `TestCardWritesDoNotDeadlockMySQL` は、並行の作成で Done が一時的に 30 件を超えうる。すぐ削除する分の作成先を Todo と Doing だけにする（`ErrNotFound` を許すと、本物の不具合も隠れる）。

## Task 2b: 複数のアイテムをロックする処理の順をそろえる

**ファイル:** `sprint.go`（`ReplaceSprintItems`）、`card_command_template_repo.go`（`ApplyCommandTemplatesToAllItems`）、`archive_limit_integration_test.go`

- [x] 失敗するテストを書く: 別のトランザクションが `lockColumnRows` を持つ間、この 2 つが待ち、放すと成功する（デッドロックは時機に左右されるので、ロックを取ることを直接確かめる）。
- [x] それぞれ、トランザクションの最初の文として `lockColumnRows` を取る。

## Task 3: 毎日のジョブと起動時

**ファイル:** `archive.go`、`archive_limit.go`、`backend/cmd/server/main.go`、`wiring_test.go`、`archive_limit_integration_test.go`

- [x] 失敗するテストを書く: `ArchiveDoneItems` が、10 日の分と上限の分の合計を返す。起動時の処理が失敗しても、エラーを返さずに記録する。`main.go` で `runMigrations` → `ArchiveDoneOverflowBestEffort` → `BumpBoardRevisionBestEffort` の順に呼ぶ（`TestRunChecksTheSchedulerTokenFirst` と同じく、ソースの位置で固定する）。版の更新の前のコメントも合わせる。
- [x] `ArchiveDoneItems` の終わりで `ArchiveDoneOverflow` を呼ぶ。起動時は `kanban.ArchiveDoneOverflowBestEffort(ctx, repo)` を、版の更新の前に呼ぶ。

## Task 4: 週報の候補

**ファイル:** `weekly_report_repo.go`、`weekly_report_memory_test.go`、`weekly_report_test.go` か実 MySQL のテスト

- [x] 失敗するテストを書く: その週に終えてアーカイブ済みのアイテムが候補に出る。ゴミ箱のものは出ない（メモリーと実 MySQL の両方）。
- [x] 条件から `archived_at IS NULL` を外す。メモリーの方も、アーカイブ済みを含めて集める。

## Task 5: 文言と文書

**ファイル:** `frontend/src/app/archive.html` と、その spec、`README.md`、`docs/api.md`、`docs/openapi.yaml`、`2026-11-23-item-archive-design.md`、`2026-11-24-close-auto-archive-design.md`、`2026-12-04-card275-weekly-report-suggest-sql-design.md`、`docs/verification.md`、`archiveAfterDone` と `Finished` のコメント

- [x] アーカイブ画面の説明の文言のテストを直してから、文言を変える。
- [x] `10日` と `archived_at IS NULL` の説明を grep し、古い説明が残っていないことを確かめる。

## Task 6: 検証

- [x] Go の全テスト（実 MySQL）、`go vet`、`gofmt -l`、フロントの全テストとビルド、`scripts/check-openapi-routes.py`
- [x] 変異テスト: 上限の比較、並び順、`entered` の優先、`updated_at` の保持、各経路の呼び出しと `entered`、週報の条件、起動時の呼び出し
- [x] 実画面: 本物のサーバーと使い捨ての MySQL で、30 件の Done へドラッグして、最も古いものがアーカイブの画面へ移ることを見る。Done が 31 件以上ある DB でサーバーを起動し、30 件になることも見る
