# カード #321: 完了列の判定と done_at の決め方を 1 か所にまとめる 実装プラン

設計書: `docs/superpowers/specs/2026-12-12-card321-column-transition-design.md`

方針: 動きは変えない。先に、変更前のコードで通る特性テストを足してコミットし、そのあと置き換える。

共通の前提: Go の実 MySQL テストは `KANBAN_TEST_DSN` を指定し、`backend/` で `go test ./... -count=1 -p 1`。`mysqlTestDB(t, "")` は DB を作り直す。列は `database/init/001_schema.sql` の `Todo`(1)・`Doing`(2)・`Done`(3) に、`CreateColumn(ctx, "Close")` を足す。初期データは `Todo` にアイテムを 1 件入れるので、位置を検査するテストはサブテストごとに `mysqlTestDB` を呼び、`DeleteItem(ctx, 1)` で消してから作る。

## Task 0: 基準線

- [ ] `go test ./... -count=1 -p 1 2>&1 | grep -E '^--- FAIL' | sed 's/^--- FAIL: //; s/ (.*//' | sort > /tmp/base321.txt`。
- [ ] `frontend/` で `npm test` を流し、結果を記録する。

## Task 1: 特性テスト（本番コードを変えない）

- [ ] `backend/internal/kanban/column_transition_integration_test.go`（新規、実 MySQL）。
  - `TestMySQLColumnTransitionTable`: `Todo`・`Doing`・`Done`・`Close` の異なる 12 組 × 経路 2 つ（`UpdateItem` の `ItemPatch{ColumnID}`、`ReorderItems`）。各ケースは、移動元の列にアイテムを 2 件作り（対象を先に作る）、対象の `done_at` を固定の過去の時刻へ直接 `UPDATE` し、ロードマップのノードに紐付けて `verified_at` を直接 `UPDATE` で入れる。ノードには `Done` でない別の列（移動元・移動先以外）のアイテムも 1 件紐付ける。検証の解除は「紐付くアイテムに `Done` 以外がある」ときだけなので、移動先が `Done` のケースでも解除されるようにするため。移動後に確かめる: done_at が「その時刻のまま」（完了列どうし）・「NULL」（未完了へ）・「操作開始以降」（未完了から完了へ）、`verified_at` が NULL、`item_history` の行が 1 増える。`UpdateItem` の経路では、移動元に残った 1 件の `position` が 0 に詰まる。
    - `ReorderItems` は移動元と移動先の両方の列の並びを渡す（DB の現在の並びを読んで作り、空の列の `ItemIDs` は nil でなく `[]int64{}` にする。nil は `ErrItemOrder`）。
  - `TestMySQLDoneAtOnCreate`: 4 列に作成し、`Done`・`Close` は時刻、`Todo`・`Doing` は NULL。
  - `TestMySQLDoneAtOnRestore`: 4 列で、`done_at` を固定の過去の時刻にしてから `DeleteItem` → `RestoreItem`。完了列は「そのまま」、未完了は NULL。列が消えている場合は、専用の接続で `SET FOREIGN_KEY_CHECKS=0` にして `column_id` を存在しない値に書き換え、直後に `SET FOREIGN_KEY_CHECKS=1` で戻してから復元し、`Todo` へ移って NULL になる。
  - `TestMySQLDoneAtOnUnarchive`: `Done`・`Close` のアイテムを、固定の過去の `done_at` と `archived_at` を直接 `UPDATE` してから `RestoreArchivedItem`。同じ列に戻り、done_at は操作開始以降。
  - `TestMySQLWeeklyReportSuggestionsFinishedColumnsOnly`: `Done`・`Close`・`Doing` の各 1 件を `Assignee: "admin"` で作り、`done_at` と `updated_at` の両方を `weekStart` の週内の時刻へ直接 `UPDATE` する。seed の admin の `User`（`LoginName`・`DisplayName` が `admin`）で呼び、`Done` と `Close` の 2 件だけが返る。
- [ ] `frontend/src/app/board-column-role.spec.ts`（新規）: `board-card-structure.spec.ts` の作法で、列は `Close` を `Done` より前に並べ（`done` は最初に一致した列だけを数えるので、順序で偶然通らないようにする）、`Done` に 2 件、`Close` に 1 件、空の `Done`/`Close` の場合の 2 ケース。完了件数は `Done` の件数だけ、`Done` 列に `done` クラスがあり `Close` 列に無い、空の `Done` 列は ✓ と Done 用の文言、空の `Close` 列は ＋。
- [ ] 本番コードを変えずに、上の Go のテストが `-v` で PASS・SKIP 0 件、フロントが PASS であることを確かめる。失敗したら、テストの期待値が現状と違うので、現状を読み直して直す。
- [ ] コミット: `test(kanban): 列の移動の副作用と完了列の扱いを特性テストで固定する`。

## Task 2: 定義と純粋関数（TDD）

- [ ] `column_role_test.go`（新規）: `columnRole` の表（`Done`・`Close`・`Todo`・`Doing`・`done`・`CLOSE`・` Done`・空文字）、`Finished()`、`finishedColumnCondition` が `(BINARY c.name=BINARY 'Done' OR BINARY c.name=BINARY 'Close')` と一致すること。`transitionDoneAt` の表（4 通りの真偽 × doneAt の nil/非 nil）。コンパイルエラーでなく失敗になるよう、空の骨組みを先に置く。
- [ ] `column_role.go`（新規。`transitionDoneAt` は done_at の規則なので `done_at.go` に置く）:
  - `const doneColumnName = "Done"`、`const closeColumnName = "Close"`。
  - `type ColumnRole int`、`ColumnRoleOpen`・`ColumnRoleDone`・`ColumnRoleClose`、`columnRole(name string) ColumnRole`、`func (ColumnRole) Finished() bool`。
  - `const finishedColumnCondition = "(BINARY c.name=BINARY '" + doneColumnName + "' OR BINARY c.name=BINARY '" + closeColumnName + "')"`。
  - `transitionDoneAt(doneAt *time.Time, fromFinished, toFinished bool, now time.Time) *time.Time`。

## Task 3: 置き換え

- [ ] `done_at.go`: `isFinishedColumnName` は `columnRole(name).Finished()`。`doneAtForColumn` は `transitionDoneAt(nil, false, finished, time.Now().UTC())`。
- [ ] `repository.go` `UpdateItem`、`card_order.go` `planCardReorder`: 列が変わるときに `transitionDoneAt` を呼ぶ。
- [ ] `trash.go` `RestoreItem`: 行ロックの `SELECT` に `done_at` を足し、戻り先の列を決めてから `transitionDoneAt(doneAt, 元の完了, 先の完了, now)` を計算し、`UPDATE items SET column_id=?, done_at=? WHERE id=?` の 1 文にする（元の列が無いときは `fromFinished=false`、先は `Todo`）。
- [ ] `archive.go` `RestoreArchivedItem`: `done_at` に `transitionDoneAt(before.DoneAt, false, true, now)`。`findRestoreColumn` の `"Done"` は `doneColumnName`。`ArchiveDoneItems` の SQL は `finishedColumnCondition` を連結し、「SQL must list the same columns」のコメントを直す。
- [ ] `archive_migrate.go`・`weekly_report_repo.go`: SQL に `finishedColumnCondition` を連結。「keep them in sync」のコメントを直す。`weekly_report.go` の `isWeeklyReportFinishedColumn` は残す（呼び出し側の名前）。
- [ ] `roadmap_status.go`・`sprint_handler_helpers.go`: `doneColumnName` を使う（`Done` だけの判定であることをコメントに残す）。
- [ ] `frontend/src/app/column-role.ts`（新規）: `isDoneColumnName`・`isCloseColumnName`。`board.ts`・`board.html`（テンプレートから使うため、コンポーネントに `readonly isDoneColumn = isDoneColumnName`）・`item-close-transition.ts` を置き換える。
- [ ] `docs/` を `isFinishedColumnName` で grep し、記述があれば合わせる。

- [ ] コミット（置き換え）。変異の確認はコミットのあとに行う。

## Task 4: 検証

- [ ] `gofmt -l <変えたファイル>`、`go vet ./...`、`go test ./... -count=1 -p 1`（失敗は `/tmp/base321.txt` と名前で比べて新規 0）。
- [ ] Task 1 のテストを `-v` で実行し、PASS・SKIP 0。
- [ ] `frontend/` で `npm test`、`npm run build`。
- [ ] `grep -rn "'Done'\|'Close'\|\"Done\"\|\"Close\"" backend/internal/kanban frontend/src/app`（テストを除く）で、定数の定義以外に残らないことを確かめる。
- [ ] 変異は 1 件ずつ行う。適用を `git diff` で確かめ、`-v` で狙いのテストが狙いの理由で FAIL（SKIP でない）ことを見て、別のコマンドで戻し、`git diff` が空になることを確かめる。最後に全テストを流し直す。
- [ ] 変異の確認: ① `transitionDoneAt` の `fromFinished` の条件を外す → 表の「完了列どうし」が赤。② `!toFinished` の分岐を外す → 表の NULL が赤。③ `finishedColumnCondition` から `Close` を外す → 週報とアーカイブのテストが赤。④ `columnRole` の `Close` を `Open` にする → 表と作成が赤。⑤ 復元で `fromFinished` を常に false にする → 復元の「そのまま」が赤。⑥ フロントの `isDoneColumnName` を `Close` も真にする → 画面のテストが赤。
