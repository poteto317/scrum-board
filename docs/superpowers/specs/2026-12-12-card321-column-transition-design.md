# 完了列の判定と done_at の決め方を 1 か所にまとめる（カード #321）

## 目的

列の移動に伴う done_at の決め方と、完了列（Done・Close）の判定が、複数の場所に別々に書かれている。それぞれを 1 か所にする。**動きは変えない。**

## 現状

- 列の移動に関わって done_at を決める場所は 5 つ。
  - `repository.go` の `CreateItem`（`done_at.go` の `doneAtForColumn`）: 作成先が完了列なら現在時刻、それ以外は NULL。
  - `repository.go` の `UpdateItem`: 列が変わるとき、完了列の外から中なら現在時刻、完了列の外へなら NULL、完了列どうしなら保つ。
  - `card_order.go` の `planCardReorder`: 同じ規則を別に書いている。
  - `trash.go` の復元: 列が無ければ Todo に移して NULL。列があり未完了なら NULL。完了列なら保つ。
  - `archive.go` のアーカイブ解除: 戻り先は必ず完了列で、現在時刻にする。
- 完了列の判定は、Go の `isFinishedColumnName`（`done_at.go`）のほかに、SQL のリテラルが 3 か所（`archive_migrate.go`、`archive.go`、`weekly_report_repo.go`）にある。
- `Done` だけの判定は、ロードマップ（`roadmap_status.go`）とスプリント（`sprint_handler_helpers.go`）にあり、仕様で決まっている（`Close` は含めない）。
- フロントは、`board.ts`、`board.html`（3 か所）が `'Done'`、`item-close-transition.ts` が `'Close'` を直接比較する。

## 決めたこと

1. **`column_role.go` に列の役割の定義をまとめる。** `ColumnRole`（`ColumnRoleOpen`・`ColumnRoleDone`・`ColumnRoleClose`）を、`columnRole(name)`（名前の完全一致、大文字小文字を区別する）で決める。`Finished()` は `Done` と `Close` で真。列名の文字列は定数 `doneColumnName`・`closeColumnName` に置き、ほかの Go のコードは直接書かない。
2. **`isFinishedColumnName(name)` は `columnRole(name).Finished()` にする。** 呼び出し側は変えない。`Done` だけの判定（ロードマップ、スプリント、アーカイブ解除の戻り先の予備）は、`columnRole(name) == ColumnRoleDone`（または定数との比較）にし、完了列の判定とは別の意味のまま残す。
3. **SQL の条件は定数から組み立てる。** `finishedColumnCondition` は `(BINARY c.name=BINARY 'Done' OR BINARY c.name=BINARY 'Close')` と同じ文字列で、列名の定数の連結で作る（利用者の入力は入らない）。3 つの SQL がこれを使う。
4. **done_at の決め方は純粋関数 `transitionDoneAt(doneAt, fromFinished, toFinished, now)`（`done_at.go`）にする。**
   - `toFinished` が偽なら NULL。
   - `toFinished` が真で `fromFinished` が偽なら `now`。
   - 両方真なら `doneAt` を保つ。
5. **5 か所から呼ぶ。**
   - `doneAtForColumn`（作成）: `transitionDoneAt(nil, false, finished, now)`。
   - `UpdateItem` と `planCardReorder`: 列が変わるときだけ呼ぶ（今と同じ）。
   - ゴミ箱からの復元: 元の列と戻り先の列の完了かどうかを渡す。戻り先が同じ列なら「完了なら保つ、未完了なら NULL」、列が消えて Todo に移る場合は NULL になり、今と同じ。そのため、行ロックの `SELECT` で done_at も読み、`column_id` と done_at を 1 つの `UPDATE` で書く（値が変わらなければ MySQL は行を変えないので、`updated_at` も変わらない）。
   - アーカイブ解除: `fromFinished=false`（アーカイブは列の外にあるとみなす）、`toFinished=true` で呼び、現在時刻になる（今と同じ）。
6. **フロントは `column-role.ts` に `isDoneColumnName`・`isCloseColumnName` を置き、5 か所から使う。** 名前の定数はここだけに書く。
7. **テスト用の `memoryRepo` は変えない。** 作成・移動・ゴミ箱復元の done_at の動きは持たない。アーカイブ解除だけは現在時刻を置く写しがある（`archive_memory_test.go`）。動きを持たせるのは、このカードの範囲外。
8. **過去の時刻を履歴から復元する処理は対象外。** `archive_migrate.go` の `backfillDoneAt`（移行前のデータの done_at を履歴から埋める）と `archive.go` の `latestFinishedTransitionAt`（履歴から直近の完了入りの時刻を探す）は、列の移動で done_at を決める処理ではない。完了列の判定は共通の定義を使う。

## テストの方針

- `transitionDoneAt` と `columnRole` は表のテスト（役割は大文字小文字違いと前後の空白を含む）。
- SQL の条件の文字列は、書き下した期待値と一致することを固定する。
- 作成時の done_at（`Done`・`Close` は時刻、`Todo`・`Doing` は NULL）を実 MySQL で固定する。
- **列の移動の副作用の表**（実 MySQL）: `Todo`・`Doing`・`Done`・`Close` の異なる組の全部（12 通り）を、`UpdateItem` と `ReorderItems` の両方の経路で行い、done_at（新しい値・保つ・NULL）、ロードマップの検証の解除、履歴の追加を確かめる。`UpdateItem` では、移動元の列の位置が詰まることも確かめる。
- ゴミ箱からの復元とアーカイブ解除の done_at（完了列へ復元は保つ、未完了は NULL、解除は新しい時刻）も実 MySQL で確かめる。
- 復元・解除・表の 12 通りは、移動の前に done_at を固定の過去の時刻へ直接 `UPDATE` する（未完了の移動元も含む）。期待値は「その時刻のまま」「NULL」「操作開始以降の時刻」で区別する。移動元が NULL のままだと「NULL にした」と「触っていない」を区別できないため。
- ゴミ箱復元の「列が消えていて Todo に移る」分岐も固定する。専用の接続で `FOREIGN_KEY_CHECKS=0` にして状態を作る（前例: `backlog_init_integration_test.go`）。
- 週報の候補の SQL を実 MySQL で通す。期間内の done_at を持つ `Done`・`Close`・`Doing` のカードを置き、`Done` と `Close` だけが返ることを固定する（今は実 DB のテストが無い）。
- **基準の確かめ方。** 実 MySQL の表・作成・復元・解除・週報のテストを、実装より前のコードに対して `KANBAN_TEST_DSN` を指定して `-v` で実行し、対象が PASS で SKIP が 0 件であることを確かめる（DSN が無いと skip でも `ok` になる）。`transitionDoneAt` と `columnRole` の表のテストは新しい関数を呼ぶので、基準には含まない。変更後も同じ条件で実行する。
- **フロントの画面のテスト。** 変更前のコードで通るテストを先に足す。`Done` と `Close` の両方の列に違う件数を置き、完了件数は `Done` だけを数えること、空の `Done` 列の記号と文言が出て空の `Close` 列には出ないことを確かめる。`Close` への遷移で理由の入力が出るのは既存のテストが見ている。

## 受け入れ条件

1. 完了列の判定が `column_role.go` の 1 か所にある。テストを除く Go のコード（埋め込んだ SQL を含む）で、`Done`・`Close` の直接の記述が定数の定義以外に無い（`Todo` などほかの列名は対象外）（ロードマップとスプリントの `Done` だけの判定は、定数を使う）。初期データの SQL（`database/init`）は対象外。
2. 列の移動と作成で done_at を決める式が `done_at.go` の `transitionDoneAt` の 1 か所にある（決めたこと 8 の履歴からの復元は対象外）。
3. 列の移動の副作用の表のテストが、変更の前後で通る。
4. 既存のテストが通る（名前で比べて新規の失敗が 0 件）。

## 対象外

- 副作用（検証の解除・履歴・位置の詰め）の呼び出し順を 1 つの関数にまとめること。経路ごとに順序と書き方が違い、動きを変える恐れがある。カードの「直し方」は done_at と判定の統合を指す。
- 列の定義を利用者が変えられるようにすること。
