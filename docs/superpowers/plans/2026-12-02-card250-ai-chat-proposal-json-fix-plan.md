# #250 AIチャット提案 JSON 保存修正 — プラン

## Goal

`item_create` 提案の `source_image_ids` を `InterpolateParams=true` でも保存できるようにし、append 失敗を解消する。

## 設計

`docs/superpowers/specs/2026-12-02-card250-ai-chat-proposal-json-fix-design.md`

## 気をつける知見

- JSON カラムへ `[]byte` を渡さない（Error 3144 / InterpolateParams）。成功時は `string(raw)`（`history.go` / `list_filter.go` 先例。該当すれば L-748）
- 失敗ログは MySQL `Number`（errno）のみ。本文は出さない。wrap 越しは `errors.As` → `*mysql.MySQLError`

## Tasks

1. **RED**: MySQL 統合テストで `InterpolateParams=true` の DSN を使い、次を固定する。
   - `AppendProjectAITurn` + `item_create`（空 `source_image_ids`）が修正前は 3144 相当で失敗し、修正後は成功
   - 提案なし `AppendProjectAITurn` は成功（AC2）
   - 非 `item_create`（例: `status_change`）提案の Append も成功（`source_image_ids` は NULL）
2. **GREEN**: `proposalSourceImageIDsJSON` のシグネチャは `(any, error)` のまま。非 `item_create` は `nil`。`item_create` 成功時のみ `string(raw)`（`(string, error)` 化しない）。
3. **観測**: SSE の append 失敗ログと `projectChatStorageFailed` の両方で errno を出す。`projectChatStorageFailed(w, stage, err)` のように `error` を受け取り、`errors.As` で `*mysql.MySQLError` の `Number` を slog 属性にする。SQLState は任意（Number 必須）。属性にメッセージ本文は載せない。errno 抽出の単体テスト（wrap あり）を追加。手動で SSE/非 SSE のログ確認はデプロイ後。
4. **検証**: `go test ./internal/kanban/ -count=1`（新テスト含む）。

## 非目標

- InterpolateParams の無効化
- 全 JSON カラムの一括監査
