# #236 実装プラン

設計: `docs/superpowers/specs/2026-12-01-card236-ai-chat-recurring-design.md`

## タスク

1. **スキーマ＋契約** — 列追加・CHECK 拡張。`001_schema.sql` と `projectAIProposalsDDL` を同期。`migrateProjectAIProposals` を `initializeProjectAIChat` から呼び（messages と同様・冪等）。OpenAPI: kind enum・新フィールド・PATCH body（update-api-doc）。migrate 冪等テスト。
2. **ドメイン／repo** — Draft／Proposal に recurring 列一式（name/title/description/cron/timezone/column_id/rule_id/created_recurring_rule_id/target_enabled/base_enabled）。INSERT／scan／kind 別マッピング。`UpdateProjectAIProposal` に `recurring_create`+`createdRecurringRuleId` 遷移。テスト。
3. **ツール** — `projectChatTools` に 4 ツール登録＋`ai_project_chat_context` 追記。`list_recurring_rules`（URL PJ のみ）+ propose_*3。`prepareRecurringCreate` 再利用。list 必須・他 PJ／既目標 enabled は固定エラー。上限 5（拒否はカウント外）。`ai_project_tools_test` / context / executor テスト。
4. **FE 適用** — カード 3 kind。claim → recurring-rules API → applied／失敗 release。activeId===chat projectId ガード。auto-apply: create/set_enabled のみ（親ループで `recurring_delete` skip）。create/set_enabled Undo。delete 手動・Undo 不可。set_enabled は適用前 list 再取得で base_enabled 比較。
5. **回帰** — 既存 item 提案・auto-apply・Undo。設計受け入れ #1–#4（cron/name/id/stale/active、Undo、delete 手動、横断・混在）。OpenAPI／`go test`／project-ai vitest。

## 依存順

1 → 2 → 3 → 4 → 5（同一 PR）

## 気をつける知見

- L-974 OpenAPI 同期
- L-001 認証・ステータス
- #150／#229 claim・auto-apply・Undo
