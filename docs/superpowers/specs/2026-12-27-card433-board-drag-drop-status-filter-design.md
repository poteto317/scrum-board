# カード #433 設計書: ステータス列を非表示にした状態でもボードでカードをドラッグ&ドロップできるようにする

## 背景・課題
- 現在のボード（`frontend/src/app/board.ts`）では、`canReorderItems` が `!this.filterActive()` を条件にしているため、**ステータス列のチェックを外して一部の列（例: `Close`）を非表示にしているだけでも**、カードのドラッグ&ドロップと上下矢印キーによる並べ替えがすべて無効になる。
- 一方、検索語（`query`）やラベル（`labelIds`）で絞り込んでいるときは、表示中の列内の一部のアイテムが隠れており、`PUT /api/items/order` の順序配列や CDK のインデックスが実際の列構成と食い違うため無効のままにする必要がある。
- `#433` の要件（ユーザー確認済み）: ステータス列を非表示にしている状態（`statusIds` のみによる絞り込み）でも、表示されている列どうしでカードをドラッグ&ドロップして該当ステータスへ移動（および列内並べ替え）できるようにする。

## 決めたこと
1. **列内のアイテムを隠す絞り込みを分離する**（`frontend/src/app/list-filter.ts`）
   - `columnItemFilterActive(filter: ListFilter, knownLabelIds: number[] | null = null): boolean` を追加する。
   - `filter.query.trim() !== '' || resolveKnownLabelIds(filter.labelIds, knownLabelIds).length > 0` を返す。
   - 既存の `listFilterActive` は先頭で `columnItemFilterActive(filter, knownLabelIds)` を呼び出し、残りの `statusIds` 判定をそのまま維持する。
   - バックログ画面（`frontend/src/app/backlog.ts`）は全ステータスが単一リストに並ぶため、`statusIds` 絞り込みでもリスト内アイテムが隠れる。したがって従来どおり `listFilterActive` を使い続ける。
2. **ボードのアイテム移動可否判定を切り替える**（`frontend/src/app/board.ts`）
   - `readonly itemFilterActive = computed(() => columnItemFilterActive(this.appliedFilter(), this.labelsSession.knownLabelIds()));` を追加する。
   - 既存の `filterActive` は残す（既存の外部・テスト参照や意味の互換性を保つ）。
   - `canReorderItems` の条件を `!this.filterActive()` から `!this.itemFilterActive()` に変更する。
   - 列の並べ替え（`canReorder`）は `#428` のとおり、隠れた列がある間は無効（`!this.hasHiddenColumns()`）のままにする。
3. **ドロップ時の防御チェック**（`frontend/src/app/board.ts`）
   - `onItemDrop(event, columnId)` の先頭付近で、`const visible = this.visibleColumns();` に対して移動元列（`previousColumnId`）と移動先列（`columnId`）の両方が含まれることを確認し（`if (!visible.some((c) => c.id === previousColumnId) || !visible.some((c) => c.id === columnId)) return;`）、ドロップ確定のタイミングでどちらかの列が非表示になっていた場合は無視する。
   - 移動元列・移動先列ともに表示列内の全アイテムが揃っているため、`buildItemOrderPayload(nextCards, affectedColumnIds(previousColumnId, columnId), ...)` は影響する 2 列（または同列の 1 列）の完全なアイテム集合を送り、非表示の列には触れない。
4. **ヘルプ文言・フッター文言と `free` レイアウト**
   - `card-drag-help` の条件は既に `!canReorderItems()` を参照しているため、ステータス列のみの非表示中は通常の移動案内が表示され、検索語・ラベル絞り込み中のみ「絞り込み中などのため移動できません」が表示される。
   - `frontend/src/app/board.html` の `.board-footer`（`@if (hasHiddenColumns())` 内）の文言は「アイテム左端のハンドルは、検索・ラベルで絞り込んでいないときにドラッグで移動できます。」に揃える。
   - `free` レイアウトでも `canReorderItems()` が同じ条件なので、表示列どうしの移動と位置更新が可能になる。

## 変更対象ファイル
- `frontend/src/app/list-filter.ts`
- `frontend/src/app/board.ts`
- `frontend/src/app/board.html`
- `frontend/src/app/list-filter.spec.ts`
- `frontend/src/app/board-mobile-column.spec.ts`

## 境界条件・エラー時の挙動
- `statusIds: []`（全列表示）: `itemFilterActive() === false` → 移動可。
- `statusIds: [1, 2]`（列 3 が非表示）: `itemFilterActive() === false`、`hasHiddenColumns() === true` → カード移動可、列移動不可。
- `statusIds: [1]`（列 1 のみ表示）: `itemFilterActive() === false` → 列内移動可、列移動不可。
- `query: 'foo'` または既知ラベル `labelIds: [7]`: `itemFilterActive() === true` → カード移動不可、`onItemDrop` は無視。
- `labelIds: [999]`（未知ラベルのみ、`knownLabelIds: [10]`）: `itemFilterActive() === false` → 移動可（`listFilterActive` と同じ扱い）。
- `knownLabelIds: null`（ラベル一覧読込中）かつ `labelIds: [7]`: `itemFilterActive() === true` → 安全側で移動不可。
- 保存中（`reordering()`）・モーダル表示中・プロジェクト切替中・レイアウト切替中: 従来どおり `canReorderItems() === false`。
- ドロップ時に `previousColumnId` または `columnId` が `visibleColumns()` に含まれない: 何も変更せず `return`。

## 反映するレビュー知見
- **L-001**: `canReorderItems()` が `false` のときや移動先列が非表示のとき、API を呼ばず早期 return する。
- **L-002**: 未知ラベル（`knownLabelIds` に無い ID）や非表示列を「全件表示」と誤判定しない（`resolveKnownLabelIds` と `visibleColumns()` チェックを再利用）。
- **L-040**: ドラッグ中にフィルタが変わって移動先列が消えた場合でも `onItemDrop` 側でガードする。
- **L-653**: 保存中ロック（`!this.reordering()` など）は変更せず維持する。

## 検証方法
- `cd frontend && npm test` で `list-filter.spec.ts` と `board-mobile-column.spec.ts` を含む全テストが成功すること。
- `cd frontend && npm run build` が成功すること。
- PC・モバイル双方で、`statusIds` のみによる絞り込み中にカード移動が有効かつ `reorderItems` が表示列のみを送信することを確認する。
