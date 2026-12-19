# #360 フィルタ操作の順序変更計画

1. frontend/src/app/list-filter-bar.spec.ts で実テンプレートのクリアがラベル管理より先にあることを検証する。既存のクリアと管理の操作テストを残す（L-060）。frontend で npm test -- --watch=false --include=src/app/list-filter-bar.spec.ts の失敗を確認する。
2. 同ディレクトリの list-filter-bar.html でボタンを入れ替え、list-filter-bar.css の直下セレクタ3か所を移動先に合わせる。対象テストを再実行する。
3. frontend で npm test -- --watch=false と npm run build を実行する。Chromium で320〜1440pxのTab順・高さ・余白を含む折り返しを確認（L-1346）。実装とテストを一緒にコミットし、文書は別にする。
