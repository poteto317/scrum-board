# カード 181: アーカイブ一覧を list 形にする

設計: `docs/superpowers/specs/2026-11-30-card181-archive-list-fields-design.md`

## 順序

A 単体でコミット可。C は B（`listShaped` in `handler_test.go`）の後。D は A の後（B/C 不要）。E は末尾。

## タスク

- [x] A. `backend/internal/kanban/archive.go` の `ListArchivedItems` の SELECT を `cardListFields` に変える
- [x] B. メモリの `ListArchivedItems`（`archive_memory_test.go`）にボードと同じ `listShaped`（`handler_test.go`）を通す
- [x] C. `archive_handler_test.go` に追加: 説明が `listDescriptionRunes` 超・`solution` 非空のアーカイブカードをシード。`GET /api/archive?projectId=1` は説明 500 コードポイント・solution 空。同じカードの `GET /api/items/{id}` は description / solution とも全文（`TestListResponsesTrimDescriptionAndDropSolution` と同型）
- [x] D. `list_response_trim_integration_test.go` に `TestListReadsTrimArchivedItemsMySQL` を足す。長文カードを `archived_at` 付きで seed し `ListArchivedItems` が切り詰めであること。前提は既存と同じ `KANBAN_TEST_DSN`（未設定なら skip）
- [x] E. `docs/openapi.yaml` の `GET /api/archive` 200 説明に「説明は先頭 500 文字（Unicode）、solution は空。全文はアイテム詳細」を書く

## 検証

`cd backend && go test ./internal/kanban/ -count=1 -run 'Archive|ListReadsTrim|ListResponsesTrim'`

## 気をつける知見

- L-001 / L-002: 付与失敗は部分成功にしない（今回は触らない）
- L-1495: 制限判定の重複は今回の対象外
