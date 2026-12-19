# #359 実装計画

各責務で先にテストを追加し、失敗と実装後の成功を確認する。各手順は実装とテストをまとめ、設計と計画を別コミットにする。

1. backend/internal/kanban の refined_handler_test.go で認証、4000文字境界、保存なし、AI失敗と利用制限を検証する。refined.go、refined_handler.go で既存処理を共有し handler.go、testdata/routes.golden.txt と README.md に POST /api/items/proofread を追加する。入力・出力は title、description。旧APIの保存と制限を維持する。go test ./internal/kanban -run 'Refined|Proofread|Routes' を実行。
2. frontend/src/app の api-item.ts、api.ts、api-requests.spec.ts で proofreadItem を接続する。project-ai-todo.ts と同specで、Todo列解決後に画像を除き、タイトルと本文全文を校正し、両方の結果で起票することを検証する。認証・認可失敗やスコープ変更時は作成しない。校正だけ失敗したら原文で一度だけ作成。画像のみ、添付失敗、起票失敗も検証（L-002、L-463）。
3. project-ai-chat.ts、同html・spec.ts で実行前の案内と成功・原文起票時の通知を接続し、実テンプレートからの作成と失敗時の入力保持を確認（L-060）。
4. backend で go test ./...、frontend で npm test -- --watch=false と npm run build を実行。テストで外部AIを呼ばない。
