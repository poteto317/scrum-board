# #194 実装プラン: ロードマップ ノード ↔ PBI

設計: `docs/superpowers/specs/2026-11-28-roadmap-nodes-design.md`

## Task 1 — 永続化 + ノード CRUD

- [x] DDL: migrate + `001_schema.sql` + MySQL `Initialize*` + DDL 一致試験（L-1213）
- [x] DROP 順: `roadmap_node_items` → `roadmap_nodes`（items より前）
- [x] Repo + **memoryRepo**: CRUD、title/description 上限、`DeleteProject` TX 内掃除（両方）
- [x] Handler: GET/POST/PATCH（未知キー 400）/DELETE。description ≤10000
- [x] OpenAPI: ノード CRUD。`check-openapi-routes.py`（L-974）
- [x] BE 試験: CRUD・project 境界・未知キー・**DeleteProject 後に孤児無し**

## Task 2 — 紐付け + 状態 + verify

- [x] PUT `…/items`（生存・同一 project のみ、他は 400）
- [x] `status` + GET `items[]`: Done のみ完了。Close/非生存/ACL 不可は未完了側。閲覧不可はチップ非表示（`requireView` / ACL 結線）
- [x] POST/DELETE verify（409 / クリア）
- [x] verified 再評価経路: status PATCH・item PATCH columnId・**列跨ぎ** reorder・アーカイブ・**復元**・紐付け PUT・論理/永久削除（**アーカイブは行残し**、削除は行削除）。同一列内 order は除外。repo 共通フック
- [x] OpenAPI: items / verify
- [x] BE 試験: 紐付け・verify・クリア（列跨ぎ・復元・ゴミ箱）・ACL マスク

## Task 3 — FE `/roadmap`

- [x] Api、ルート（`authGuard`）、ナビ、wiring 試験（L-060）
- [x] ProjectSession + 世代ガード（L-040 / L-037）で切替時再読込・in-flight 破棄試験
- [x] 色帯・CRUD・紐付け・確認（`items_done` のみ活性）
- [x] ACL 不可はチップ非表示。チップ → `/items/:number`
- [x] FE 試験

## 知見チェック

- L-1213 / L-974 / L-609 / L-040 / L-037 / L-060 / item ACL / DeleteProject 掃除

## 完了条件

設計受入 1–6。OpenAPI 同期・backend/frontend 試験 green。`/commit-ja`。
