# #345 コピー通知の配置修正 実装計画

**Goal** 上部の選択ボタンとコピー結果を同時に読めるようにする。
**Architecture** Angular の共有 CSS だけで配置を変え、既存の Node CSS 検査で退行を防ぐ。テンプレート、タイマー、aria-live は変更しない。
**Tech Stack** Angular、CSS、Node、Chromium

## タスク1 通知を下中央に固定する

- [x] frontend/scripts/check-dialog-modal-open-css.mjs で readCss と withoutAtRuleBlocks を使い、ruleDeclares(css, '.copy-feedback-banner', prop, value) で position fixed、top auto、bottom calc(16px + env(safe-area-inset-bottom, 0px))、pointer-events none を要求する。frontend で npm run test:css-contract が旧位置で失敗することを確認する。
- [x] frontend/src/app/copy-feedback-banner.css に上記を設定する。left と transform は維持し、margin-inline を削除する。width: max-content と既存の max-width、border-box、テキストの overflow-wrap: anywhere で左右に余白を残す。
- [x] npm test -- --watch=false と npm run build が成功することを確認する。祖先の transform 等を調べる（L-586）。実際の CSS を使った Chromium で 320×568、768×1024、1440×900 の成功通知と選択ボタンの矩形を比較し、通知がボタンより下、左右16px以上、中央、長文でも内容のはみ出しなしを確認する（L-1346）。
- [x] 後続の commit-ja で CSS と検査を同じコミットにまとめる。設計と計画は別に記録する。
