# カード全体の長押しでドラッグする 実装プラン（#457）

**Goal:** ハンドルを無くし、指ではカードのどこを長押ししてもドラッグできるようにする。
**設計書:** `docs/superpowers/specs/2027-01-02-card457-long-press-card-design.md`
**検証:** `cd frontend && npm test && npm run build`
**知見:** L-783（指のスクロール）、L-785（フォーカス・キー・`aria-describedby` はリンク）、L-780、L-761、L-828

## Task 1: テストを新しい仕様にする（先に失敗させる）

パスは `frontend/src/app/`。

- [x] `board-touch-drag.spec.ts`
  - 冒頭の説明を「マウスも指も本文（`.task-card-body`）から。指は 200ms の長押し」に直す。
  - `handleTargets` を消し、`bodyTargets`（`.task-card-body`・`.task-card-body h3`）で、マウスの 8px 開始と、指の長押し後の開始を確かめる。
  - 速いスワイプでは、本文でも `started` が呼ばれず `touchmove` が `defaultPrevented` にならない。
  - `.copy-card-link`・`.copy-command-button`・`.task-card`・開いたコマンドのメニューの項目は、マウスでも指の長押しでも始まらない。
  - 絞り込み中と Ctrl 付きは、本文から始まらない。
  - `.card-drag-handle` が無い。
- [x] `board-card-structure.spec.ts`・`board-cdk-wiring.spec.ts`・`board-card-drag-live-refresh.spec.ts`・`board-card-reorder-state.spec.ts`・`board.spec.ts`・`drag-change-detection.spec.ts`: ボードの `.card-drag-handle` を `.task-card-body` に置き換える。ハンドルの数（本文の 1 つだけ）、名前（リンクに `aria-label` は付けない）、`aria-describedby` と矢印キーがリンクにあること、並べ替え後のフォーカスが本文に戻ることに合わせる。「本文の矢印キーでは動かない」という前提のテストは、「コピーのボタンの矢印キーでは動かない。本文では動く」に直す。
- [x] `contextmenu`: `new PointerEvent('contextmenu', { pointerType: 'touch' })`（jsdom に `PointerEvent` が無ければ、`MouseEvent` に `pointerType` を定義する）が `defaultPrevented` になり、`mouse` と、移動できない間の `touch` はならない。`board-touch-drag.spec.ts` に足す。
- [x] `board-mobile-column.spec.ts`: 案内の全文を新しい文言にする。
- [x] `npm test` を実行し、新しい期待が失敗することを確かめる。

## Task 2: 実装

- [x] `board.html`: `.card-drag-handle` のボタンを消す。`.task-card-body` に `aria-describedby="card-drag-help"`、`(keydown)="onItemKeydown($event, column.id, cardIndex)"`、`(contextmenu)="onItemContextMenu($event)"` を付け、`(touchstart)="$event.stopPropagation()"` を消す。案内の文言を直す（4 行・6 語句。「左端のハンドル（を）長押し」→「アイテム（を）長押し」、「ハンドルで／ハンドルの上下矢印キー」→「アイテムにフォーカスして上下矢印キー」）。ボード下の文は「上詰め配置ではアイテムにフォーカスして上下矢印キーでも並べ替えられます。」。
- [x] `board.ts`:

```ts
  /** A long press is the drag: keep the browser's link menu (Android) from opening over it. A right click keeps it. */
  onItemContextMenu(event: MouseEvent): void {
    const { pointerType } = event as PointerEvent;
    if (this.canReorderItems() && (pointerType === 'touch' || pointerType === 'pen')) event.preventDefault();
  }
```

  `focusItemAfterRender` のセレクタを `.task-card-body` にする。`onItemKeydown` のコメントを「本文のリンクに付ける。矢印キーだけを扱う」に直す。
- [x] `frontend/src/styles.css`: `.task-card-body` の `touch-action` のコメントを直し、次を足す。

```css
/* While cards can be moved, a long press drags: no iOS link preview over it. */
.task-card:not(.cdk-drag-disabled) .task-card-body {
  -webkit-touch-callout: none;
}
```

- [x] `npm test && npm run build` が通ることを確かめる。

- [x] `onItemBodyMouseDown` で、移動できる間は `preventDefault` する（マウスで触ったカードにフォーカスを残さない。後の矢印キーで並べ替わらないように）。`board-touch-drag.spec.ts` で確かめる。

## Task 3: 文書と実ブラウザーの確認

- [x] `README.md`（ドラッグの行）と `docs/verification.md`（開始領域、コピーのボタンと矢印キー、タッチの項目）を直す。
- [x] 本番用ビルドを、モックの API と Chrome のタッチのエミュレーションで確かめる: 本文の `touch-action` の計算値が `auto`、スワイプでページがスクロールしカードは動かない、長押しして別の列へ落とすと `PUT /api/items/order` が 1 回、短いタップで詳細、マウスのドラッグとクリック。指とマウスのドラッグの後に URL が変わらない（L-780）。
