# AI に聞くを開いていてもハンバーガーメニューを表示する（#372）

## 原因

`.app-header` は `position: sticky; z-index: 5` で重なりの文脈を作る。中のメニュー（`.header-menu-popover`）の `z-index` は、この文脈の中でしか比べられない。AI チャットのドックは `.ai-chat-fab-root`（`position: fixed; z-index: 13`）の中にあり、ヘッダーより前面に描かれる。メニューはヘッダーの下へ開くため、ドックと重なる部分が隠れる。プロジェクトの選択一覧（`.project-select-list`）も同じ構造。

## 変更

`app.css` に次を足す。ヘッダーの中の一覧が開いている間だけ、ヘッダーをドックより前面にする。

```css
/* Lift the header above the AI chat dock (z-index 13) only while one of its lists is open (#372). */
.app-header:has(.header-menu-popover, .project-select-list) {
  z-index: 14;
}
```

## 採らなかった案

- ドックの `z-index` を下げる: ドックと FAB はモーダル（`z-index: 10`）より前面にあり、その挙動まで変わる。
- ヘッダーの `z-index` を常に上げる: ヘッダーがモーダルの背景より前面になる。

## テスト

- `frontend/scripts/check-dialog-modal-open-css.mjs` に、この規則の `z-index: 14` が `.ai-chat-fab-root` より大きいことの検査を足す。
- 全体の CSS を読み込んだ静的 HTML をヘッドレス Chrome で撮影し、メニューがドックより前面に出ることを確かめる。jsdom は重なりを計算しないため、単体テストの対象外。
