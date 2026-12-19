# #353 スクリーンショット貼り付けの実装計画

Angular のページでイベントの受信位置を限定し、子の添付経路を再利用する。仕様は同名の設計書を参照。

1. frontend/src/app/ai-chat-page.spec.ts の setup で実テンプレートの「戻る」、見出し、入力欄に bubbles と cancelable を有効にした paste を送る。L-285 に従い Event に clipboardData を付け、PNG、文字、表計算、処理済み、Todo、送信中の既定動作と添付回数を確認。縮小や送信をモックし非同期処理を待つ。既存の入力欄は送信中の挙動を維持する。
2. cd frontend で npm test -- --watch=false --include=src/app/ai-chat-page.spec.ts を実行し初期位置の失敗を確認。
3. ai-chat-page.ts に viewChild(ProjectAiChat) を用意し ai-chat-page.html の戻ると見出しの paste から子の onComposePaste(event: ClipboardEvent, fromHeader = false) に true を渡す。子の project-ai-chat.ts で処理済み・Todoを除外、ヘッダーだけ imageAttachLocked と isImageAttachmentType による画像確認を追加。既存 clipboardFilesToAttach と attachImages を使用。L-442 に従い処理対象のみ既定動作を止める。
4. 同じテストを再実行し成功を確認。frontend で npm test -- --watch=false と npm run build を通し、モックAPIのChromiumでPNGのPOSTとプレビューが1操作につき1件増えることを確認する。
5. 受信位置と貼付判定の実装・回帰テストは一緒にコミットする。設計と計画は別コミットにまとめる。
