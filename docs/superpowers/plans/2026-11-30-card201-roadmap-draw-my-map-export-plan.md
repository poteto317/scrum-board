# カード #201: draw-my-map エクスポート実装プラン

> **For agentic workers:** 設計 `docs/superpowers/specs/2026-11-30-roadmap-draw-my-map-export-design.md` に従う。TDD。`git add` はパス明示。

**Goal:** ロードマップを MapDocumentV3 JSON としてダウンロードできるようにする。

**Architecture:** enrich 済みノード + edges を純関数で MapDocumentV3 に写し、GET で返す。FE は blob ダウンロード。

**Tech Stack:** Go / Angular / Vitest（#194/#200 と同型）

**知見:** L-901, L-040, L-974（OpenAPI 同期）

---

### Task 1: 変換純関数

**Files:**
- Create: `backend/internal/kanban/roadmap_export.go`, `roadmap_export_test.go`

- [x] `BuildDrawMyMapDocument(nodes []RoadmapNode, edges []RoadmapNodeEdge) DrawMyMapDocument`
- [x] 試験: `version`/`layoutMode`、固定 width/height/importance、`parentId: null`、note（status・PBI・verifiedAt）、relations 昇順・ID 採番

### Task 2: API

**Files:**
- Create: `backend/internal/kanban/roadmap_export_handler.go`
- Modify: `handler.go`（`withSessionAuth` で GET `/api/roadmap-export`）
- Test: `roadmap_export_handler_test.go`

- [x] enrich（一覧と同型 CanView）+ `ListRoadmapEdges` → Build → JSON
- [x] `Content-Type: application/json`、`Content-Disposition` UTC `YYYYMMDD`
- [x] 401（匿名）/ projectId 400/404 / ACL note 非漏洩

### Task 3: OpenAPI

**Files:**
- Modify: `docs/openapi.yaml`
- [x] パス・応答説明（MapDocumentV3 相当）。ルート同期スクリプトがあれば通す（L-974）

### Task 4: FE

**Files:**
- Modify: `api.ts`, `roadmap.ts`, `roadmap.html`, `roadmap.spec.ts`

- [x] 「draw-my-map 用に書き出す」→ blob ダウンロード
- [x] 失敗時 `actionError`、切替中無効、in-flight 世代破棄（ProjectSession / actionGeneration・L-040）

### Task 5: 完了ゲート

- [x] `go test ./internal/kanban/ -run 'RoadmapExport|Roadmap'`
- [x] `ng test --include='**/roadmap*.spec.ts'`
- [x] OpenAPI と実装パス一致
