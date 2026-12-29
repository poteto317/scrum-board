# #445 プロジェクト削除の変更手順

1. projects.spec.ts で各行からの撤去と追加の隣への配置、全件権限なし、管理可能な1件と管理外の1件、残り1件、更新中を検証する。選択前、権限喪失・対象消失後の誤削除防止、再表示時の初期化を確認する。
2. projects.ts の ProjectsPage で最新の ProjectSession.projects から候補を算出し、選択を ID で管理する。projects.html と projects.css で追加と削除をまとめ、appModal とラベル付き select を使う。確定前に対象と可否を再確認し、従来の確認と削除処理につなぐ。閉じた後は描画を待ってボタンか見出しにフォーカスを戻す。
3. 同じテストで確認拒否、キャンセル、Esc、フォーカス、長押し、選んだ非アクティブIDだけの削除、409時の表示を確認する。frontend で npm test -- --watch=false と npm run build を実行し、模擬APIでPC幅と狭い画面を確認する。
4. 仕様と計画を文書コミットに、一覧からダイアログへの移行と回帰テストを機能コミットにまとめる。最新mainに合わせて scripts/security-checks.sh を実行する。
