# ボードのカードを本体を掴んでドラッグできるようにする 実装プラン（#455）

**Goal:** マウスでカードの本文を掴み、別の列へ落としてステータスを変えられるようにする。
**設計書:** `docs/superpowers/specs/2027-01-02-card455-drag-card-body-design.md`
**検証:** `cd frontend && npm test && npm run build`
**知見:** L-780、L-783、L-785、L-761、L-828、L-793

## Task 1: 本文からのドラッグ

- [x] `frontend/src/app/board-touch-drag.spec.ts`（先に失敗を確かめる）
  - マウスで始まる対象に `.task-card-body` と `.task-card-body h3` を足し、始まらない対象を `.task-card`・`.copy-card-link`・`.copy-command-button` にする。
  - 8px のしきい値のテストを、ハンドルと本文の両方で行う。
  - 指の長押しで始まらない対象に `.task-card-body h3` を足す（`.task-card-body` は残す）。
  - 検索で絞り込んでいるとき、本文からマウスで始まらないテストと、Ctrl を押しながらでは始まらないテストを足す。絞り込み中の本文の `mousedown` は `defaultPrevented` が `false` のまま（標準のリンクの操作を止めない）。
  - ファイル先頭の説明のコメントを直す。
- [x] `frontend/src/app/board-card-structure.spec.ts`: ハンドルの登録の確認を、カードごとに「ハンドル」と「本文」の 2 つにする。
- [x] `frontend/src/app/board.html`: `<a class="task-card-body">` に `cdkDragHandle`、`[cdkDragHandleDisabled]="!canReorderItems()"`、`(touchstart)="$event.stopPropagation()"`、`(mousedown)="onItemBodyMouseDown($event)"` を付ける。
- [x] `frontend/src/app/board.ts`: `onItemBodyMouseDown(event: MouseEvent): void` は、`ctrlKey` 付きのときだけ `stopPropagation` する。テンプレートの式で `&&` を使うと `false` を返し、Angular が `preventDefault` するので、値を返さないメソッドにする。

- [x] `frontend/src/styles.css` の `.task-card-body` に `touch-action: auto !important;`（理由のコメントも）。CDK が有効なハンドルにインラインの `touch-action: none` を付けるため。
- [x] `frontend/scripts/check-dialog-modal-open-css.mjs` の `styleChecks`: 本文の `touch-action: auto !important` を、`!important` まで含めて確かめる（`npm test` で動く。jsdom のタッチのテストでは、消えても気づけない）。
- [x] `frontend/src/app/item-order.ts` のしきい値のコメントを「マウスはハンドルと本文、指はハンドルだけ」に合わせる。
- [x] `frontend/src/app/board-cdk-wiring.spec.ts`: ハンドルの数 3 を 6 にし、無効の確認が本文にも掛かるようにする。

## Task 2: 案内と文書

- [x] `frontend/src/app/board.html` の `#card-drag-help`（2 か所）とボード下の説明（2 か所）を、設計書の全文にする。`board-mobile-column.spec.ts` の全文の比較（195・197・281 行）も直し、自由配置の `#card-drag-help` の全文を比べるテストを足す。
- [x] `README.md` の機能の説明、`docs/verification.md` の「アイテムのドラッグ開始領域の限定」「コピーボタン」「タッチ」の項目。

## Task 3: 実際のブラウザーでの確認

- [x] 本番用ビルドをモックの API で配り、Chrome で次を確かめる: 本文から別の列へのドラッグ（`PUT` が 1 回、URL が変わらない）、空の列へのドラッグ、同じ列での並べ替え、自由配置で本文から別の列へ動かせること、ハンドルからのドラッグ、短いクリックでの遷移、本文の `touch-action` が `auto` で本文からのスワイプでスクロールし、カードは動かず `PUT` も出ないこと、標準のリンクのドラッグが起きないこと。

## Task 4: 自由配置の不具合（Task 3 で見つかった）

- [x] `frontend/src/app/board-free-layout.spec.ts`: 先頭でないカードの別の列への移動と、実際のマウスのイベントでの縦の移動のテスト（先に失敗を確かめる）。
- [x] `frontend/src/app/board.ts`: 自由配置は並びの食い違いの確認より前で分ける。高さは、元の `offsetY` に `distance.y` を足して求める。
- [x] `frontend/src/app/board-layout-y.ts`: 使わなくなった `computeFreeOffsetY` と `pointerClientY` を消す。

## 確認の記録（2027-01-02）

- 本番用ビルドとモックの API、ヘッドレスの Chrome で、Task 3 の項目を確かめた。本文からのドラッグの後に `click` は 0 件、標準のリンクのドラッグも 0 件だった。
- 自由配置の既存の不具合 2 件（列の先頭でないカードを別の列へ移せない、縦に動かした高さが保存されない）が見つかったので、Task 4 を足して直した。直した後、120px 下げると `offsetYs` が 120 になり、ドラッグ中にページを 200px スクロールしても見た目と同じ高さ（420）で保存されること、2 枚目のカードを別の列へ移せることを、同じ方法で確かめた。
