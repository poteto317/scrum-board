# ボードの Done を更新日時の新しい順に並べるプラン（#432）

設計: [2026-12-27-card432-done-sort-updated-design.md](../specs/2026-12-27-card432-done-sort-updated-design.md)

気をつける知見: L-472（表示の順と保存した順のずれ）

各項目で、先にテストを書いて落ちることを見る。

- [x] `frontend/src/app/item-order.ts` に `sortByUpdatedDesc(items: readonly Item[]): Item[]` を足す。`Date.parse` の値の降順、読めない日時は最後、同じなら id の降順。Done へ移したアイテムの仮の更新日時を返す関数 `updatedAtAfterAll(items, now)` も足す（`now` と、`items` の最も新しい更新日時の 1 ミリ秒後の遅い方を、ISO 形式の文字列で返す。読めない日時は除く。`items` は移動先の Done のアイテム）。テストは `item-order.spec.ts`。端末の時計が遅れている場合も確かめる。
- [x] `frontend/src/app/done-sort-storage.ts` に `readDoneSortUpdated(storage?)` と `writeDoneSortUpdated(on, storage?)` を足す。形は `sidebar-collapse-storage.ts` に合わせる。テストは `done-sort-storage.spec.ts`。
- [x] `frontend/src/app/board.ts`
  - `doneSortUpdated`（signal。初期値は保存した設定）と `toggleDoneSort()`。押せる条件は `canToggleDoneSort`（ドラッグ中でなく、移動の保存中でも、配置の切り替えの処理中でもない）。
  - `updatedSortColumnId`（computed）: 新しい順で並べる列の id。無ければ `null`。設定が入っていて、表示が自由配置（`isFreeLayout()`）でも切り替えの処理中（`layoutSwitching`）でもなく、名前が Done の列があるときに、その id になる。以下、この id の列を「新しい順の列」と書く。
  - `grouped` は、新しい順の列だけ `sortByUpdatedDesc` で並べる。
  - `onItemDrop`: 移動元と移動先が同じ列で、それが新しい順の列なら、読み上げだけで終える（ほかの列と自由配置の動きは変えない）。番号の読み替えと仮の更新日時は、`item-order.ts` の `applyItemDropWithUpdatedSort` にまとめる。移動元が新しい順の列なら、保存した順での番号を id から求める。移動先が新しい順の列なら、番号を 0 にし、動かしたアイテムの `updatedAt` を仮の値（`updatedAtAfterAll`）にする。読み上げの番号は 1 になる。
  - `onItemKeydown`: 新しい順の列では、上下の矢印キーで読み上げだけを行う。
  - `measurePackOffsetsAsItems`: 測る前に `ChangeDetectorRef` の `detectChanges()` で描き直す。既存のテストに `new Board()` で作るものがあるので、`inject(ChangeDetectorRef, { optional: true })` にする。
- [x] `frontend/src/app/board.html`: Done の見出しにボタンを足す（自由配置では出さない）。`cdkDropListSortingDisabled` に新しい順の列を足す。ハンドルの `aria-label` から、新しい順の列では上下の矢印キーの説明を外す。`#card-drag-help` に、移動できる状態で新しい順の列があるときだけ 1 文足す（既存のテストが説明文の全体を比べている）。
- [x] `frontend/src/app/board.css`: ボタンが 2 つ並ぶときの余白と、押した状態の色。
- [x] `frontend/src/app/board-done-sort.spec.ts` に、設計の「テスト」の「ボード」「ボードの移動」「自由配置への切り替え」の項目を書く。自由配置への切り替えは、`onCardLayoutToggle(true)` を呼び、測る時点の DOM のアイテムの順が `position` の順であることを見る。
- [x] `README.md` の機能の一覧に 1 行足す。
- [x] 実際の画面で確かめ、結果を `docs/verification.md` に書く。画面の全テストと本番用のビルドを通す。
- [x] コミットの後に `./scripts/security-checks.sh` を通す。
