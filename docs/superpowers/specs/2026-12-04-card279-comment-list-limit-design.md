# #279 コメント一覧を履歴と同じ LIMIT 方針にする

## 問題
`ListComments` が item の全件 ASC。履歴は LIMIT 50 + before。

## 方針
- 初回は **最新 50 件**（`created_at DESC, id DESC` で取り、応答の `comments` は FE 表示用に ASC へ並べ替えてよい）。51 件超では古い側は続き読み。
- HTTP `GET .../comments?before=` は履歴と同型: `before` 省略=最新ページ、正の comment id、当該 item に無ければ 400。`<=0`/非数/重複 query は 400。
- keyset は `(created_at, id)` より古い側。`LIMIT 51` → `{ comments, nextBefore }`（続き無しは常に 0）。
- 続き読み UI（「古いコメントを読み込む」ボタン）はスコープ内。無限スクロールは非ゴール。
- repo `ListComments`（AI 等）は直近 50 件 ASC（無制限禁止）。memory / 呼び出し側テストを更新。

## 非ゴール
WebSocket、無限スクロール専用 UI。

## 完了条件
上限/ページあり。OpenAPI 更新。FE 続き読み。ListComments 直近50。
