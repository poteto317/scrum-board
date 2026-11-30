# #192 AI 経路テンプレ — 実装プラン

設計: `docs/superpowers/specs/2026-11-30-card192-ai-item-template-design.md`

## タスク

### 1. Proposal card に panel + draft

- [x] `providers: [ItemTemplatesCreateSession]`。`item_create` pending で `app-item-template-create-panel`（board と同型: `selectId`＝`item-template-ai-{{proposal.id}}`、`isAdmin`、`projectId`、`[busy]`、`[saving]` WritableSignal）。
- [x] `draftTitle`/`draftDescription`（初期＝提案）。見出しは draftTitle、`<pre>` は draftDescription。
- [x] `(applied)`: `session.selectedId()==null` または fields が空相当 → **提案原文へ復帰**。テンプレあり → 雛形（`{{url}}` 置換済み）を draft に。
- [x] `applyToItem`: `proposalItemRequest` 後に draft で上書き。`selectedId` が一覧に無い → 提案原文。
- [x] 適用中 `busy` と panel saving を相互ブロック（L-653）。
- [x] `projectId` effect で `session.load`。

### 2. 試験（`project-ai-proposal-card.spec.ts`）

- [x] panel が表示され、select→draft が更新される（L-060）。
- [x] テンプレ選択→適用で createItem が **`{{url}}` 置換後**の雛形。
- [x] なし／選択後になし復帰→提案原文。
- [x] 一覧失敗でも適用可（提案原文）＋ `listError` に失敗文言（L-002）。
- [x] selectedId 残存だが list に無い → 提案原文。
- [x] busy 中の二重適用防止、および apply busy 中は panel create が走らない（L-653）。

### 3. 検証

- [x] `ng test --watch=false --include='**/project-ai-proposal-card.spec.ts'`

## 知見チェック

- L-060 / L-002 / L-653 / L-901 / #190

## 完了条件

設計受入 **1・2・4・5・6** を自動試験。受入 3（非 admin UI）は手動確認可。コミットは `/commit-ja`。
