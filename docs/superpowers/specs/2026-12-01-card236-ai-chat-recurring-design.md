# #236 AIチャットから繰り返し登録 — 設計

## 目的

プロジェクト AI チャットで「毎週土曜に〜を起票」などを頼むと、既存の `recurring_rules` として登録・一覧・停止・削除できるようにする。実行（Todo 列への自動作成）は現行の `POST /api/recurring/run` スケジューラをそのまま使う。

## 現状

- CRUD・`/recurring` UI・cron 実行は実装済み。
- プロジェクト AI のツールは `search_items` / `get_item` / `propose_status_change` / `propose_description_edit` / `propose_item_create` のみ。繰り返しは無い。
- 提案は `project_ai_proposals`（列ベース・JSON 列なし）＋ CHECK（`status_change|description_edit|item_create`）と FE の claim → API 適用 → release／Undo。

## 推奨方針

**提案ツール＋読取ツールで既存パターンに揃える**（チャットから直接 Create しない）。

### ツール

| ツール | 種別 | 役割 |
| --- | --- | --- |
| `list_recurring_rules` | 読取 | **URL プロジェクトのみ**の規則一覧（id, name, title, cron, timezone, enabled, lastFiredAt, columnId） |
| `propose_recurring_create` | 提案 | name, title, description?, cron, timezone?（既定 Asia/Tokyo）, columnName?（既定 Todo） |
| `propose_recurring_set_enabled` | 提案 | id + enabled（停止／再開）。先に `list_recurring_rules` 必須 |
| `propose_recurring_delete` | 提案 | id。先に `list_recurring_rules` 必須 |

- 利用者が明示的に頼んだときだけ propose_*。
- cron は `prepareRecurringCreate` / `validateCronAndTimezone` を再利用。曜日の自然言語はモデルが cron に変換。
- name（1〜80）・title・description 上限は既存正規化と同じ。モデルは識別しやすい name を付ける。
- 無効 id・他プロジェクト・既に目標 enabled はツール時固定エラー（提案を積まない）。
- 1 質問あたり提案上限 `maxProposalsPerQuestion=5` に繰り返し提案も含める（拒否呼び出しは数えない）。
- 横断検索オンでも繰り返しの読取・提案は **URL プロジェクトのみ**。

### 提案 kind とスキーマ

新規 kind: `recurring_create` / `recurring_set_enabled` / `recurring_delete`。

`project_ai_proposals` に列を追加（JSON 列は使わない）。`001_schema.sql` と `projectAIProposalsDDL` を同期し、**既存 DB 向けに `migrateProjectAIProposals` 相当の ALTER（列追加・CHECK 再定義）を `InitializeProjectAIChat` 経路で実行**する。

| 列（例） | create | set_enabled | delete |
| --- | --- | --- | --- |
| recurring_name / title / description | ○ | — | （表示用にコピー可） |
| cron / timezone / column_id | ○ | — | — |
| recurring_rule_id / created_recurring_rule_id | 適用後 created | 対象 id | 対象 id |
| target_enabled / base_enabled | — | ○ | — |

CHECK を 3 kind 分拡張。INSERT／API 型／スキャンを kind 別にマッピング。`UpdateProjectAIProposal` の遷移は `item_create`+`createdItemNumber` と同様に **`recurring_create`+`createdRecurringRuleId`** を許可。OpenAPI の `ProjectAIProposal`／PATCH body／kind enum を同じ変更で更新（update-api-doc）。

### 適用（#150 踏襲）

FE: claim → `POST/PATCH/DELETE /api/recurring-rules` → 成功なら proposal `applied`（create は `createdRecurringRuleId`）→ 失敗時 release。

- **active プロジェクト必須**: recurring API は active（create は body `projectId` が active と一致）前提。適用前に **チャットの URL `projectId` === `ProjectSession.activeId`** を確認し、不一致なら適用せず固定文言（誤適用防止）。
- `set_enabled`: ツール時に `base_enabled` 保存。FE 適用直前に `GET` 相当（list 再取得）で現 `enabled` と比較し、不一致なら適用不可。既に目標値ならツール時拒否。
- **auto-apply**: `recurring_create` / `recurring_set_enabled` は既存 item 提案と同様に `autoApplyNewPendings` 対象（Undo 付き）。**`recurring_delete` だけ kind フィルタで除外**（親ループで skip。混在時も item／他 recurring は続行）。delete は手動適用・**Undo 不可**。
- Undo（auto 適用後）: create → DELETE rule。set_enabled → 逆 PATCH。

### FE

- 提案カード 3 kind。`autoApplyNewPendings` に `kind !== 'recurring_delete'` ガード。
- `/recurring` は手動 CRUD の正。

### 非ゴール

- アイテム単位 AI へのツール追加。新スケジューラ。クロス PJ 作成。規則の title/cron フル編集（後続可）。

## 受け入れ

1. 「毎週土曜に依存点検を起票」→ 提案 → auto-apply（または手動）で規則が付き、list と `/recurring` に見える。Undo で消える。
2. 不正 cron・欠落 name・既削除 id・stale enabled・active≠URL PJ はツール／適用で固定エラー。
3. 停止は auto-apply＋Undo 可。削除は手動のみ・auto-apply されず・Undo 不可。item 提案と混在しても delete 以外は適用継続。
4. 横断検索オンでも URL PJ のみ。OpenAPI／既存提案が退行しない。

