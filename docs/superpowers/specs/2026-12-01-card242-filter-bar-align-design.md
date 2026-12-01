# #242 絞り込みバー縦中央揃え — 設計

## 目的
一覧フィルタバーで、タイトル入力・列チェック・「ラベル管理」・「クリア」の垂直中心を揃える。

## 現状
- `.list-filter` は `align-items: center` だが、入力（padding 7px）・管理ボタン（3px 9px / 12px）・`.secondary` クリア（10px）で高さが違う
- 見た目上、管理・クリアが中心線からずれる

## 方針
1. バー内の操作コントロール（入力・管理・クリア）を同じ `min-height` と `inline-flex` + `align-items: center` に揃える
2. 管理ボタンの padding / font を入力に近づける。クリアは `.list-filter .secondary` でバー専用に上書き（他画面の `.secondary` は触らない）
3. 列チェックは min-height 対象にせず、fieldset の余白 0＋`align-items: center` でバーの中心線に乗せる

## 受け入れ
1. ボード／バックログのフィルタバーで、タイトル入力・列チェック行・ラベル管理・クリアの垂直中心が揃って見える（ラベル pill 自体の高さ統一は非ゴール）
2. 他画面の `.secondary` 見た目は変えない（バー直下のクリアのみ上書き）
