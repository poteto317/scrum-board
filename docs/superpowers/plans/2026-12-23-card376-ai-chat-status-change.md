# AIに聞くのステータス自動変更 実装プラン

**Spec:** `docs/superpowers/specs/2026-12-23-card376-ai-chat-status-change-design.md`

各タスクは、テストを先に書いて失敗を確認してから実装する。

### Task 1: 画面（frontend/src/app）

- [ ] `project-ai-proposal-undo.ts`: `ProposalUndoSlot` を複数件にする。`nextBatch()` の後の最初の `set` が中身を置き換え、以降の `set` は追加する。`peek()` は最後の 1 件、`takeAll()` は全件を返して空にする。`restore(snaps)` は、その間に新しい `set` が無ければ戻す。`clear()` は世代を進め、`epoch()` で読める。
- [ ] `project-ai-proposal-card.ts`: 適用の前に `epoch()` を控え、本体の API が成功した直後（`ensureCurrent` より前）に、世代が同じなら記録する。
- [ ] `project-ai-chat.ts`: 自動適用は前の回の完了を待ってから始める。対象が無ければ何もしない。適用中は `undoAvailable` を下げ、終わりに（中断しても）`peek()` で決める。取り消しの 404・403・409・400 は飛ばす。飛ばした理由（列の不一致を含む）は集めて、ループの後に `error` に出し、spec で表示も確かめる。対象は `res.assistant` の提案だけにし、その送信で横断検索がオンなら `status_change` を除く。
- [ ] `status_change` のスナップショットに `appliedColumnId` を持たせ、取り消し前に `item(itemId)` 相当で読んで列が違えば飛ばす。以前の回答の pending・横断検索オン・後から動かした列のテストを足す。 `autoApply` のループの前で `nextBatch()`。`undoLastProposalApply` は後ろから順に `executeProposalUndo` し、失敗したら残りを `restore`。1 件でも戻せたら `itemsChanged` を出す。
- [ ] `project-ai-proposal-rules.ts`: `shouldAutoApplyProposal` に `status_change`。
- [ ] `api-item.ts` と `api.ts` に `item(id)`（`GET /api/items/{id}`）を足し、`api-requests.spec.ts` の一覧と `ProposalUndoApi` 型に加える。
- [ ] 単一スロットと「最後の 1 件だけ」を前提にした既存テスト（`project-ai-proposal-undo.spec.ts`、`project-ai-chat.spec.ts` の複数 item_create、`project-ai-proposal-card.spec.ts` の status_change のスナップショット）を直す。
- [ ] spec: rules（対象）、chat（回答直後の適用、2 件の取り消し順、途中の失敗と再実行）。既存の「status_change は手動」を前提にしたテストを直す。`npm test`、`npm run build`。

### Task 2: モデルへの説明と文書

- [ ] `ai_project_tools.go` の `proposeStatusChangeSpec` と `ai_project_chat_context.go` を直し、`ai_project_tools_test.go`、`ai_project_chat_context_test.go` を合わせる。
- [ ] `docs/api.md`（冒頭の AI チャットの説明、提案と画面の節）。`go test ./...`、`go vet ./...`。
