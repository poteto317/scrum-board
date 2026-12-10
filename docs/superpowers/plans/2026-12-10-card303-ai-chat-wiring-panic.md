# 実装プラン: #303 AIチャット wiring テスト panic 解消

設計: `docs/superpowers/specs/2026-12-10-card303-ai-chat-wiring-panic-design.md`

## Task 0 — 準備
- [ ] ブランチ `cursor/card303-ai-chat-wiring-panic`（または同等）
- [ ] 再現確認: `cd backend && go test ./cmd/server -run '^TestWithAKeyTheProjectChatUsesToolsThroughTheRealChatter$' -count=1` が panic すること

## Task 1 — smallRepo に画像 API stub
- [ ] `backend/cmd/server/wiring_test.go` の `smallRepo` に次を追加（埋め込み子孫にも効く）
  - `AssertProjectAIChatImagesPending(ctx, projectID, userID int64, ids []int64) error` → `return nil`
  - `ListProjectAIChatImagesByMessageIDs(ctx, projectID, userID int64, messageIDs []int64) (map[int64][]kanban.ChatImage, error)` → `return map[int64][]kanban.ChatImage{}, nil`
- [ ] 署名は `kanban.Repository` / `memoryRepo` と一致させる（パッケージ import が必要なら追加）
- [ ] 画像なし経路向け pure no-op（pending 検証は移植しない）

## Task 1b — ツール集合 assert の追随（必要なら）
- [ ] `TestWithAKey…` が旧「5 ツール」期待で落ちる場合、`projectChatTools(false)` の現行 9 名（search/get + propose×3 + recurring×4）に更新する

## Task 2 — 検証
- [ ] `cd backend && go test ./cmd/server -run 'TestWithAKeyTheProjectChatUsesToolsThroughTheRealChatter|TestProjectChatFailingAfterAToolCallStillRecordsUsage' -count=1`
- [ ] 既存検証維持: 全ツールが実 chatter に渡ること・会話保存（appended）・200 + 本文
- [ ] `cd backend && go test ./... -count=1 -coverprofile=/tmp/coverage-303.out` が成功し、`go tool cover -func=/tmp/coverage-303.out | rg 'cmd/server'` で `cmd/server` 計測が出る

## 対象外
- 本番 wiring / TimeoutHandler の変更
- memoryRepo や本番 Repository 実装の変更
