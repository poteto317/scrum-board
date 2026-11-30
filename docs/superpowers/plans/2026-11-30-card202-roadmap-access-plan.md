# カード #202: ロードマップ公開・権限 実装プラン

> 設計: docs/superpowers/specs/2026-11-30-roadmap-access-design.md
> 知見: L-901, L-040

**Goal:** プロジェクト単位で roadmapView/roadmapEdit を設定し、公開読取と admin 限定編集を可能にする。

### Task 1: DDL・Project 型
- [x] projects 列追加 + migrate + Project JSON
- [x] admin のみ PATCH roadmapView/Edit

### Task 2: 認可
- [x] requireRoadmapView / requireRoadmapEdit
- [x] sessionOptional に roadmap GET 3 本 + check-openapi-routes OPTIONAL
- [x] GET nodes/edges/export を public 時匿名可
- [x] mutate 403（admins）+ 試

### Task 3: OpenAPI

### Task 4: FE
- [x] 設定 UI（admin）
- [x] 編集不可時コントロール無効
- [x] 未ログイン public 閲覧（authGuard 緩和または公開ルート）

### Task 5: ゲート
- [x] go test / ng test
