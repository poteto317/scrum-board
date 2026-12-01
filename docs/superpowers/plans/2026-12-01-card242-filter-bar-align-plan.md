# #242 絞り込みバー縦中央揃え — プラン

設計: `docs/superpowers/specs/2026-12-01-card242-filter-bar-align-design.md`

## Tasks
- [x] `list-filter-bar.css` で入力・管理・クリアに min-height / inline-flex / padding を揃える（`.list-filter > .secondary` のみ上書き）
- [x] statuses fieldset: margin/padding/border 0 維持＋`align-items: center`
- [x] 他画面の `.secondary` を変えないことをセレクタで担保
