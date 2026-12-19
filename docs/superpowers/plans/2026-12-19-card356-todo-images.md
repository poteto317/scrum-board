# #356 Todo画像の実装計画

frontend/src/app が対象。設計書は同名の仕様を参照。各項と対応テストを一緒にコミットし、設計・計画は別コミット。

1. project-ai-todo.ts と project-ai-todo.spec.ts に createChatTodoWithImages(api, projectId, text, imageIds: number[], isCurrent) を追加する。既存 createChatTodo を使い、画像だけならタイトルを「画像付きTodo」とし説明文は空。作成後にスコープ確認、画像ありの場合だけ attachmentsFromAIChatImages(item.number, imageIds, projectId) へ switchMap し Observable<{item: Item, failed: number}> を返す。コピーだけの例外は全枚数失敗として返す。文字のみ、画像のみ、複数、部分失敗、通信エラー、作成失敗、切替時の中断を検証（L-051,040）。
2. project-ai-chat.ts と project-ai-chat.spec.ts、ai-chat-page.spec.ts で Todo の paste・添付制限を解除。切替ロックと作成可否を分離。画像IDを渡し、完了時は clearPendingImages と通知、作成失敗なら入力保持。既存のスコープ解除を維持。#353 のTodo除外テストを要件に合わせて貼付成功へ更新。実DOMの貼付、AI枠切れ、送信なし、再入防止・ボタン・Enter、失敗時の表示とURL解放を検証（L-060,1619）。
3. description-blocks-editor.ts/html/css と同 spec で説明の添付一覧に、本文未参照の description 画像のみサムネイルと原寸リンクを表示する。既存の parseDescriptionLinks、attachmentContentPath、画像MIME判定を利用し projectId を明示。チケットやプロジェクト切替時は旧リストを消して古い購読を解除。重複、他フィールド、遅延応答、URLを検証（L-040）。
4. 各項で frontend から npm test -- --watch=false --include=src/app/対象名.spec.ts を修正前後に実行し失敗と成功を確認。全体は npm test -- --watch=false、npm run build と Chromium モックによる貼り付け・Todo作成・画像コピーの確認。既存Goの TestCreateAttachmentsFromAIChatImages も実行。
