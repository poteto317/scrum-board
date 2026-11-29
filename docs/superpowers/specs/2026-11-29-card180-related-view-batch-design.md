# カード180: 関連アイテムの閲覧確認をまとめて取る

## 背景

`filterBoardItems` → `filterRelatedItemsForViewerBatch` が、可視アイテムの関連リンク 1 本ごとに `GetItemByNumber`（全文・PR・関連・ラベル）と、制限つきなら ACL クエリを出す。ボード・バックログ・並び替え・アーカイブ一覧と、304 前の ETag 計算もこの経路を通る。

## 完了条件

- peer SELECT はユニークキー数に対して最大 `ceil(n/200)`、ACL は 0 か 1。可視行数やリンク本数には比例しない。
- 閲覧できない関連先は出ない。欠落・削除も出ない。
- バッチクエリ失敗時は一覧（または詳細）全体を失敗させ、部分フィルタ済みの `relatedItems` を返さない（L-001 / L-002）。

## 決めたこと

| 事項 | 決定 |
| --- | --- |
| 取得 | 一覧（または詳細 1 件）に含まれる `kind=item` 関連先 `(project_id, item_number)` を **横断で重複排除**し、まとめて取る。行ごとのループクエリにしない |
| SQL | `items` JOIN `item_numbers`。`deleted_at IS NULL`。`(n.project_id, n.item_number) IN ((?,?),…)`。別プロジェクト混在可 |
| チャンク | **200 キー / 文**（プレースホルダ 400。`sprintBatchSize` は流用しない） |
| 戻り | `map[RelatedPeerKey]Item`。キーは `(ProjectID, Number)`。要求に無い・削除・不存在はマップに無い＝省略 |
| 列 | `id`, `number`, `project_id`, `view_access`, `edit_access`, `created_by_user_id` のみ |
| ACL | 取れた peer のうち制限つき id を `ListACLEntriesForItems` **1 回** |
| 判定 | 既存 `CanView`。欠落キーは見えない（漏らさない） |
| SQL 上限 | peer SELECT は `ceil(ユニークキー数/200)`。ACL は 0 か 1。可視アイテム数・リンク本数には比例しない |
| 単体詳細 | `filterRelatedItemsForViewer` はバッチ関数へ委譲（詳細 GET / `enrichItemForReply` も含む） |
| 非 item 関連 | そのまま残す |
| SQL の置き場 | `item_acl_store.go`。memory メソッドは `users_memory_test.go`（型は `handler_test.go` のまま） |
| 触るコード | `model.go`, `item_acl_store.go`, `item_acl_handler.go`, `users_memory_test.go`, `item_acl_handler_test.go` |

## やること

1. Repository に `ListRelatedPeersForView(ctx, keys)`（MySQL + memory）。
2. `filterRelatedItemsForViewerBatch` が GetItemByNumber を呼ばず、上記 + ACL 一括でフィルタする。
3. テスト: 既存の関連 ACL（`item_acl_handler_test.go` / `related_acl_fixture_test.go` / `related_peer_view_acl_test.go`）が緑。ボード一覧で関連が複数あっても `GetItemByNumber` が増えない（カウンタ付き repo。置き場は `item_acl_handler_test.go`）。閲覧不可 peer は出ない。
4. 読み取り経路はすべて `filterBoardItems` または `enrichItemForReply` 経由（ボード・バックログ・並び替え・アーカイブ一覧・詳細 GET・trash 復元の応答）。個別に SQL を足さない。

## やらないこと

- 関連リンクの保存形式変更
- 関連の**書き込み**経路（`requireEditOnRelatedPeerDiff` の `GetItemByNumber`）
- フロントの再取得間隔（5 秒）の変更
- 検索 API（SearchProjectItems）
- 履歴 GET の関連題名（#88 非目標）
- `memoryRepo` の型定義ファイル（`handler_test.go`）の移動。メソッド追加は `users_memory_test.go`

## 知見

- L-001 / L-002: バッチ失敗は全体失敗。空や未フィルタの relatedItems を成功扱いにしない
- 欠落キーは「見えない」。権限を緩めない

## 触るファイル

- `backend/internal/kanban/model.go`
- `backend/internal/kanban/item_acl_store.go`
- `backend/internal/kanban/item_acl_handler.go`
- `backend/internal/kanban/users_memory_test.go`
- `backend/internal/kanban/item_acl_handler_test.go`
