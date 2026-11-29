# カード180 実装プラン

**Goal:** 関連 peer の閲覧判定を `(project_id, number)` の IN バッチにし、リンク本数に比例する `GetItemByNumber` をやめる。

**設計:** `docs/superpowers/specs/2026-11-29-card180-related-view-batch-design.md`

## Task A: Repository

**Files:** `model.go`, `item_acl_store.go`, `users_memory_test.go`

- [x] `type RelatedPeerKey struct { ProjectID, Number int64 }`
- [x] `ListRelatedPeersForView(ctx, []RelatedPeerKey) (map[RelatedPeerKey]Item, error)`
- [x] MySQL: JOIN `item_numbers`、`deleted_at IS NULL`、タプル IN、**200 キー単位（`sprintBatchSize` は使わない）**。返す Item は id/number/project/view/edit/createdBy のみ
- [x] memory: 生存カード（`living`）だけ走査。削除・欠落はマップに入れない
- [x] 空 keys はクエリ無しで空 map

## Task B: フィルタ

**Files:** `item_acl_handler.go`

- [x] `filterRelatedItemsForViewer` は 1 要素スライスで batch に委譲
- [x] `filterRelatedItemsForViewerBatch` の per-item `GetItemByNumber` ループを廃止し、全件横断の `ListRelatedPeersForView` + 制限 peer の `ListACLEntriesForItems` 1 回 + `CanView`
- [x] いずれかがエラーなら return し、呼び出し側は部分フィルタを成功応答にしない（L-001 / L-002）
- [x] 非 item 関連はそのまま
- [x] エラーは return（部分更新を成功応答にしない。既存コメントどおり呼び出し側が捨てる）
- [x] 書き込み経路（`requireEditOnRelatedPeerDiff`）は触らない

## Task C: テスト

**Files:** `item_acl_handler_test.go`

- [x] 既存 related ACL（`item_acl_handler_test.go` / `related_acl_fixture_test.go` / `related_peer_view_acl_test.go`）が緑
- [x] カウンタ repo: ユニーク関連 ≤200 のボード GET で `GetItemByNumber` が 0、`ListRelatedPeersForView` が 1（201 キーで 2 チャンクは MySQL 実装の分割。memory は 1 呼び出しのまま）
- [x] `TestBoardRelatedPeerGetFailureReturns500` と `relatedGetByNumberFailRepo` は読み取り失敗を `ListRelatedPeersForView` に寄せる
- [x] 閲覧不可 peer は出ない（既存または同テスト）

## Task D: 検証

- [x] 読み取りは `filterBoardItems` / `enrichItemForReply` 以外に peer 用 SQL を足さない
- [x] `cd backend && go test ./internal/kanban/ -count=1 -run 'TestItemACL|Related|RelatedPeer'`
