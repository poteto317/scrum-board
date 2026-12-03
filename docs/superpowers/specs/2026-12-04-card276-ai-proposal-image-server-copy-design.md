# #276 AI提案画像のサーバコピー — 設計

**背景:** #248 はクライアント往復添付。本カードでサーバコピーに置換。

## 決めたこと
1. `POST …/attachments/from-ai-chat-images` 本文 `{imageIds}`。サーバが `description` 添付として Put（field は API に出さない既定）。item_create 適用後のみ。項目編集可＋project×user 画像。
2. FE は ID のみ。slot 503 は全件失敗扱い。
3. `{attached,failed}`。作成と添付失敗の分離・チャット画像残存・複数枚は #248 継承。一括アトミック非ゴール。
4. OpenAPI 更新。

## 受け入れ
- クライアントが画像バイトを往復させない。
- 部分失敗・編集権限・画像残存の既存意味を維持。

## 知見
- L-001 作成成功と添付失敗分離 / L-044 枚数上限は normalizeProjectChatImageIDs。
