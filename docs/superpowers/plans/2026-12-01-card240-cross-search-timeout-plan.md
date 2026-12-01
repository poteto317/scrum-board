# #240 横断検索タイムアウト — 実装プラン

設計: `docs/superpowers/specs/2026-12-01-card240-cross-search-timeout-design.md`

## Tasks
### Task 1: fetch LIMIT + list fields（受け入れ1）
- [x] `searchItems(ctx, projectID, s, fetch)` / SQL `LIMIT fetch`（OFFSET 無し）
- [x] SELECT は `cardListFields`（WHERE の solution LIKE は維持）
- [x] executor: `fetch=min(max+1, offset+limit+1)` → repo → `more=(len==fetch)` 後に offset slice
- [x] memoryRepo 同規則（list 形・fetch）
- [x] 必要なら `ai_project_chat_context` の offset 説明を一言更新

### Task 2: 横断コメントオフ（受け入れ2）
- [x] MySQL: projectID==0 で comment LIKE なし
- [x] memory: cross 時 matchesAllTerms から comment 照合を外す
- [x] テスト: 横断 SQL/結果に comment マッチ無し、単一 PJ は comment ヒットあり

### Task 3: timeout 文言（受け入れ3）
- [x] tool timeout 専用文を JSON（`aiChatFailed` 分岐）と SSE（`projectChatFailureSSE`）の両方で
- [x] モデル失敗は旧文のまま（tool と分岐）
- [x] 既存 timeout テストの期待文言を更新

### Task 4: 検証と計測（受け入れ4）
- [x] `go test ./internal/kanban/` 緑
- [ ] 所要メモを #240 コメントへ
