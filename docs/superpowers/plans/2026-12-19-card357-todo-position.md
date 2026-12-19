# #357 Todo件数の位置変更計画

1. frontend/src/app/app.spec.ts の実テンプレートで認証時の件数の一意性とユーザー表示の直前への配置を検証し、ログイン画面の非表示も維持する（L-060）。frontend で npm test -- --watch=false --include=src/app/app.spec.ts を実行して旧配置による失敗を確認する。
2. frontend/src/app/app.html で認証条件ごと件数を .header-trailing の .header-end 直前へ移し、frontend/src/app/project-switcher.html の不要な投影を外す。同じテストの成功を確認する。
3. frontend で npm test -- --watch=false と npm run build を実行する。Chromium で幅320〜1440px（680/681、1100/1101含む）、長い表示名で余白込みの隣接、中央配置、操作部品の重なりと横あふれを検証する（L-1346）。必要なら frontend/src/app/app.css で幅を調整し再検証する。
4. 実装と対応テストをまとめ、設計と計画を別コミットにする。
