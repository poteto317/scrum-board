# カード #200: ロードマップ キャンバス実装プラン

> **For agentic workers:** 設計 `docs/superpowers/specs/2026-11-30-roadmap-canvas-design.md` に従う。TDD。`git add` はパス明示。

**Goal:** `/roadmap` に一覧／キャンバス切替を追加し、ノード座標・1 段親子・依存エッジを永続化する。

**Architecture:** 既存 `roadmap_*` を拡張。エッジは `roadmap_node_edges` + `/api/roadmap-edges`。FE は SVG キャンバス + from/to クリック。

**Tech Stack:** Go / MySQL / Angular / Vitest（#194 と同型）

**知見:** L-1213, L-1298, L-040, L-901

---

### Task 1: DDL・model・migrate

**Files:**
- Modify: `database/init/001_schema.sql`, `roadmap_migrate.go`, `main.go`, `mysql_test.go`
- Modify: `roadmap_model.go`

- [x] `canvas_x`/`canvas_y`/`parent_id` と `roadmap_node_edges` を追加
- [x] DROP 順: edges → node_items → nodes。`main.go` + `mysql_test.go` の Initialize*/DROP/`boot()` 確認（L-1213）

### Task 2: Repo・hooks・API

**Files:**
- Modify: `roadmap_repo.go`, `roadmap_memory_test.go`, `model.go`, `project.go`, `handler.go`, `roadmap_handler.go`
- Test: `roadmap_handler_test.go`

- [x] PATCH/GET に canvasX/canvasY/parentId（未知キー 400）
- [x] parent 自己参照・2 段 400、親削除で子 parent NULL、ノード削除で edge 掃除（memoryRepo 同型）
- [x] GET/PUT `/api/roadmap-edges`（空配列許可；自己ループ・重複・他 project・欠番 400；projectId 省略 400／不存在 404；未認証 401 を Handler で固定・L-901）
- [x] DeleteProject TX 内で edges 掃除（memory 同型）+ Handler で削除後 edge 0 件を固定（L-1298）
- [x] 再取得で座標・edges が残ることを Handler 試験で固定

### Task 3: OpenAPI

**Files:**
- Modify: `docs/openapi.yaml`

- [x] ノードの canvas/parent と `/api/roadmap-edges` を OpenAPI に追加

### Task 4: FE キャンバス

**Files:**
- Modify: `models.ts`, `api.ts`, `roadmap.ts/html/css`, `roadmap.spec.ts`

- [x] 一覧／キャンバス切替、パン可能な平面
- [x] ドラッグ → デバウンス PATCH（世代ガード・切替で in-flight 破棄を spec 固定）
- [x] from/to クリックでエッジ、空 PUT で全消し
- [x] 編集モーダルで親選択（なし可）、子ノードの枠色差、一覧に親タイトル
- [x] 既存 verify 退行なし

### Task 5: 完了ゲート

- [x] Handler: Task 2 のケース一式（`go test ./internal/kanban/ -run Roadmap`）
- [x] FE: 切替・パン・ドラッグ永続・エッジ・世代破棄（`ng test --include='**/roadmap*.spec.ts'`）
- [x] MySQL DROP/Initialize に edges が含まれること
