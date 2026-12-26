# カード #433 実装プラン: ステータス列を非表示にした状態でもボードでカードをドラッグ&ドロップできるようにする

参照設計書: `docs/superpowers/specs/2026-12-27-card433-board-drag-drop-status-filter-design.md`

## 反映する知見
- **L-001**: `canReorderItems()` が `false` のときや移動元/移動先列が非表示のとき、API を呼ばず早期 return する。
- **L-002**: 未知ラベルや非表示列を「全件表示」と誤判定しない（`resolveKnownLabelIds` と `visibleColumns()` チェックを再利用）。
- **L-040**: ドラッグ中にフィルタが変わって移動元/移動先列が非表示になった場合でも `onItemDrop` でガードする。
- **L-653**: 保存中ロック（`!this.reordering()` など）は変更せず維持する。

## タスク一覧

### タスク 1: `list-filter.ts` に `columnItemFilterActive` を追加する
- ファイル: `frontend/src/app/list-filter.ts`
- `columnItemFilterActive(filter: ListFilter, knownLabelIds: number[] | null = null): boolean` を export で追加し、`filter.query.trim() !== '' || resolveKnownLabelIds(filter.labelIds, knownLabelIds).length > 0` を返す。
- `listFilterActive` の先頭を `if (columnItemFilterActive(filter, knownLabelIds)) return true;` に置き換え、既存の `statusIds` 判定はそのまま維持する。

### タスク 2: `board.ts` のアイテム移動可否判定と `onItemDrop` ガードを更新する
- ファイル: `frontend/src/app/board.ts`
- `list-filter` からの import に `columnItemFilterActive` を追加する。
- `readonly itemFilterActive = computed(() => columnItemFilterActive(this.appliedFilter(), this.labelsSession.knownLabelIds()));` を追加する（`filterActive` はそのまま残す）。
- `canReorderItems` の `!this.filterActive()` を `!this.itemFilterActive()` に変更する。
- `onItemDrop(event, columnId)` で `previousColumnId` 取得後に以下を追加する:
  ```ts
  const visible = this.visibleColumns();
  if (!visible.some((c) => c.id === previousColumnId) || !visible.some((c) => c.id === columnId)) {
    return;
  }
  ```

### タスク 3: `board.html` のフッター文言を揃える
- ファイル: `frontend/src/app/board.html`
- `.board-footer` の `@if (hasHiddenColumns())` 内にある「アイテム左端のハンドルは、絞り込みをしていないときにドラッグで移動できます。」を「アイテム左端のハンドルは、検索・ラベルで絞り込んでいないときにドラッグで移動できます。」に変更する。

### タスク 4: 単体テスト・コンポーネントテストを追加・更新する
- `frontend/src/app/list-filter.spec.ts`:
  - `columnItemFilterActive` のテスト（空、`statusIds` のみ、検索語あり、既知ラベルあり、未知ラベルのみ、`knownLabelIds: null` かつラベルあり）を追加する。
- `frontend/src/app/board-mobile-column.spec.ts`:
  - `%s: while a column is hidden, the footer offers only what can be done`（193 行目付近の `item` 期待文言）を「アイテム左端のハンドルは、検索・ラベルで絞り込んでいないときにドラッグで移動できます。」に更新する。
  - `mobile: with %s chosen, tells whether the items can move` を、`statusIds` のみ（`[]`, `[1]`, `[1, 2]`, `[1, 2, 3]`）では `canReorderItems() === true`・通常ヘルプ文言になるよう更新する。
  - 検索語（`query`）または既知ラベル（`labelIds`）絞り込み時は `canReorderItems() === false`・絞り込み中ヘルプ文言になり、`onItemDrop` が無視されることをテストする。
  - `statusIds: [1, 2]`（列 3 非表示）で、PC・モバイル双方で `canReorderItems() === true`・`canReorder() === false` となり、列 1 → 列 2 のドロップで `reorderItems` が `[1, 2]` のみ（非表示の列 3 を含まない）を送信することをテストする。
  - `free` レイアウトでも `statusIds: [1, 2]` のときに列 1 → 列 2 のドロップが動作することをテストする。
  - `onItemDrop` に非表示の移動元列・移動先列（列 3）が渡った場合に `reorderItems` が呼ばれないことをテストする。

### タスク 5: 検証
- `cd frontend && npm test` を実行して全件 PASS を確認する。
- `cd frontend && npm run build` を実行して成功を確認する。
