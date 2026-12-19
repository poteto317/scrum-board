# 全プロジェクトのTodo件数 実装計画

Angularのヘッダー部品とGoの認証済み集計APIを分離する。全ボードの取得は不要。

1. backend/internal/kanban の todo_count_test.go に未認証、全プロジェクト、権限、非Todo、削除・アーカイブ、0件、列なし、取得失敗のテストを先に追加。model.go の Repository に CountVisibleTodo(context.Context, ItemSearchViewer) (int,error) を追加し、MySQLとテスト用memoryRepoで実装する。resolveTodoColumnID と itemSearchViewSQL を再利用。handler.go に GET /api/todo-count を登録し、no-store と {count:number} を確認。docs/openapi.yaml を同期。go test ./... と python3 scripts/check-openapi-routes.py で確認。
2. frontend/src/app の専用部品とテストを追加。HttpClientのGETと書き込み成功通知、表示中30秒間隔、復帰を組み合わせ、認証主体変更・破棄時と再取得の際に古い購読を解除。初回・エラー・再取得・0件・古い応答・ログアウト・書込失敗・非表示中のポーリング停止をテスト（L-002、L-1594）。
3. app.html とスタイルで共通ヘッダーのプロジェクト選択の左に配置。読み上げ名、狭幅と通常幅、ログイン画面での非表示を確認。npm test -- --watch=false と npm run build で検証。
