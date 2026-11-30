# #191 アイテムテンプレート DnD — 実装プラン

設計: `docs/superpowers/specs/2026-11-30-card191-item-template-dnd-design.md`  
参考: `project_order.go` / `project_handler.go` / `projects.ts`

## Goal

プロジェクト内アイテムテンプレートを `PUT …/order` と管理パネル DnD で並び替えられるようにする。

## タスク

### 1. Repository + handler（BE）

- [x] `Repository` に `ReorderItemTemplates(ctx, projectID int64, ids []int64) ([]ItemTemplate, error)` を追加。
- [x] MySQL: `FOR UPDATE` で当該 project 行をロックし、集合不一致なら `ErrItemTemplateMismatch`（409）。一致なら position を 0..n-1 で UPDATE。一覧を position 順で返す（`project_order.go` 踏襲）。
- [x] memoryRepo 同実装（`handler_test.go`）。
- [x] `PUT /api/item-templates/order`（admin、`projectId` 必須）。未知フィールド拒否、空・重複・非正は 400。
- [x] 試験: 成功・409（欠落 ID・**他 project ID 混在**）・400（空/重複/未知フィールド）・403。
- [x] OpenAPI 更新（`update-api-doc` skill / `docs/openapi.yaml`）。

### 2. Api + session（FE）

- [x] `Api.reorderItemTemplates(projectId, templateIds)`。
- [x] `ItemTemplatesCreateSession.reorder(projectId, ids, saving: WritableSignal<boolean>)`: 既存 CRUD と同じ `saving` を立てる。draft、成功で `templates` を応答で置換、失敗で draft クリア。
- [x] CRUD / reorder / 親のアイテム追加（panel の `busy`/`saving`）が相互にブロックされることを session＋panel 試験で固定。
- [x] session 試験: Api 呼び出し・失敗ロールバック・↑↓/`event.repeat` 無視。

### 3. Panel UI

- [x] `item-template-create-panel` 管理リストに `cdkDropList` / `cdkDrag` と ↑↓。`saving()` / `busy()` 中は無効。
- [x] **board と backlog の両方**で、管理パネルから reorder→Api 呼び出しまで配線試験（L-060）。

### 4. 検証

- [x] `go test ./internal/kanban/ -count=1 -run 'ItemTemplate'`
- [x] `ng test --include` session / panel / board / backlog 関連

## 完了条件

設計受入 1〜5 を自動試験で満たす。コミットは `/commit-ja`。
