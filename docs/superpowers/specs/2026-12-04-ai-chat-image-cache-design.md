# Design: AIチャット画像 Cache-Control を添付と揃える（#271）

## 背景

チャット画像 content は `private, max-age=3600` のみで Vary 無し。ログアウト／ユーザー切替後も最大約1時間ブラウザキャッシュから再表示され得る。アイテム添付は #179 で `private, no-cache` + `Vary: Cookie, Authorization` + ETag 再検証に揃えている。

## 目的

`GET .../ai-chat-images/{id}/content` のキャッシュ方針を添付と同型にする。

## 決めたこと

1. `Cache-Control: private, no-cache`、`Vary: Cookie, Authorization`、ETag（`"<id>-<byteSize>"`）を `setAttachmentCacheHeaders` / `etagMatches` で付与（200/304 のみ）。既に使っている `setAttachmentContentDeadlines` はそのまま。
2. `If-None-Match` 一致時は 304（本文なし）。権限（`projectChatScope`）と所有者 Get は 304 前。Get は現状メタ＋バイトを同時取得するため、304 でも DB 読取は発生する（添付の「blob 省略」までは同一ではなく、HTTP キャッシュ再検証が目的）。
3. 401（未ログイン）・404（他人・不存在）などエラーには添付キャッシュヘッダを付けない。
4. OpenAPI の本ルートに添付 content と同型の If-None-Match / 200・304 ヘッダ記述を追記する。
5. 知見: L-1121（権限確認後の 304）、#179 添付キャッシュ。

## 受け入れ

- [x] チャット画像 GET の Cache-Control / Vary が添付定数と一致（200/304）
- [x] ETag 一致で 304、不一致は 200。匿名+ETag は 401 かつ添付キャッシュヘッダ無し
- [x] 不存在/他人 + If-None-Match は 404・添付キャッシュヘッダ無し
- [x] OpenAPI に 304 / キャッシュヘッダがある
