# ステータスのチェックボックスと表示を一致させる（#428）実装プラン

**Goal:** チェックの入ったステータスと、表示されるステータスを、PC・スマホ・バックログで常に一致させる。

**設計書:** `docs/superpowers/specs/2026-12-26-card428-status-checkbox-match-design.md`

**守ること:** 保存の形、API、DB、`itemMatchesFilter`、`canReorderItems` は変えない。コミットは commit-ja の手順まで行わない。気をつける知見は L-1268・L-475・L-7988・L-7770・L-460・L-472・L-154・L-1056。

ファイルの場所は、断りが無ければ `frontend/src/app/`。テストは `cd frontend && npx ng test --watch=false --include src/app/<ファイル>` で 1 つずつ動かせる。

## Task 1: 絞り込みの計算

- 変更: `list-filter.ts`、`list-filter.spec.ts`

- [x] 失敗するテストを書く（列は `[1, 2, 3]`）。
  - `shownStatusIds`: `[]` → `[1, 2, 3]`、`[2]` → `[2]`、`[99]` → `[1, 2, 3]`、`[99, 2]` → `[2]`、`[1, 2, 3]` → `[1, 2, 3]`
  - `withStatusShown(ids, known, id, on)`: `[]` から 2 を外す → `[1, 3]`、`[1, 2, 3]` から 2 を外す → `[1, 3]`、`[1]` に 3 を入れる → `[1, 3]`、`[1, 3]` に 2 を入れる → `[]`、`[1]` から 1 を外す → `[]`、`[]` に 2 を入れる → `[]`、`[99, 1]` に 2 を入れる → `[99, 1, 2]`、`[99, 1]` から 1 を外す → `[99]`、`[99]` から 1 を外す → `[99, 2, 3]`、`[99, 1, 3]` に 2 を入れる → `[99]`
- [x] 実装する。

```ts
/** The columns whose items are shown, which are the ones ticked in the filter bar: all when none is chosen. */
export function shownStatusIds(statusIds: number[], knownColumnIds: number[]): number[] {
  const chosen = normalizeStatusIds(statusIds, knownColumnIds);
  return chosen.length > 0 ? chosen : knownColumnIds;
}

/**
 * `statusIds` after ticking or unticking one column. All and none are both stored as no filter, so that a column made
 * later is shown too. Ids that are not known here are kept: they may be of the project being switched to.
 */
export function withStatusShown(
  statusIds: number[],
  knownColumnIds: number[],
  columnId: number,
  on: boolean,
): number[] {
  const unknown = statusIds.filter((id) => !knownColumnIds.includes(id));
  const shown = withId(shownStatusIds(statusIds, knownColumnIds), columnId, on);
  return shown.length === knownColumnIds.length ? unknown : [...unknown, ...shown];
}
```

`withId` は `id-list.ts` から読み込む。

## Task 2: セッションと絞り込みバー

- 変更: `list-filter-session.ts`、`list-filter-bar.ts`、`list-filter-bar.html`
- テスト: `list-filter-bar.spec.ts`、`board.spec.ts`・`project-setting-sync.spec.ts`・`workspace-setting-sync.spec.ts`（`toggleStatus` の呼び出し）

- [x] `list-filter-bar.spec.ts` に、`board` と `backlog` の両方で次を確かめる失敗するテストを足す: 絞り込みなしで全部 `checked`。1 つ外すとそれだけ外れ、`statusIds` は残りの列。残りも外していき、最後の 1 つを外すと、描き直した後の DOM の `checked` がすべて true で、`statusIds` は `[]`。一部を外した後に「クリア」で全部 `checked`。いまのテストの「Todo を押すと `[1]`」は、外す動きになるので `[2]` に直す。
- [x] `ListFilterSession.toggleStatus` を次に置き換える。

```ts
  /** Ticks or unticks a column. `knownColumnIds` are the columns of the project on screen. */
  setStatusShown(view: ListFilterView, knownColumnIds: number[], columnId: number, on: boolean) {
    this.editView(view, (f) => ({
      ...f,
      statusIds: withStatusShown(f.statusIds, knownColumnIds, columnId, on),
    }));
  }
```

- [x] `ListFilterBar`: `selectedStatusIds()` を `shownStatusIds(this.session.filter(this.view()).statusIds, this.columns().map((c) => c.id))` を返す `shownStatusIds()` に変え、次を足す。テンプレートは `[checked]="shownStatusIds().includes(column.id)"` と `(change)="onStatusChange($any($event.target), column.id)"`。

```ts
  onStatusChange(box: HTMLInputElement, columnId: number): void {
    this.session.setStatusShown(this.view(), this.columns().map((c) => c.id), columnId, box.checked);
    // Unticking the last one shows everything: the bound value stays true, so Angular does not write it again.
    box.checked = this.shownStatusIds().includes(columnId);
  }
```

- [x] 最初の読み込みの前に列 1 を外し、その後に `[1, 2]` が届くと `[2]` になるテストを、`list-filter-session.spec.ts` に足す。
- [x] ほかの spec の `toggleStatus(view, id)` を、同じ意味になる `setStatusShown(view, known, id, on)` に直す。`workspace-setting-sync.spec.ts` と `project-setting-sync.spec.ts` は、一部を選んだ状態から足すので、`known` に、結果が「全部」にならないよう、ほかの列も入れる。`board.spec.ts` の 2 か所は `[]` から 1 列に絞るので、残したい列以外を `on = false` で外す（`known` はそのボードの列すべて）。

## Task 3: ボードの列

- 変更: `board-mobile.ts`、`board.ts`、`board.html`
- テスト: `board-mobile.spec.ts`、`board-mobile-column.spec.ts`、`board.spec.ts`

- [x] 失敗するテストを書く。
  - `visibleBoardColumns(cols, statusIds)`: 空なら全列、一部ならその列だけをボードの順、全部なら全列（`isMobile` の引数を無くす）
  - PC とスマホの両方（`it.each`）: Done、Doing を順に外し、最後に Todo も外す。操作のたびに、チェックの入った列と `drawn()` が一致し、`[1, 2]`、`[1]`、`[1, 2, 3]` になる
  - PC: `statusIds: [2]` で `drawn()` が `[2]`、自由配置は効いたまま、`canReorder()` が false で、列の取っ手の `aria-disabled` が `true`。文字の絞り込みだけなら `canReorder()` は true
  - 幅を変えても、描く列は `[2]` のまま
  - `.board-footer` の文が、隠れた列があるときだけ設計書の文になる（PC とスマホ。スマホはアイテムの案内だけ）
  - `draggingColumnId` と `dropSlot` を設定してからその列のチェックを外すと、どちらも null になる。別の列を外したときはドラッグが続く
  - PC の `.board-scroll` の `aria-label` が設計書の文
  - `statusIds: [1]` で列を追加すると、追加した列が描かれ、チェックが入り、`listFilter.filter('board').statusIds` が `[1, 4]`、バックログの値は変わらない。`statusIds: [1, 2, 3]` で追加すると、4 列とも描かれて `[]` になる。絞り込みなしで追加すると `[]` のままで、保存の要求も出ない。再読み込みが先に列を届けていた場合も、追加した列が描かれる
- [x] `board-mobile.ts`

```ts
/** The columns drawn on the board: the ones chosen in the filter, or all when none is. */
export function visibleBoardColumns<T extends { id: number }>(
  columns: T[],
  filterStatusIds: readonly number[],
): T[] {
  if (filterStatusIds.length === 0) return columns;
  return columns.filter((c) => filterStatusIds.includes(c.id));
}
```

- [x] `board.ts`: `visibleColumns` の呼び出しから `isBoardMobile()` を外す。`hasHiddenColumns`（`this.visibleColumns().length < this.data().columns.length` の computed）を足し、`canReorder` に `!this.hasHiddenColumns()` を加え、理由（位置は全列の中で数える）をコメントに書く。`backlog.ts` の `endDragWhenRowGone` と同じ形の `endDragWhenColumnGone` を足す（`visibleColumns` に無くなったら `draggingColumnId` と `dropSlot` を null にする）。`addColumn` の成功で、次を呼ぶ。再読み込みが先に列を届けた場合（`a reload was faster`）も隠れたままにしないよう、その判定より前に置く。プロジェクトの切り替えの判定よりは後に置く（切り替え先の絞り込みに、前のプロジェクトの列を足さないため）。`board-project-switch.spec.ts` の「does not show it in the project switched to」に、切り替え先の `statusIds` が変わらない確認を足す。

```ts
  /** A new column would stay hidden while the board is filtered by status. */
  private showNewColumn(columnId: number) {
    const known = this.data().columns.map((c) => c.id);
    if (this.appliedFilter().statusIds.length === 0) return;
    this.listFilter.setStatusShown('board', [...new Set([...known, columnId])], columnId, true);
  }
```

- [x] `board.html`: PC の `aria-label` を設計書の文にし、フッターの案内を `hasHiddenColumns()` で切り替える。

（SRP の見直しで、`visibleBoardColumns` は `list-filter.ts` へ移し、「空なら全部」の決まりを `shownStatusIds` に任せた。）

## Task 4: 確認と文書

- [x] `cd frontend && npm test`、`npm run build`
- [x] 変異: 主な分岐を 1 つずつ壊し、テストが落ちることを確かめる（`box.checked` の書き戻し、全部なら空、未知の ID を残す、`canReorder` の条件、列の追加、空なら全部）
- [x] 本番用にビルドした画面を、偽の API で幅 1280px と 375px で見て、チェックと列が一致することを確かめる
- [x] `docs/verification.md` に結果を書く。#412 の節の「幅 1280px: … 列はすべて残る」は当時の結果なので消さず、「（#428 で変更）」と添える
