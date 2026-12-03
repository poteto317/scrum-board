# #278 アーカイブ一覧のページネーション

## 問題
`ListArchivedItems` に LIMIT がなく、関連・ラベル・PR 付与まで全件。

## 方針
- `GET /api/archive` に `limit`（既定 50・上限 200）と `before`（直前ページ末尾の **item id**。正の整数。省略で先頭ページ。`before<=0` や不正は 400）を追加する。
- `before` 指定時、その id が同一 project のアーカイブ行でなければ 400。
- 並びは現行どおり `archived_at DESC, id DESC`。`before` があるときはその行の `(archived_at, id)` より古い側だけを取る。
- 応答は `{ items, nextBefore }`。`limit+1` 読みで続きがあれば **DB ページ末尾 id** を `nextBefore` に、無ければ常に `0`（履歴と同様 omit しない）。
- ACL は取得後 filter。可視件数が 0 でも `nextBefore!=0` ならクライアントは続きを読む（無限スクロールは非ゴールだが「続きを読み込む」ボタンはスコープ内）。

## 非ゴール
- 無限スクロール UI
- 一覧 UI のその他刷新（遅延 hydrate 等）
- モノレポ外の未改修クライアント向け互換 API（本リポの FE は同 PR で追従）

## 完了条件
無制限全件返却をやめ、ページ単位で返る。FE は `before` で続きを読める。OpenAPI を同 PR で更新する。
