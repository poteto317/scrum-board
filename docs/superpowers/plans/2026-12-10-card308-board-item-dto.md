# #308 boardItemDTO 実装プラン

設計: `docs/superpowers/specs/2026-12-10-card308-board-item-dto-design.md`

知見: L-1600（共有 `Item` の json タグは触らない）, L-1940（`prTitles` は未同梱維持。空の prUrls/relatedItems/closeReason だけ「無し」）

## タスク

### 1. `board_response.go` を DTO 詰め替えに置換

- [x] `boardItemDTO` を **DTO 側だけ** 定義（`model.go` の `Item` は変更しない）。`solution` なし。`closeReason` / `prUrls` / `prTitles` / `relatedItems` は `omitempty`（`prTitles` は enrich しない＝未同梱のままキーを出さない。`[]` 常時化・件数メタは入れない）。他フィールドの omitempty 有無は現行 `Item` タグに合わせる
- [x] `toBoardItemDTO(Item) boardItemDTO` でフィールドコピー
- [x] `listPreviewItemMaps` の戻りを `[]boardItemDTO`、error なしに変更（**関数名は `listPreviewItemMaps` のまま**）
- [x] `boardResponseBody.Items` を `[]boardItemDTO` に変更。`boardResponse` は error なしで `boardResponseBody` を返す
- [x] `boardItemMap` を削除（アイテム単位 Marshal→Unmarshal を残さない）

### 2. handler 呼び出し更新

- [x] `handler.board`: `boardResponse` の err 分岐だけ削除。引き続き `boardResponse` → `replyJSONWithETag`（columns/items/settings）
- [x] `handler.backlog`: `listPreviewItemMaps` → `replyJSONWithETag` の `{"items":...}`（mapErr 削除）
- [x] `handler.reorderBacklog`: `listPreviewItemMaps` → `reply` の `{"items":...}`（mapErr 削除。ETag なしのまま）

### 3. テスト・検証

- [x] 既存 `TestListResponsesTrimDescriptionAndDropSolution` 等（空キー欠落）が通る
- [x] 非空フィールド（例: title / columnId / labels）が JSON に残ることを既存または追加で確認
- [x] `boardItemMap` が無く、アイテム単位 Marshal→Unmarshal が無いこと
- [x] `go test ./internal/kanban/...`

## コミット責務（案）

1. board_response DTO + handler 呼び出し（実装とテスト緑を同コミット）

OpenAPI / FE / `Item` タグ変更なし。
