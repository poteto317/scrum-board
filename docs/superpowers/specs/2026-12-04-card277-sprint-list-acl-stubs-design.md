# #277 スプリント一覧がメンバー詳細を読まない

## 問題
`ListSprints` がプロジェクト内の全 sprint を取り、続けて `loadSprintItemsBySprint` で `sprintMemberColumns`（title / number / column_id 含む）をバッチ読込する。一覧 API は `summarizeSprintsForResponse` で ACL 後に `Items=nil`・`ItemCount` のみ返すため、詳細列は応答に載らない。

## 方針
一覧用は ACL 判定に必要な列だけ（`c.id`, `view_access`, `edit_access`, `created_by_user_id`）を読むスタブ読込に切り替える。述語は現行どおり `deleted_at IS NULL` と `c.project_id = s.project_id`。母集団を詳細と揃えるため `item_numbers` は JOIN するが number 列は SELECT しない。フル列（title / number / column_id 含む）は一覧以外（GetSprint・Update 等の `loadSprintItems` / `loadSprintFull`）が従来どおり読む。

## 非ゴール
- 一覧の `ItemCount` の ACL 意味は変えない（可視件数のまま）
- 履歴件数のページングや直近 N 件制限は別カード
- #126 の受け入れ（一覧の文数・接続 1 本・一覧経路で `GetItem` 禁止）は維持。列削減は「範囲外」ではなく一覧専用の軽量化

## 完了条件
一覧が全履歴のフルメンバー行を読まずに済み、詳細取得との責務が分かれている。
