# チケットの本文検索 実装計画

GoとAngularの境界を POST /api/item-search に固定する。リクエストとレスポンスの定義は設計書参照。

1. backend/internal/kanban の既存 SearchProjectItems に番号一致を無効化できる指定を加え、コメントを含む部分一致ANDと権限条件を再利用。検索APIを登録し、空入力は0件、不正IDと上限超過は400、非認証は401、最大21件取得し20件超ならhasMore。revision_bump除外、routes.golden.txt、docs/openapi.yaml を更新。メモリとMySQLで4項目、複数語、ワイルドカード、数値、他プロジェクト、アーカイブ、削除と権限、上限、既存AI検索の回帰を検証。
2. frontend/src/app/item-search.ts/html/css の ItemSearch（app-item-search）でヘッダーボタンとダイアログを実装。AuthSession と ProjectSession で対象を確認し HttpClient で POST。L-1594に従い待機中から購読を解除、入力と結果を切替時に消去。L-002に従い初期・検索中・失敗・空結果を区別。L-159に従いshowModal、入力フォーカスとEscape、候補リンクでの遷移を確認。専用specで250ms待機、IME、入力消去、遅延応答、切替、権限主体変更、失敗、件数超過とプロジェクト付き遷移をテスト。
3. app.ts/html/css で共通ヘッダーに組み込み、api-write.interceptor.ts で検索を通知対象外とし回帰検証。各工程でテストを先に追加。go test ./...、go vet ./...、python3 scripts/check-openapi-routes.py、npm test -- --watch=false、npm run build、Chromiumで狭幅・通常幅を確認。
4. 検索中に閉じて再表示し、古い応答が出ないことを確認。Tab→Enterの候補遷移で閉じること、Escapeで起動ボタンに戻ることを検証。
