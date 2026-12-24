# AIに聞くの列追加 実装プラン

**Spec:** `docs/superpowers/specs/2026-12-23-card375-ai-chat-add-column-design.md`

各タスクは、テストを先に書いて失敗を確認してから実装する。

### Task 1: 提案の種類と移行（backend/internal/kanban）

- [ ] `ai_project_proposal.go`: `ProposalKindColumnCreate = "column_create"` を足し、`projectAIProposalKindCheck` に含める。
- [ ] `ai_project_proposal_migrate.go`: 作り直さない条件を、今の制約に `column_create` が含まれることにする。`database/init/001_schema.sql` の CHECK も合わせる。
- [ ] 既存の移行テストの書き方に合わせて、古い制約（`recurring_create` まで）が作り直されるテストを足す。
- [ ] 既存の提案の保存テストに合わせて、`column_create` が `column_name` だけ（`column_id` なし）で保存・読み出しできるテストを足す。

- [ ] 上の DB を使うテストは `KANBAN_TEST_DSN` が無いと skip する。README の手順で使い捨ての MySQL（`scrumboard_numbering_test`）を起動し、DSN を指定して実行して、失敗と成功を確認する。終わったら起動したコンテナを止める。

### Task 2: ツール

- [ ] `ai_project_tool_proposals.go`: `toolProposeColumnCreate`、`proposeColumnInput{Name *string}`、`parseProposeColumnInput`、`columnCreateDraft(columns, pending []ProjectAIProposalDraft, name)`。`parseProposeColumnInput` は `strings.TrimSpace` した名前を返し、検証・判定・保存はその名前で行う（`validColumnName` は元の文字列で長さを数える）。長さは `validColumnName`。`Done`・`Close` は `strings.EqualFold` で拒む。` Done `・`close`・` Todo ` が拒まれるテストを置く。重複は `strings.EqualFold`。`unicode.Cc`・`unicode.Cf`・`unicode.Zl`・`unicode.Zp` の文字を含む名前は `toolErrColumnName` で拒み、テストする。
- [ ] `ai_project_tool_io.go`: `toolErrColumnName`（1〜60 文字）、`toolErrColumnReserved`（Done・Close）、`toolErrColumnExists`。
- [ ] `ai_project_tool_propose.go`、`ai_project_tool_table.go`（`propose_item_create` の次）、`ai_project_tools.go`（spec）。
- [ ] `ai_project_chat_context.go` のシステムプロンプトに追記。
- [ ] `ai_project_tools_test.go` と `backend/cmd/server/wiring_test.go` のツール一覧を直す。`go test ./...`。

### Task 3: 画面（frontend/src/app）

- [ ] `api-ai.ts`: kind の union に `column_create`。
- [ ] `project-ai-proposal-rules.ts`: `proposalHeading`、`action`、文言（`proposalCopy`）。自動適用の判定は変えない。
- [ ] `project-ai-proposal-card.ts`: `applyProposal` の先頭で `column_create` を分岐し、確保 → `api.createColumn(name)` → 失敗なら release。`resultMessage`。
- [ ] `project-ai-proposal-card.html`: 本文の注意書き。
- [ ] `docs/openapi.yaml`（kind の enum と項目の説明）、`docs/api.md`（種類の列挙と手動適用の説明）、`docs/ai-ops-limits.md`（提案ツールの列挙）を直し、`node scripts` の OpenAPI 検査があれば通す。
- [ ] 各 spec を足す。`npm test`、`npm run build`。
