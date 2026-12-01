# #232 ロードマップ削除 + draw-my-map 埋込 — 実装計画

**Goal:** ノード編集ロードマップをやめ、プロジェクトごとの draw-my-map 共有 URL を `/roadmap` に埋め込む。

**Architecture:** DB embed URL → GET roadmap-embed / PATCH project → FE iframe。CRUD 削除、export 残置。同一 PR で FE/BE を揃える。

**Tech Stack:** Go + Angular、CSP、Vitest / Go tests。

---

## Task 1: DB + project PATCH

**Files:** migrate、`001_schema.sql`、project model/handler、openapi 切片、tests

- [ ] `draw_my_map_embed_url` 列（冪等）
- [ ] PATCH `drawMyMapEmbedUrl` 時は `requireRoadmapEdit`（view/edit の requireAdmin と分岐）+ https/`/share/` 検証
- [ ] `ProjectPatch.Empty()` に含める。`Project` JSON には embed URL を載せない（roadmap-embed のみ）
- [ ] `scripts/check-openapi-routes.py` OPTIONAL 差し替えは Task2 と同期
## Task 2: roadmap-embed + CRUD 削除（同一 PR・embed 追加→middleware→CRUD 削除の順）

**Files:** handler、auth_middleware、roadmap handlers、export 残置、openapi/api.md

- [ ] `GET /api/roadmap-embed?projectId=` + `allowRoadmapView` → 200 `{embedUrl|null}`
- [ ] nodes/edges/verify 削除、sessionOptional 差し替え
- [ ] export 200 維持。OpenAPI 同期

## Task 3: FE 置換 + CSP

**Files:** roadmap.*、api.ts（CRUD 削除＋getRoadmapEmbed）、index.html、frontend/nginx.conf、deploy/nginx.conf

- [ ] アクセス設定 UI 維持、中央 iframe／未設定案内／URL 編集、export 残す
- [ ] CSP `frame-src https:`（meta + 両 nginx）。切替で再読込・busy 解除

## Task 4: 回帰

- [ ] BE: embed GET/PATCH、不正 URL、CRUD 404、export 空/非空。旧 roadmap_*_test 整理
- [ ] FE: 未設定／iframe・ゲスト・切替。旧ノード編集 spec 削除・差替
