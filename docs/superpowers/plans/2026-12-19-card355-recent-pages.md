# #355 最近開いたページの実装計画

frontend/src/app 内のAngular実装。各責務は対応テストとまとめ、下記順でコミットする。設計・計画は別コミット。

1. recent-pages.ts と recent-pages.spec.ts で root の RecentPages を作る。AuthSession の認証済みユーザーIDを基準に状態を分離。enabled() と setEnabled(boolean) に表示の読み書きを集約し、ユーザー別localStorageが使えない場合も動作（L-476）。record(url: string, projectId: number) で既知のルートを正規化。forProject(projectId: number | null) で {path:string,label:string,projectId:number} の配列を返す。重複を除き先頭5件。動的IDは正整数限定、projectが明示され不一致なら他プロジェクトに記録しない。app.routes.tsの実ルート網羅テスト（L-714）、ユーザー・プロジェクト切替、ログアウト、再訪、上限、永続化、保存失敗を検証する。
2. app.ts/html/css と app.spec.ts で既存NavigationEndと初期化・切替完了を利用、認証済みで安定したプロジェクトのみ記録（L-040）。お気に入りの下に展開中かつ有効ならリスト。リンクはrouterLinkと必要なprojectクエリに限定。sidebar-history-menu.ts とテストで右クリックの切替を実装。リンクの標準操作維持、画面内配置、Esc・外側・選択・遷移の後始末、キーボード操作とフォーカスも確認（L-877）。実際のappテンプレートで履歴、リンク、折り畳み、オフ時の再表示を検証（L-060）。
3. settings.ts/html と settings.spec.ts で同じ RecentPages に設定を配線。一般ユーザーにも利用できるチェックボックスの双方向同期を検証する。
4. 各責務で frontend から npm test -- --watch=false --include=src/app/<対象>.spec.ts （対象は上記spec名）を実装前後に実行。最終的に npm test -- --watch=false と npm run build、Chromiumで実画面遷移と両経路の切替確認。
