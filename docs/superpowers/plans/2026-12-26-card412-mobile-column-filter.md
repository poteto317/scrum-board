# スマホ表示のステータス選択をチェックボックスに一本化する（#412）実装プラン

**Goal:** スマホ表示の「表示するステータス」のセレクトボックスを消し、絞り込みのステータスのチェックボックスで、描く列を決める。

**設計書:** `docs/superpowers/specs/2026-12-26-card412-mobile-column-filter-design.md`

**守ること:** PC 表示、`canReorderItems`、`cardLayout` の扱いは変えない。バックエンドは変えない。コミットは commit-ja の手順まで行わない。気をつける知見は L-460・L-472・L-154・L-459・L-1056。

ファイルの場所は、断りが無ければ `frontend/src/app/`。

## Task 1: 描く列を絞り込みで決め、セレクトボックスを消す

- 変更: `board-mobile.ts`、`board.ts`、`board.html`、`board.css`
- テスト: `board-mobile.spec.ts`、`board-mobile-column.spec.ts`

- [x] `board-mobile.spec.ts` に、次の関数の失敗するテストを書く。PC は選んでいても全列（同じ配列）、スマホは、空なら全列、一部なら選んだ列だけをボードの列の順（`[3, 1]` を渡しても 1、3 の順）、全部なら全列。

```ts
/** The columns drawn on the board: on a phone, only the ones chosen in the filter (all when none is). */
export function visibleBoardColumns<T extends { id: number }>(
  columns: T[],
  isMobile: boolean,
  filterStatusIds: readonly number[],
): T[] {
  if (!isMobile || filterStatusIds.length === 0) return columns;
  return columns.filter((c) => filterStatusIds.includes(c.id));
}
```

- [x] `board-mobile-column.spec.ts` を、セレクトボックスの代わりに絞り込みを確かめるテストに書き直す。`mount` に `statusIds`・`query`・`labelIds` を渡せるようにし、`listFilter` の応答に入れる。`matchMedia` の用意と片付けは残す。描いた列は `.kanban-column` の `data-column-id` で調べる。
  - PC: `statusIds: [2]` でも 3 列。自由配置の設定が効き、`.layout-toggle` がある。
  - スマホ: `select` が 1 つも無く、`.layout-toggle` も無い。選んでいなければ 3 列。
  - スマホ: `[1, 3]` で 2 列。画面の Todo と Done のチェックボックスを押して外すと 3 列に戻る。
  - スマホ: `[99]`（無い列）だけなら 3 列。文字の絞り込みだけ、ラベルの絞り込みだけなら 3 列。文字とラベルのテストでは、`listLabels` もそのラベルを返し、`filterActive()` が true であることも確かめる。
  - スマホ: `[1]` で `canReorderItems()` が false になり、`#card-drag-help` に「絞り込み中」が入る。`[1, 2, 3]` と、選んでいないときは true。
  - スマホ: 別の列へ移すと、両方の列の並びを保存する（レビューで追加）。
  - 幅が変わると、PC とスマホの描き方が切り替わる（レビューで追加）。
  - スマホ: `.board-scroll` の `aria-label` が設計書の文と同じで、移動できるときの `#card-drag-help` も設計書の文と同じ。
  - いまの「keeps persisted free cardLayout while mobile forces pack UI」は、`mobileBoardColumnId` を外して残す。「blocks live refresh while settingsSaving」は、条件式を書き写しただけで本体の誤りを見つけられないので、実際にポーリングが止まることを見るテストにして `board-card-drag-live-refresh.spec.ts` へ移す。セレクトボックスだけのテストは消す。
- [x] 落ちることを確かめる: `cd frontend && npx ng test --watch=false --include src/app/board-mobile.spec.ts --include src/app/board-mobile-column.spec.ts`
- [x] `board-mobile.ts` に `visibleBoardColumns` を足し、`BOARD_MOBILE_MAX_PX` と `boardMobileMediaQuery` のほかを消す
- [x] `board.ts`
  - `visibleColumns` を `visibleBoardColumns(this.data().columns, this.isBoardMobile(), this.appliedFilter().statusIds)` にする
  - `selectedMobileColumnId` と `onMobileColumnChange` を消す
  - `applyBoardMobileSettings(r.body)` の 3 か所を `normalizeBoardData(r.body)` にする
  - `withResolvedMobileColumnId(x)` の 4 か所を `x` にする
  - `connectedLists` のスマホの制限を消し、別の列へも移せるようにする（レビューで追加。設計書の「カードの移動」）
  - `isFreeLayout` のコメントの「mobile 1-column mode」を「the mobile view」に、`board-mobile.ts` の「Board mobile 1-column mode breakpoint」を「Mobile board breakpoint」にする
- [x] `board.html`
  - `.mobile-column-select` のラベルを消し、`@if (!isBoardMobile())` で自由配置だけを囲む
  - `card-drag-help` と `.board-scroll` の `aria-label` を設計書の文にする
- [x] `board.css` の `.mobile-column-select` の 2 つの規則を消す
- [x] 消した関数を使うファイルが Task 2 まで残り、型の検査が通らないので、テストは Task 2 の後にまとめて通す

## Task 2: 保存していた選択のコードを消す

- 削除: `board-mobile-settings.ts`、`board-mobile-settings.spec.ts`
- 変更: `models.ts`、`board-data.ts`、`api-board.ts`、`board-layout-switch.ts`、`board.ts`（`layoutSwitchDeps` の型）、`project-session.ts`（コメント）、`docs/openapi.yaml`、`README.md`

- [x] `BoardSettings`、`patchBoardSettings` の引数と本文、`LayoutSwitchDeps`、`layoutSwitchDeps` から `mobileBoardColumnId` を消す。`patchBoardSettings` のコメントの「and the mobile column are its own」を「is its own」に直す
- [x] `normalizeBoardSettings` から `mobileBoardColumnId` の行を消す（`...raw` で始まるので、サーバーの値はそのまま残る。L-459）
- [x] `docs/openapi.yaml` の説明を「以前の画面が、携帯の幅で最初に開く列に使っていた設定。いまの画面は使わない。対象のプロジェクトの列の id だけを指定できる」にする
- [x] `README.md` の 8 行目と 27 行目の設定の列挙から「携帯の画面で最初に開く列」を外す。56 行目は移行の事実なので残す
- [x] `project-session.ts` のコメント「Board layout and mobile-column saves」を「Board layout saves」にする
- [x] テストを直す
  - `api-requests.spec.ts`: 本文と期待値から `mobileBoardColumnId` を外す
  - `api.spec.ts`: 「patches board settings with mobileBoardColumnId only」を消す。ほかの応答の例からも外す
  - `board-data.spec.ts`: 整数にするテストは `activeProjectId: 3.9` で確かめ、未定義の項目を落とすテストと分ける
  - `models.spec.ts`: 「keeps mobileBoardColumnId through normalize」を消す（知らない項目を残すテストは、次のテストにある）
  - `board-cached-return.spec.ts`: 「falls back to Todo on mobile…」と「saves the chosen mobile column into the cache」を消す。切替中とキャッシュ表示中の 2 つのテストの `onMobileColumnChange` は、データの `cardLayout` を `'free'` にして `board.onCardLayoutToggle(false)` に替える（`true` だと先に `reorderItems` で失敗し、設定を送らないことの確認が空振りになる）。テスト名の「change the mobile column」も直す。`it.each(['mobile', 'layout'])` は layout だけにする
  - `board-project-switch.spec.ts`: 「starts a switch with」から `mobileBoardColumnId` を外す
- [x] `grep -rn 'mobileBoardColumn\|MobileColumn\|mobile-column\|1-column' frontend/src` が 0 件になることを確かめる
- [x] 全件のテスト（`npm test -- --watch=false`）と本番用のビルド（`npm run build`）を通す

## Task 3: 画面で見る

- [x] 使い捨ての環境（本番のデータに触れない）で、幅 375px のとき: セレクトボックスが無い、全列が縦に並ぶ、チェックでその列だけになる、外すと戻る、横にはみ出さない、カードを別の列へドラッグすると移って保存される
- [x] 幅 1280px のとき、列の並びと「自由配置」が変わらない
- [x] 見た結果を `docs/verification.md` に #412 の節として書く
