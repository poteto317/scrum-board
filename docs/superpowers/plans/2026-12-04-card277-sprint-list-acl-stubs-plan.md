# #277 実装プラン

Design: `docs/superpowers/specs/2026-12-04-card277-sprint-list-acl-stubs-design.md`

## Goal
一覧 `ListSprints` がフルメンバー行（title/number/column）を読まず、ACL スタブのみで `ItemCount` を出せる。

## Steps
1. `loadSprintItemACLStubsBySprint` を追加。SELECT は `si.sprint_id, c.id, c.view_access, c.edit_access, c.created_by_user_id`。述語は `deleted_at IS NULL` と `c.project_id=s.project_id`。`item_numbers` は母集団整合のため JOIN（number は SELECT しない）。`sprintBatchSize` で IN チャンク（`loadSprintItemsBySprint` と同型）。
2. MySQL `ListSprints` をスタブ読込へ切替。memory `ListSprints` は一覧用に ACL フィールドだけの stub を載せる（`sprintWithItems` フルは詳細・更新経路用のまま／コメントで責務分離）。
3. `summarizeSprintsForResponse` は既存のまま。`GetSprint` / `loadSprintItems` は現状維持。
4. 回帰:
   - 一覧: 文数・接続 1 本・`GetItem` 禁止（`TestMySQLListSprintsStatementCountDoesNotGrowWithSprintsOrItems` / `TestSprintListReadsItemsInOneGoWhateverTheSize` 等）を維持しつつ、一覧 assert は ACL 列のみ（title/number は要求しない）
   - 詳細: title/number は GetSprint 側で検証
   - 可視性: `TestMySQLSprintMembersCarryWhatVisibilityTakes` 相当をスタブ列でも維持
   - バッチ分割: `TestMySQLSprintBatchesGiveTheSameResultWhenSplit` がスタブ関数でも同結果
   - 受け入れ: 一覧経路の SQL が stub SELECT（フル `sprintMemberColumns` を含まない）であること

## 検証
`go test ./internal/kanban/ -count=1` のうち sprint 関連（上記＋既存 memory）。
