# #402 第 3 段階: 列と表示の設定をプロジェクトごとに分ける Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 列と表示の設定を 1 つのプロジェクトに属するものにし、参加者が自分のプロジェクトの分だけを見て、変えられるようにする。

**Architecture:** `board_columns` に `project_id` を足し、起動時の移行で共有の列をプロジェクトごとの列に分ける。サーバーの中では、全部の列をロックする仕組みは変えず、使う前に `columnsOf(全部の列, プロジェクト)` で絞った `projectColumns` だけを、名前や id で引けるようにする。設定は `project_board_settings` に置く。

**Tech Stack:** Go（`database/sql`、MySQL 8.4）、Angular 22 と Vitest、MCP（TypeScript）。

**設計:** `docs/superpowers/specs/2026-12-24-card402-project-columns-design.md` の「3. 列と設定を分ける」。

## Global Constraints

- 列は 1 つのプロジェクトに属する。同じ名前の列は、プロジェクトが違えば別の列。名前の重複は、そのプロジェクトの中だけで、大文字と小文字を区別せずに判定する。
- 参加していないプロジェクトの列は、存在しない列と同じ応答にする。
- 列の追加と並べ替え、表示の設定を変えられるのは、そのプロジェクトの参加者全員と管理者。
- 新しいプロジェクトには Todo、Doing、Review、Done、Close の 5 列を用意する。
- アイテムを移すとき、移動先に同じ名前の列が無ければ Todo に入れる。
- 応答の `projectIds` は `[そのプロジェクト]` を返す。新しい版は `project_ids` を読まない（移行を除く）。
- 移行は、どこで止まっても、次の起動で続きからやり直せる。`updated_at` は変えない。
- 移行の前後で、アイテム、定期、提案、絞り込みが指す列の名前は変わらない。

## 設計から変えるところ

- `board_columns.project_id`（NULL を許す）は、`InitializeColumnProjects` ではなく、早い段階で走る `InitializeColumnScopes` で足す。`queryColumns` は、その後に走る移行（`InitializeBoardSettings` など）からも呼ばれる。先に足せば、読み出しを 2 種類持たずに済む。
- AI の提案は、列を使っているプロジェクトに数えない。表示対象を狭めるときの確認は提案を見ていないので、数えると、隠していた列が対象外のプロジェクトに現れる。同じ名前の列が無い提案は、`column_id` を NULL にする（`column_name` は残る）。

---

### Task 1: 表の形と移行

**Files:**
- Create: `backend/internal/kanban/column_projects_migrate.go`
- Modify: `backend/internal/kanban/column_scope_migrate.go`、`backend/cmd/server/migrations.go`、`backend/cmd/server/migrations_test.go`、`database/init/001_schema.sql`、`backend/internal/kanban/mysql_test.go`（消す表の一覧）
- Test: `backend/internal/kanban/column_projects_migrate_test.go`

**Interfaces:**
- Produces: `func (r MySQLRepository) InitializeColumnProjects(ctx context.Context) error`、`var defaultColumnNames = []string{"Todo","Doing","Review","Done","Close"}`、`func insertColumn(ctx context.Context, tx *sql.Tx, projectID int64, name string, position int) (int64, error)`、`func insertDefaultColumns(ctx, tx, projectID) error`、表 `project_board_settings`。`insertColumn` は `project_ids=JSON_ARRAY(project_id)` も書く（書かないと、開いたままの前の画面が共通の列とみなす）。

- [ ] **Step 1: 失敗するテストを書く**（実 MySQL）。前の版の形に戻す補助 `sharedColumns(t, db)` を作る。`fk_board_columns_project`、`uq_board_columns_project_name`、`project_id`、`project_board_settings`、印を消し、`unique_column_name` を付け直す。結果は、読み出しの関数を使わず、表を直接引いて比べる。
  - プロジェクト 1、2、3（並び順は 3、1、2 の順で、使用中は 1）と、共有の列 Todo、Doing、Done、表示対象が [2] の「運用受付」、どこも使わない「空き」。アイテムを、2 の Doing、3 の Done、2 のゴミ箱、3 のアーカイブに置く。定期を 2 の Doing に、提案を 3 の Doing に置く。3 の別の提案は、3 に無い「運用受付」を指す。移行の後、それぞれが自分のプロジェクトの同じ名前の列を指し（「運用受付」を指す提案だけは NULL になり、3 に「運用受付」はできない）、名前と並び順が同じで、`updated_at` と `done_at` が変わらない。表示対象が空の列は、全部のプロジェクトにできる。「運用受付」は 2 だけ。
  - 表示対象が [2] なのに、3 のアイテムが指している列: 2 と 3 の両方にできる。
  - 表示対象が、もう無いプロジェクトだけの列: 並び順で先頭のプロジェクトに入る。
  - `user_list_filters`: 1 の行の id は 1 の列、2 の行の id は 2 の同じ名前の列になり、2 に無い列は外れる。JSON の `null` や数でない要素の行は、そのまま残って起動できる。
  - 設定: `free` と「Doing」を選んだ状態が、全部のプロジェクトに写る。「Doing」が無いプロジェクトは NULL。2 回目の起動で、変えた設定が上書きされない。
  - 途中で止まった状態: `project_id` だけある、一意の制約だけ替わった、手順 3 の後で NOT NULL の前、のそれぞれから、もう一度走らせて同じ形になる。
  - 手順 3 と 4 の間に前の版が書いた行: `project_id` が NULL の「Todo」（同じ名前がもうある）を、アイテム、定期、提案が指している。付け替わり、NULL の列は消える。
  - 前の版が作った、列の無いプロジェクト: 5 列ができ、`project_board_settings` の行は無いまま。
  - 前の版が、別のプロジェクトの列を指すアイテムを残した: 同じ名前の列に付け替わる。無い名前なら作る。
  - 2 回目の起動では、`board_columns`、`items`、`user_list_filters` の中身が変わらない。
  - 新しいデータベース（`001_schema.sql`）と、移行した後の `SHOW CREATE TABLE board_columns` が、列、索引、外部キーの点で同じ。
- [ ] **Step 2: 落ちることを確かめる**: `go test ./internal/kanban -run ColumnProjects`（`KANBAN_TEST_DSN` を付ける）
- [ ] **Step 3: 実装**

`001_schema.sql`:

```sql
CREATE TABLE board_columns (
 project_ids JSON NULL,
 id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
 project_id BIGINT NOT NULL,
 name VARCHAR(60) NOT NULL,
 position INT NOT NULL DEFAULT 0,
 created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
 UNIQUE KEY uq_board_columns_project_name (project_id, name),
 CONSTRAINT fk_board_columns_project FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE
) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
-- Keep in sync with backend/internal/kanban/column_projects_migrate.go (projectBoardSettingsDDL).
CREATE TABLE IF NOT EXISTS project_board_settings (
 project_id BIGINT NOT NULL PRIMARY KEY,
 card_layout VARCHAR(16) NOT NULL DEFAULT 'pack',
 mobile_board_column_id BIGINT NULL,
 CONSTRAINT fk_project_board_settings_project FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
INSERT INTO board_columns(id, project_id, project_ids, name, position) VALUES
 (1, 1, JSON_ARRAY(1), 'Todo', 0), (2, 1, JSON_ARRAY(1), 'Doing', 1), (3, 1, JSON_ARRAY(1), 'Done', 3),
 (4, 1, JSON_ARRAY(1), 'Review', 2), (5, 1, JSON_ARRAY(1), 'Close', 4);
```

`InitializeColumnScopes` は、`project_ids` の後に `addColumnIfMissing(ctx, "board_columns", "project_id", "ALTER TABLE board_columns ADD COLUMN project_id BIGINT NULL AFTER id")` を行う。2 つの起動が同時に足して片方が失敗したときは、`project_ids` と同じく、列の有無を確かめ直す。

`InitializeColumnProjects` は、専用の名前付きロック（`acquireNamedLock`）の中で次を行う。`migrations.go` では `InitializeProjectAIChat` の直後に置く。

```go
func (r MySQLRepository) InitializeColumnProjects(ctx context.Context) error {
	// ... lock ...
	if _, err := r.DB.ExecContext(ctx, projectBoardSettingsDDL); err != nil { ... }
	if err := r.swapColumnNameKey(ctx); err != nil { ... }   // ADD UNIQUE KEY uq..., DROP INDEX unique_column_name
	if err := r.splitColumns(ctx); err != nil { ... }        // one transaction
	return r.requireColumnProject(ctx)                       // MODIFY project_id NOT NULL, ADD CONSTRAINT fk...
}
```

`splitColumns` の 1 つのトランザクション（列とプロジェクトの一覧は、始めに 1 回だけ読む）:

1. `SELECT id,name,position,project_id,project_ids FROM board_columns ORDER BY id FOR UPDATE` と、`SELECT id FROM projects ORDER BY position,id`。無いプロジェクトを指す `project_id` は NULL とみなす。
2. 列ごとに、指しているプロジェクトを `items` と `recurring_rules` から `UNION` で読む。
3. `project_id` が NULL の列ごとに、`columnHomes(scope, refs, projects) []int64`（純粋な関数。id の昇順。どこも使わない列は、並び順で先頭のプロジェクトだけ）で、使うプロジェクトを決める。返した中で id が最も小さいプロジェクトに、同じ名前の列が無ければ元の行を割り当て、残りは `ensureColumn(projectID, name, position)`（`SELECT id … WHERE project_id=? AND name=?`、無ければ `insertColumn`）。名前の比較は必ず SQL で行い、照合順序を Go でまねない。
4. Todo が無いプロジェクトごとに、標準の列のうち無いものを作る。列が 1 つも無ければ 0〜4、あれば末尾に続ける。
5. 3 つの表ごとに、次で違う組を探し、`ensureColumn` の列へ付け替える。`project_ai_proposals` だけは列を作らず、同じ名前の列が無ければ NULL にする。

```sql
SELECT DISTINCT t.project_id, t.column_id, c.name, c.position FROM items t JOIN board_columns c ON c.id=t.column_id
WHERE NOT (c.project_id <=> t.project_id);
UPDATE items SET column_id=?, updated_at=updated_at WHERE project_id=? AND column_id=?;
```

6. `user_list_filters` を `FOR UPDATE` で読み、`board_status_ids` と `backlog_status_ids` を、行のプロジェクトの同じ名前の列に替える（重複は除き、無ければ外す）。変わった行だけ書き、読めない値の行は飛ばす。
7. `DELETE FROM board_columns WHERE project_id IS NULL`。
8. `UPDATE board_columns SET project_ids=JSON_ARRAY(project_id) WHERE project_ids IS NULL OR project_ids<>JSON_ARRAY(project_id)`。
9. `INSERT IGNORE` で印 `board_settings_split` を付け、付いたときだけ、`board_settings` の `card_layout` と、`mobile_board_column_id` が指していた列の名前（手順 1 で読んだ一覧から引く）を、全部のプロジェクトへ写す。

- [ ] **Step 4: 通ることを確かめる**（新しいデータベースと、前の版のデータベースの両方）

### Task 2: 読み出しと設定

**Files:**
- Modify: `column_order.go`、`column_scope.go`、`board_settings.go`、`board_settings_migrate.go`、`repository.go`、`board_response.go`、`model.go`、`handler.go`、`list_filter.go`、`list_filter_migrate.go`、`project.go`、`archive.go`、`user_active_project.go`
- Test: `board_meta_integration_test.go`、`board_settings_*_test.go`、`handler_test.go`、`project_outsider_routes_test.go`、`list_filter_integration_test.go`

**Interfaces:**
- Consumes: Task 1 の表。
- Produces:

```go
// Column gets ProjectID int64 `json:"-"`; ProjectIDs is always []int64{ProjectID}.

// projectColumns are the columns of one project, in the order they were read. Look columns up here,
// never in the list of every project: the same name exists in each of them.
type projectColumns []Column

func columnsOf(all []Column, projectID int64) projectColumns
func (cols projectColumns) byID(id int64) (Column, error)     // ErrColumn
func (cols projectColumns) byName(name string) (Column, bool) // case-insensitive, as the unique key is
func (cols projectColumns) entry(name string) (Column, error) // same name, Todo, first by position; ErrColumn when empty

func projectBoardSettings(ctx context.Context, q settingsQuery, projectID int64) (layout string, mobileColumnID int64, err error)
PatchBoardSettings(ctx context.Context, patch BoardSettingsPatch, projectID int64) (BoardSettings, []Item, error) // 0: the active project after the patch
```

- [ ] **Step 1: 失敗するテストを書く**。どれも、2 つのプロジェクトに同じ名前の列がある状態で確かめる。
  - `GET /api/board`、`/api/board/meta` は、`projectId`、無ければ使用中のプロジェクトの列だけを返し、`projectIds` は `[そのプロジェクト]`。使えるプロジェクトが無い利用者には、空の列で 200。
  - 限定 API キーの `GET /api/board` は、キーのプロジェクトの列と設定。`settings.activeProjectId` もキーのプロジェクト（今と同じ）。
  - 前の版のデータベースで `workspace_list_filter` の行が無いとき、起動時の移行が作るバックログの既定は Todo になる。
  - 参加していないプロジェクトの列の名前と id は、`meta`、`board`、設定の応答、エラーのどこにも出ない。
  - 設定は、プロジェクトごとに違う値を持つ。1 で `free` にしても 2 は `pack` のまま。行が無いプロジェクトは `pack` と Todo。
  - `PATCH` の `projectId` と `activeProjectId` を両方送ると、配置は `projectId` のもの。`projectId` が無ければ、変更後の使用中のプロジェクトのもの。
  - `pack` にしたときの並べ直しは、そのプロジェクトだけ。別のプロジェクトの `position` と `offset_y` は変わらない。応答のアイテムも同じプロジェクトのもの。
  - 別のプロジェクトの列を `mobileBoardColumnId` に送ると、無い列と同じ 400。
  - 使えるプロジェクトが無い管理者が、パスワードの日数だけを変えると 200。配置を変えると 400。
  - 絞り込みの列は、そのプロジェクトのものだけが残る。
- [ ] **Step 2: 落ちることを確かめる**
- [ ] **Step 3: 実装**
  - `queryColumns` は `SELECT id,name,position,COALESCE(project_id,0)` を読む。`allows`、`visibleColumns`、`validateColumnProject`、`errColumnScope` は、Task 3 と 4 で使う所が無くなったら消す。
  - `loadBoardHead(ctx, tx, projectID)` は、`projectID`（0 なら使用中のプロジェクト）が使えるかを確かめ、列と設定をそのプロジェクトで読む。`scopeToProject` と `scopeBoardColumns` は消し、限定 API キーは `boardForRequest` でキーのプロジェクトを渡し、`Settings.ActiveProjectID` をそのプロジェクトに替える処理は残す。
  - `loadBoardSettings` は、使用中のプロジェクトとパスワードの日数だけを読む。配置を使う所（`createItemInTx`、`UpdateItem`、`repositionItemForProjectChange`、`RestoreArchivedItem`）は `projectBoardSettings` を呼ぶ。
  - `PatchBoardSettings` は、列、プロジェクトの順にロックしてから書く。書く値は `INSERT … ON DUPLICATE KEY UPDATE` で、送られた項目だけを変える。
  - `Columns(ctx)` は、呼び出した人が使えるプロジェクトの列だけを返す。`InitializeColumnProjects` より前に走る `lookupTodoColumnID` は、`Columns` ではなく、絞らない `queryColumns` を使う（この時点では `project_id` が NULL で、`Columns` では 1 つも返らない）。
- [ ] **Step 4: 通ることを確かめる**

### Task 3: 列とプロジェクトとアイテムの書き込み

**Files:**
- Modify: `column_order.go`、`repository.go`、`project.go`、`card_order.go`、`card_position.go`、`archive.go`、`trash.go`、`recurring.go`、`model.go`、`handler.go`、`http_transport.go`
- Test: `column_projects_integration_test.go`（新規）、既存の結合テスト

**Interfaces:**
- Consumes: Task 1 の `insertColumn`、`insertDefaultColumns`、Task 2 の `projectColumns`。
- Produces: `CreateColumn(ctx, projectID int64, name string) (Column, error)`、`ReorderColumns(ctx, projectID int64, columnIDs []int64) ([]Column, error)`（`ReorderProjectColumns` は無くす）、`GetColumnByName(ctx, projectID int64, name string) (Column, error)`（`WHERE project_id=? AND name=?`。今と同じく、`doing` でも Doing に当たる）。

- [ ] **Step 1: 失敗するテストを書く**
  - 列の追加: 1 と 2 に同じ名前を作れる。同じプロジェクトの重複は 409。位置は、そのプロジェクトの末尾。使えないプロジェクトと、使えるプロジェクトが無い利用者は 400。
  - 並べ替え: `projectId` を省くと使用中のプロジェクト。別のプロジェクトの列が混ざると、無い列と同じ 409。別のプロジェクトの `position` は変わらない。
  - プロジェクトの作成: 5 列が、この順でできる。同時に 2 つ作っても、デッドロックしない。列の追加と同時でも同じ。
  - プロジェクトの削除: 列と設定の行も消える。別のプロジェクトの列は残る。
  - アイテムの移動: 同じ名前（QA と qa も同じ）の列へ入る。無ければ Todo。Todo も無ければ先頭。`columnId` を一緒に送るとその列。前のプロジェクトの列を送ると 400。
  - Done から Done へ移すと、完了日時、ロードマップの確認済みは変わらず、履歴にステータスの変更が載らない。Done しか無い名前の列から Todo に入ると、完了日時と確認済みが消え、履歴に載る。
  - 起票、並べ替え、定期の作成と変更に、別のプロジェクトの列を渡すと、無い列と同じ応答。
  - 復元: ゴミ箱とアーカイブのアイテムが、自分のプロジェクトの元の列、無ければ Todo（アーカイブは Done）へ戻る。別のプロジェクトの Todo や Done を選ばない。
- [ ] **Step 2: 落ちることを確かめる**
- [ ] **Step 3: 実装**
  - `CreateProject` は、`lockColumnRows`、`projects` の順にロックし、`insertDefaultColumns` を呼ぶ。`DeleteProject` から表示対象の確認（`errProjectInScope`）を無くす。
  - `UpdateItem`:

```go
if p.ColumnID != nil || projectChanged {
	// Pure, and shared with the repository of the tests. The same name in another project is the same
	// status; the names are compared exactly, as the role of a column is.
	from, to, changed, err := placeInColumn(columnsOf(cols, sourceProjectID), columnsOf(cols, c.ProjectID), sourceColumnID, p.ColumnID)
	...
	if statusChanged = changed; statusChanged { c.DoneAt = transitionDoneAt(c.DoneAt, from.role().Finished(), to.role().Finished(), now) }
	c.ColumnID = to.ID
}
```

    位置の計算は列の id、確認済みの解除は `statusChanged` で決める。同じプロジェクトの中では、名前が違うことと id が違うことは同じ。
  - `reassignPositionsByOffsetY(ctx, tx, columns projectColumns)`。
  - `RestoreItem` と `findRestoreColumn` は、`columnsOf` で絞ってから選ぶ。
  - `UpdateRecurringRule` と `runOneRecurringRule`（`recurring_run.go`）は、どちらも列をロックしてからルールをロックする（今は逆）。片方だけ替えるとデッドロックになる。
- [ ] **Step 4: 通ることを確かめる**

### Task 4: 名前で引く処理と、プロジェクトをまたぐ処理

**Files:**
- Modify: `status_handler.go`、`assignee_handler.go`、`item_by_number_mutation.go`、`refined_handler.go`、`todo_count.go`、`sprint_handler_helpers.go`、`ai_project_chat_post.go`、`ai_project_chat_context.go`、`ai_project_tool_executor.go`、`ai_project_tool_get_item.go`、`ai_project_tool_search_items.go`、`ai_project_tool_propose.go`、`ai_project_tool_recurring.go`、`ai_project_search.go`、`ai_project_tools.go`（「追加した列は全プロジェクトに表示され」というモデルへの説明）
- Test: それぞれの既存のテストと、引数が変わる偽のリポジトリ（`handler_test.go`、`status_handler_test.go`、`refined_handler_test.go`、`backend/cmd/server/wiring_test.go` の `smallRepo`。埋め込みのため、直し忘れてもコンパイルは通り、実行時に panic する）

- [ ] **Step 1: 失敗するテストを書く**（1 と 2 の両方に Todo、Doing、Done がある）
  - `PATCH /api/items/by-number/{n}/status` は、アイテムのプロジェクトの列を選ぶ。そのプロジェクトに無い名前は、別のプロジェクトにあっても 400。
  - 整形しての起票は、使用中のプロジェクトの Todo に作り、AI を呼ぶ前に決めたプロジェクトを `CreateItem` に渡す（待つ間に使用中が変わっても、別のプロジェクトに作らない）。
  - 件数は、参加している全部のプロジェクトの Todo、Doing、Review を足す。参加していないプロジェクトの分は入らない。
  - 推奨ベロシティは、使用中ではないプロジェクトのスプリントでも、そのプロジェクトの Done を数える。
  - AI: 提案は会話のプロジェクトの列の id になる。またがる検索では、両方のプロジェクトの Doing が当たり、結果のステータスの名前が出る。プロンプトと `availableStatuses` は、名前を 1 回ずつ出す。使えないプロジェクトの列の名前は、どこにも出ない。
- [ ] **Step 2: 落ちることを確かめる**
- [ ] **Step 3: 実装**
  - `mutateItemByNumber` の `patch` は `func(card Item) (ItemPatch, error)` にする。
  - `CountVisibleStatuses` は、`JOIN board_columns b ON b.id=c.column_id` で `b.name` を数える。
  - `ItemSearch.ColumnID *int64` を `ColumnIDs []int64` にし、`c.column_id IN (…)` で絞る。`resolveSearchStatus` は、同じ名前（大文字と小文字を区別しない）の全部の id を返す。
  - `projectChatInput` は、`columns projectColumns`（会話のプロジェクト。提案に使う）と `searched []Column`（検索の範囲。会話だけなら `columns` と同じ）を持つ。ステータスの名前は `searched` で引き、結果に出す一覧は `uniqueColumnNames(searched)`。プロンプトでは `columns` の名前と、`searched` だけにある名前（検索にだけ使える）を分けて出す。
- [ ] **Step 4: 通ることを確かめる**。残った `allows`、`visibleColumns`、`validateColumnProject` を消す。

### Task 5: 表示対象の設定を無くし、画面を合わせる

**Files:**
- Delete: `backend/internal/kanban/column_scope_integration_test.go`、`frontend/src/app/column-scope-settings.{ts,html,css,spec.ts}`、`frontend/src/app/column-scope.{ts,spec.ts}`
- Modify: `backend/internal/kanban/column_scope.go`（移行で使う `checkColumnUsage` と `errColumnInUse` を `column_scope_migrate.go` へ移して消す）、`handler.go`、`http_transport.go`、`model.go`、`frontend/src/app/{api,api-board,board,backlog,recurring,item-columns,item-autosave,settings,projects}.ts`、`settings.html`、`project-ai-proposal-card.html`（「全プロジェクトに表示され」を「このプロジェクトに追加され」に）、`test/fake-project-server.ts`
- Test: `settings.spec.ts`、`projects.spec.ts`、`api*.spec.ts`、`item-autosave.spec.ts`、`item-detail-move.spec.ts`、`route_access_test.go`、`testdata/routes.golden.txt`、`board_meta_handler_test.go`、`column_order_handler_test.go`、`column_scope_test.go`（残る関数の分だけを移して消す）、`projectIds` での絞り込みを前提にした画面のテスト（`item-columns`、`recurring`、`item-detail`、`board-cached-return`、`backlog-cached-return`）

- [ ] **Step 1: 失敗するテストを書く**
  - `PUT /api/columns/{id}/projects` は 404。
  - 設定画面に「ステータスの表示対象」が無い。プロジェクトの削除の確認は「このプロジェクトのラベルとステータスも消えます。」。
  - 詳細: ほかの人がアイテムを移した後、前のプロジェクトの列の id で保存して 400 になったとき、ステータスの入力を保存済みの値へ戻し、`columnId` を送り直さない。一緒に送った題名などは、すぐに送り直されて保存される。ポーリングは前のプロジェクトと番号で読むので、移った先に追い付けない。そのため、断られたらアイテムを id で読み直し、プロジェクトが変わっていれば取り込む（Close の確定も同じ）。
  - 切り替えの直前の編集が前のプロジェクトに保存されることは、第 2 段階のテストで固定済み。落ちないことだけを確かめる。
  - 移動の後の保存が、移った先の列の id を送る（偽のサーバーは、プロジェクトごとに違う列の id を返す）。
- [ ] **Step 2: 落ちることを確かめる**
- [ ] **Step 3: 実装**。`columnsForProject` を使う所は、応答の列をそのまま使う。`ItemAutosave` の保存の失敗では、400 で `columnId` を送っていたら、`retryFields` に足した後で `adoptColumn(this.item()!.columnId)` を呼び、ほかの項目が残っていれば `schedule()` で送り直す。2 回目は `columnId` を含まないので、繰り返さない。
- [ ] **Step 4: 通ることを確かめる**: 画面の全部のテスト、`tsc`、`ng build`

### Task 6: 文書と補助の道具

**Files:** `README.md`、`SECURITY.md`、`docs/api.md`、`docs/openapi.yaml`、`mcp/README.md`、`mcp/src/tools.ts`（説明の文だけ）、`scripts/smoke.py`、`docs/superpowers/specs/2026-12-24-card402-project-columns-design.md`（`project_id` を足す場所）

- [ ] README: 「ステータスの表示対象」の節を、列がプロジェクトごとであることの説明に替える。公開の手順に次を足す。先に MCP を第 2 段階の版で作り直す。公開が終わってもう一度起動し直すまで、プロジェクトの作成と削除、列の追加をしない。前の版へは戻さない（列の名前の一意の制約が違う）。公開の前から開いていた画面が絞り込みを保存すると、ステータスの選択が外れることがあり、選び直せば直る。
- [ ] SECURITY: 列の名前と設定が、参加者だけに見えること。移動したアイテムの履歴に、前のプロジェクトの列の名前が残ること。
- [ ] `docs/api.md`、`docs/openapi.yaml`: 対象のプロジェクトの決め方、`PUT /api/columns/{id}/projects` の削除、`projectIds`、移動したときの列の決まり方、「まだ全プロジェクトに効く」の削除。`python3 scripts/check-openapi-routes.py`。
- [ ] `scripts/smoke.py`: 最初の 3 列の比較を、Todo、Doing、Review、Done、Close の 5 列に替える。
- [ ] 日本語と英語の両方で、共有の列を前提にした記述を探す（`共通`、`全プロジェクト`、`shared`、`every project`、`all projects`）。

### Task 7: 全体の確認

- [ ] Go の全件（MySQL あり、なし）、画面の全件、MCP の全件、`go vet`、`gofmt`、`tsc`、`ng build`、`check-openapi-routes.py`。
- [ ] 主な条件を 1 つずつ外し、テストが落ちることを確かめる（移行の各手順、`columnsOf` の絞り込み、`statusChanged`、詰め直しの範囲、AI の列の分け方）。
- [ ] 使い捨ての MySQL に、main の版のサーバーで、プロジェクト、列、アイテム、定期、絞り込みを作る。新しい版を起動し、表を直接引いて、名前と件数が前と同じことを確かめる。もう一度起動して、変わらないことを確かめる。
- [ ] ブラウザーで、切り替え、列の追加と並べ替え、配置の切り替え、詳細からの移動、プロジェクトの作成と削除、アーカイブからの復元を見る。

## 扱わないこと

- 設計の「扱わないこと」。
- dev-flow-kit のコマンドと `audit-cards.py` の `projectId`。別のカードにし、第 3 段階を公開する前に直す。
