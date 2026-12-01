# #241 AIに聞く FAB 拡大 — 実装プラン

設計: `docs/superpowers/specs/2026-12-01-card241-ask-ai-fab-more-routes-design.md`

## Tasks
### Task 1: ルート判定
- [x] `isAiChatRoute` を除外リスト方式に拡大（`/ai-chat`・solution・login 除外）
- [x] `ai-chat-target.spec.ts` の期待を更新

### Task 2: プロジェクト解決
- [x] `resolveChatProjectId` で detail 以外は `activeProjectId`
- [x] other のケースとコメント（target / fab）を更新

### Task 3: 検証
- [x] `ai-chat-target.spec.ts` / `ai-chat-fab.spec.ts` 緑
