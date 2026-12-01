# #239 coverage: security audit / roadmap-embed — 設計

## 目的
`listSecurityAudit`・`getRoadmapEmbed` の失敗／境界テストを足し cover を上げる。orphan purge は任意。

## 対象分岐（決めたこと）
1. **security audit 一覧**
   - 未認証 → 401
   - 空一覧（admin・イベント無し）→ 200 + `events:[]`（または同等）
   - `limit` 省略 → default 適用（200 相当の既存挙動）
   - `limit` 不正（非数・&lt;1）→ 400
   - `limit` 過大（例 999）→ 成功し repo clamp（OpenAPI max 200 と整合する実挙動をテストで固定）
   - list fail → fail
   - **フィルタクエリは API に無い** → カード文言の「フィルタ」は limit 境界として解釈（追加フィルタは非ゴール）
2. **roadmap-embed**
   - projectId 欠落／不正 → 400
   - 存在しない project → 404
   - members+anon 401 は既存テストがあれば追加しない
   - GetProject / GetEmbedURL 非 NotFound fail
3. **orphan purge（任意）**: nil/empty、empty key skip、Exists err continue、exists skip、delete

## 非ゴール
- AI MySQL 一括、本番挙動変更、audit への新フィルタ追加

## 受け入れ
1. テスト緑
2. `go test ./internal/kanban/ -coverprofile=/tmp/c.out` → `go tool cover -func` で `listSecurityAudit` / `getRoadmapEmbed`（任意 purge）の % 上昇を PR 記載
