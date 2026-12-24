# #400 プロジェクトの参加者の権限 第 2 段階 実装プラン

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 使用中のプロジェクトを利用者ごとに分け、1 人の切り替えがほかの人に影響しないようにする。

**Architecture:** 設計書（`docs/superpowers/specs/2026-12-24-card400-project-members-design.md`）の「分けて出す順」の 2。選択は `user_active_projects` に保存する。使用中のプロジェクトを決める処理は、設定を読む `loadBoardSettings` の代わりに、ctx の利用者の選択で上書きする `loadUserBoardSettings` を使う。どのプロジェクトを開くかの規則（`resolveActiveProjectID`）は変えない。

**Tech Stack:** Go、MySQL 8.4

## Global Constraints

- 応答の形は変えない。画面の変更はない。参加で絞らない（第 4 段階で行う）。
- 一度も選んでいない利用者は、これまでの共有の値を使う。利用者の選択では共有の値を書き換えない。
- 利用者がいない ctx（定期ジョブ、道具）は、共有の値を読み書きする。
- カードの配置だけを知りたい処理（`archive.go`、`repositionItemForProjectChange`、`UpdateItem`）は `loadBoardSettings` のままにする。
- 気をつける過去の知見: L-841（省略した設定は保存された値のまま）、L-1213（テスト用 DB の削除の順）、L-7649（移行がスキーマの書き漏れを隠す）。

---

### Task 1: 利用者ごとの使用中のプロジェクト

**Files:**
- Create: `backend/internal/kanban/user_active_project.go`、`backend/internal/kanban/user_active_project_migrate.go`、`backend/internal/kanban/user_active_project_test.go`
- Modify: `database/init/001_schema.sql`、`backend/cmd/server/migrations.go`、`backend/internal/kanban/backlog.go`、`backend/internal/kanban/board_settings.go`、`backend/internal/kanban/project.go`、`backend/internal/kanban/repository.go`、`backend/internal/kanban/project_order.go`、`backend/internal/kanban/model.go`（コメント）
- Test: `backend/cmd/server/migrations_test.go`、`backend/internal/kanban/handler_test.go`（memoryRepo）、`backend/internal/kanban/mysql_test.go`、`backend/internal/kanban/project_board_query_test.go`、`backend/internal/kanban/project_handler_test.go`、`backend/internal/kanban/project_integration_test.go`、`backend/internal/kanban/users_migrate_test.go`

**Interfaces:**
- Consumes: `CurrentUser(ctx)`、`resolveActiveProjectID`
- Produces: `loadUserBoardSettings(ctx, q settingsQuery) (BoardSettings, error)`、`saveActiveProject(ctx, tx, projectID) error`、`MySQLRepository.InitializeUserActiveProjects(ctx) error`

- [ ] **Step 1: テストを足す**

```diff
diff --git a/backend/internal/kanban/backlog_reorder_lock_integration_test.go b/backend/internal/kanban/backlog_reorder_lock_integration_test.go
index d7812531..af6c589d 100644
--- a/backend/internal/kanban/backlog_reorder_lock_integration_test.go
+++ b/backend/internal/kanban/backlog_reorder_lock_integration_test.go
@@ -123,13 +123,13 @@ func waitForRowLockWait(t *testing.T, db *sql.DB, base int, done <-chan error, w
 		select {
 		case err := <-done:
 			release()
-			t.Fatalf("%s finished (err=%v) while the card was row-locked by another transaction", what, err)
+			t.Fatalf("%s finished (err=%v) while the row was locked by another transaction", what, err)
 		default:
 		}
 		if time.Now().After(deadline) {
 			release()
 			<-done
-			t.Fatalf("%s never waited on the held card", what)
+			t.Fatalf("%s never waited on the held row", what)
 		}
 		time.Sleep(5 * time.Millisecond)
 	}
diff --git a/backend/internal/kanban/handler_test.go b/backend/internal/kanban/handler_test.go
index 30f144e1..e570f3d7 100644
--- a/backend/internal/kanban/handler_test.go
+++ b/backend/internal/kanban/handler_test.go
@@ -6,6 +6,7 @@ import (
 	"encoding/json"
 	"errors"
 	"fmt"
+	"maps"
 	"net/http"
 	"net/http/httptest"
 	"slices"
@@ -38,6 +39,7 @@ type memoryRepo struct {
 	cardTemplateIDs          map[int64][]int64
 	defaultTemplateIDs       []int64
 	settings                 BoardSettings
+	userActive               map[int64]int64 // user_active_projects
 	settingsFail             error
 	boardMetaFail            error
 	boardCalls               atomic.Int64
@@ -147,6 +149,7 @@ func fresh() *memoryRepo {
 		nextUserID: 2,
 		sessions:   map[string]Session{},
 		aclEntries: map[int64]ItemACL{},
+		userActive: map[int64]int64{},
 	}
 	m.putSession(Session{ID: HandlerTestSessionID, UserID: 1, ExpiresAt: now.Add(time.Hour), CreatedAt: now})
 	return m
@@ -157,15 +160,15 @@ func (m *memoryRepo) living(c Item) bool {
 
 func (m *memoryRepo) Board(ctx context.Context) (Board, error) {
 	m.boardCalls.Add(1)
-	return m.boardForScope(0)
+	return m.boardForScope(ctx, 0)
 }
 
-func (m *memoryRepo) BoardForProject(_ context.Context, projectID int64) (Board, error) {
+func (m *memoryRepo) BoardForProject(ctx context.Context, projectID int64) (Board, error) {
 	m.boardForProjectCalls.Add(1)
 	if projectID <= 0 || !m.projectExists(projectID) {
 		return Board{}, ErrProject
 	}
-	return m.boardForScope(projectID)
+	return m.boardForScope(ctx, projectID)
 }
 
 // sortedColumns returns a copy of the columns ordered by position, then id.
@@ -180,18 +183,18 @@ func (m *memoryRepo) sortedColumns() []Column {
 	return cols
 }
 
-func (m *memoryRepo) BoardMeta(_ context.Context) (BoardMeta, error) {
+func (m *memoryRepo) BoardMeta(ctx context.Context) (BoardMeta, error) {
 	m.boardMetaCalls.Add(1)
 	if m.boardMetaFail != nil {
 		return BoardMeta{}, m.boardMetaFail
 	}
 	cols := m.sortedColumns()
-	return BoardMeta{Columns: cols, Settings: m.resolvedSettings(cols)}, nil
+	return BoardMeta{Columns: cols, Settings: m.resolvedSettings(ctx, cols)}, nil
 }
 
-func (m *memoryRepo) ActiveProjectID(_ context.Context) (int64, error) {
+func (m *memoryRepo) ActiveProjectID(ctx context.Context) (int64, error) {
 	m.activeIDCalls.Add(1)
-	return m.resolvedActive(), nil
+	return m.resolvedActive(ctx), nil
 }
 
 func (m *memoryRepo) Columns(_ context.Context) ([]Column, error) {
@@ -216,10 +219,10 @@ func boardListShaped(it Item) Item {
 	return listShapedWithLimit(it, boardListDescriptionRunes)
 }
 
-func (m *memoryRepo) boardForScope(itemProjectID int64) (Board, error) {
+func (m *memoryRepo) boardForScope(ctx context.Context, itemProjectID int64) (Board, error) {
 	cols := m.sortedColumns()
-	active := m.resolvedActive()
-	settings := m.resolvedSettings(cols)
+	active := m.resolvedActive(ctx)
+	settings := m.resolvedSettings(ctx, cols)
 	scope, err := resolveItemListScope(active, itemProjectID, m.projects)
 	if err != nil {
 		return Board{}, err
@@ -238,12 +241,12 @@ func (m *memoryRepo) boardForScope(itemProjectID int64) (Board, error) {
 	})
 	return b, nil
 }
-func (m *memoryRepo) PatchBoardSettings(_ context.Context, patch BoardSettingsPatch) (BoardSettings, []Item, error) {
+func (m *memoryRepo) PatchBoardSettings(ctx context.Context, patch BoardSettingsPatch) (BoardSettings, []Item, error) {
 	if m.settingsFail != nil {
 		return BoardSettings{}, nil, m.settingsFail
 	}
 	prev := normalizeCardLayout(m.settings.CardLayout)
-	next, err := applyBoardSettingsPatch(m.settings, m.columns, m.projects, patch)
+	next, err := applyBoardSettingsPatch(m.userSettings(ctx), m.columns, m.projects, patch)
 	if err != nil {
 		return BoardSettings{}, nil, err
 	}
@@ -257,12 +260,16 @@ func (m *memoryRepo) PatchBoardSettings(_ context.Context, patch BoardSettingsPa
 		m.settings.MobileBoardColumnID = next.MobileBoardColumnID
 	}
 	if patch.ActiveProjectID != nil {
-		m.settings.ActiveProjectID = next.ActiveProjectID
+		if u, ok := CurrentUser(ctx); ok {
+			m.userActive[u.ID] = next.ActiveProjectID
+		} else {
+			m.settings.ActiveProjectID = next.ActiveProjectID
+		}
 	}
 	if patch.PasswordMaxAgeDays != nil {
 		m.settings.PasswordMaxAgeDays = next.PasswordMaxAgeDays
 	}
-	settings := m.resolvedSettings(m.columns)
+	settings := m.resolvedSettings(ctx, m.columns)
 	if !(prev == CardLayoutFree && m.settings.CardLayout == CardLayoutPack) {
 		return settings, nil, nil
 	}
@@ -291,7 +298,7 @@ func (m *memoryRepo) PatchBoardSettings(_ context.Context, patch BoardSettingsPa
 	}
 	// Match MySQL PatchBoardSettings: listOrderedCards uses cardListFields (500), not board 160.
 	items := []Item{}
-	scope := m.resolvedActive()
+	scope := m.resolvedActive(ctx)
 	for _, c := range m.cards {
 		if m.living(c) && c.ArchivedAt == nil && m.cardProjectID(c) == scope {
 			items = append(items, listShaped(c))
@@ -303,7 +310,7 @@ func (m *memoryRepo) PatchBoardSettings(_ context.Context, patch BoardSettingsPa
 		}
 		return cmp.Compare(a.ID, b.ID)
 	})
-	return m.resolvedSettings(m.columns), items, nil
+	return m.resolvedSettings(ctx, m.columns), items, nil
 }
 
 func (m *memoryRepo) UpdateBoardSettings(ctx context.Context, in BoardSettings) (BoardSettings, []Item, error) {
@@ -318,10 +325,19 @@ func (m *memoryRepo) UpdateBoardSettings(ctx context.Context, in BoardSettings)
 	}
 	return m.PatchBoardSettings(ctx, patch)
 }
-func (m *memoryRepo) resolvedActive() int64 {
-	return resolveActiveProjectID(m.settings.ActiveProjectID, m.projects)
+
+// userSettings matches loadUserBoardSettings.
+func (m *memoryRepo) userSettings(ctx context.Context) BoardSettings {
+	settings := m.settings
+	if u, ok := CurrentUser(ctx); ok && m.userActive[u.ID] != 0 {
+		settings.ActiveProjectID = m.userActive[u.ID]
+	}
+	return settings
+}
+func (m *memoryRepo) resolvedActive(ctx context.Context) int64 {
+	return resolveActiveProjectID(m.userSettings(ctx).ActiveProjectID, m.projects)
 }
-func (m *memoryRepo) resolvedSettings(cols []Column) BoardSettings {
+func (m *memoryRepo) resolvedSettings(ctx context.Context, cols []Column) BoardSettings {
 	layout := m.settings.CardLayout
 	if layout == "" {
 		layout = CardLayoutPack
@@ -329,7 +345,7 @@ func (m *memoryRepo) resolvedSettings(cols []Column) BoardSettings {
 	return BoardSettings{
 		CardLayout:          normalizeCardLayout(layout),
 		MobileBoardColumnID: resolveMobileBoardColumnID(m.settings.MobileBoardColumnID, cols),
-		ActiveProjectID:     m.resolvedActive(),
+		ActiveProjectID:     m.resolvedActive(ctx),
 		PasswordMaxAgeDays:  m.settings.PasswordMaxAgeDays,
 	}
 }
@@ -422,11 +438,11 @@ func (m *memoryRepo) compactColumn(columnID, projectID int64) {
 		m.cards[id] = c
 	}
 }
-func (m *memoryRepo) CreateItem(_ context.Context, in ItemInput) (Item, error) {
+func (m *memoryRepo) CreateItem(ctx context.Context, in ItemInput) (Item, error) {
 	if !m.validColumn(in.ColumnID) {
 		return Item{}, ErrColumn
 	}
-	projectID := m.resolvedActive()
+	projectID := m.resolvedActive(ctx)
 	if in.ProjectID != nil {
 		if *in.ProjectID <= 0 || !m.validProject(*in.ProjectID) {
 			return Item{}, ErrProject
@@ -571,7 +587,7 @@ func (m *memoryRepo) UpdateItem(ctx context.Context, id int64, p ItemPatch) (Ite
 	m.cards[id] = c
 	return c, nil
 }
-func (m *memoryRepo) ReorderItems(_ context.Context, orders []ItemColumnOrder) ([]Item, error) {
+func (m *memoryRepo) ReorderItems(ctx context.Context, orders []ItemColumnOrder) ([]Item, error) {
 	if err := validateItemOrder(orders); err != nil {
 		return nil, err
 	}
@@ -590,7 +606,7 @@ func (m *memoryRepo) ReorderItems(_ context.Context, orders []ItemColumnOrder) (
 	for _, order := range orders {
 		listed[order.ColumnID] = struct{}{}
 	}
-	active := m.resolvedActive()
+	active := m.resolvedActive(ctx)
 	existing := map[int64]Item{}
 	for _, c := range m.cards {
 		if !m.living(c) {
@@ -777,19 +793,19 @@ func (m *memoryRepo) ReorderColumns(_ context.Context, columnIDs []int64) ([]Col
 
 func (m *memoryRepo) Backlog(ctx context.Context) ([]Item, error) {
 	m.backlogCalls.Add(1)
-	return m.backlogForScope(0)
+	return m.backlogForScope(ctx, 0)
 }
 
-func (m *memoryRepo) BacklogForProject(_ context.Context, projectID int64) ([]Item, error) {
+func (m *memoryRepo) BacklogForProject(ctx context.Context, projectID int64) ([]Item, error) {
 	m.backlogCalls.Add(1)
 	if projectID <= 0 || !m.projectExists(projectID) {
 		return nil, ErrProject
 	}
-	return m.backlogForScope(projectID)
+	return m.backlogForScope(ctx, projectID)
 }
 
-func (m *memoryRepo) backlogForScope(itemProjectID int64) ([]Item, error) {
-	active := m.resolvedActive()
+func (m *memoryRepo) backlogForScope(ctx context.Context, itemProjectID int64) ([]Item, error) {
+	active := m.resolvedActive(ctx)
 	scope, err := resolveItemListScope(active, itemProjectID, m.projects)
 	if err != nil {
 		return nil, err
@@ -819,9 +835,9 @@ func (m *memoryRepo) projectExists(id int64) bool {
 }
 
 // BacklogOrder mirrors MySQLRepository.BacklogOrder: id and ACL columns only, in backlog order.
-func (m *memoryRepo) BacklogOrder(context.Context) ([]Item, error) {
+func (m *memoryRepo) BacklogOrder(ctx context.Context) ([]Item, error) {
 	m.backlogOrderCalls.Add(1)
-	cards, err := m.backlogForScope(0)
+	cards, err := m.backlogForScope(ctx, 0)
 	if err != nil {
 		return nil, err
 	}
@@ -834,11 +850,11 @@ func (m *memoryRepo) BacklogOrder(context.Context) ([]Item, error) {
 
 // ReorderBacklog validates the whole set first (nothing is written on a mismatch) and returns only the cards
 // whose position changed, ascending by new position. It never calls m.Backlog so call counters stay clean.
-func (m *memoryRepo) ReorderBacklog(_ context.Context, cardIDs []int64) ([]Item, error) {
+func (m *memoryRepo) ReorderBacklog(ctx context.Context, cardIDs []int64) ([]Item, error) {
 	if err := validateBacklogOrder(cardIDs); err != nil {
 		return nil, err
 	}
-	active := m.resolvedActive()
+	active := m.resolvedActive(ctx)
 	living := 0
 	for _, c := range m.cards {
 		if m.living(c) && m.cardProjectID(c) == active {
@@ -1017,6 +1033,7 @@ func (m *memoryRepo) DeleteProject(_ context.Context, id int64) error {
 	if n > 0 || len(m.projects) <= 1 {
 		return ErrProjectConflict
 	}
+	maps.DeleteFunc(m.userActive, func(_, projectID int64) bool { return projectID == id })
 	m.ensureSprints()
 	for sid, s := range m.sprints {
 		if s.ProjectID == id {
diff --git a/backend/internal/kanban/mysql_test.go b/backend/internal/kanban/mysql_test.go
index 94c6ea1b..a437d976 100644
--- a/backend/internal/kanban/mysql_test.go
+++ b/backend/internal/kanban/mysql_test.go
@@ -74,7 +74,7 @@ func mysqlTestDB(t *testing.T, suffix string) *sql.DB {
 		"weekly_reports",
 		"security_audit_events",
 		"user_github_accounts", "user_google_accounts", "user_api_keys",
-		"project_members",
+		"project_members", "user_active_projects",
 		"projects",
 		"users",
 		"board_settings",
@@ -180,8 +180,8 @@ func mysqlTestDB(t *testing.T, suffix string) *sql.DB {
 	if err = repo.InitializeUsers(t.Context()); err != nil {
 		t.Fatal(err)
 	}
-	// InitializeProjectMembers is left out on purpose: it would add whatever 001_schema.sql forgot,
-	// and TestInitializeProjectMembersMySQL compares the two.
+	// InitializeProjectMembers and InitializeUserActiveProjects are left out on purpose: they would add
+	// whatever 001_schema.sql forgot, and their tests compare the two.
 	// project_ai_messages references users, so it comes after InitializeUsers (same order as cmd/server).
 	if err = repo.InitializeProjectAIChat(t.Context()); err != nil {
 		t.Fatal(err)
diff --git a/backend/internal/kanban/project_board_query_test.go b/backend/internal/kanban/project_board_query_test.go
index f7af4a35..d5b934f5 100644
--- a/backend/internal/kanban/project_board_query_test.go
+++ b/backend/internal/kanban/project_board_query_test.go
@@ -17,7 +17,8 @@ func TestBoardQueryProjectIdScopesItemsWithoutChangingActive(t *testing.T) {
 	if err := json.Unmarshal(seed.Body.Bytes(), &other); err != nil {
 		t.Fatal(err)
 	}
-	activeBefore := repo.resolvedActive()
+	admin := withUser(t.Context(), repo.users[0])
+	activeBefore := repo.resolvedActive(admin)
 	if activeBefore == other.ID {
 		t.Fatal("expected default active to differ from other")
 	}
@@ -74,8 +75,8 @@ func TestBoardQueryProjectIdScopesItemsWithoutChangingActive(t *testing.T) {
 			t.Fatalf("scoped item project %d want %d", it.ProjectID, other.ID)
 		}
 	}
-	if repo.resolvedActive() != activeBefore {
-		t.Fatalf("DB/active changed: %d", repo.resolvedActive())
+	if repo.resolvedActive(admin) != activeBefore {
+		t.Fatalf("DB/active changed: %d", repo.resolvedActive(admin))
 	}
 
 	if w := request(h, "GET", "/api/board?projectId=0", ""); w.Code != 400 {
@@ -94,7 +95,8 @@ func TestBacklogQueryProjectIdScopesItemsWithoutChangingActive(t *testing.T) {
 	if err := json.Unmarshal(seed.Body.Bytes(), &other); err != nil {
 		t.Fatal(err)
 	}
-	activeBefore := repo.resolvedActive()
+	admin := withUser(t.Context(), repo.users[0])
+	activeBefore := repo.resolvedActive(admin)
 	todo := mustColumnID(t, h, "Todo")
 	if w := request(h, "POST", "/api/items", `{"columnId":`+itoa(todo)+`,"title":"on-active"}`); w.Code != 201 {
 		t.Fatalf("create: %s", w.Body)
@@ -127,7 +129,7 @@ func TestBacklogQueryProjectIdScopesItemsWithoutChangingActive(t *testing.T) {
 			t.Fatalf("item project %d", it.ProjectID)
 		}
 	}
-	if repo.resolvedActive() != activeBefore {
+	if repo.resolvedActive(admin) != activeBefore {
 		t.Fatal("active changed")
 	}
 	if w := request(h, "GET", "/api/backlog?projectId=0", ""); w.Code != 400 {
diff --git a/backend/internal/kanban/project_handler_test.go b/backend/internal/kanban/project_handler_test.go
index fc2686c8..04befff9 100644
--- a/backend/internal/kanban/project_handler_test.go
+++ b/backend/internal/kanban/project_handler_test.go
@@ -292,8 +292,8 @@ func TestActiveProjectSettingsHTTP(t *testing.T) {
 	if patched.Settings.ActiveProjectID != other.ID || patched.Settings.CardLayout != CardLayoutFree || patched.Settings.MobileBoardColumnID != 1 {
 		t.Fatalf("healed response: %+v", patched.Settings)
 	}
-	if repo.settings.ActiveProjectID != other.ID || repo.settings.CardLayout != CardLayoutFree {
-		t.Fatalf("raw healed: %+v", repo.settings)
+	if repo.userActive[1] != other.ID || repo.settings.ActiveProjectID != 999 || repo.settings.CardLayout != CardLayoutFree {
+		t.Fatalf("own choice %v, shared %+v", repo.userActive, repo.settings)
 	}
 	w = request(h, "GET", "/api/board", "")
 	if err := json.Unmarshal(w.Body.Bytes(), &board); err != nil || board.Settings.ActiveProjectID != other.ID {
@@ -305,8 +305,8 @@ func TestActiveProjectSettingsHTTP(t *testing.T) {
 			t.Fatalf("%s: %d %s", body, w.Code, w.Body)
 		}
 	}
-	if repo.settings.ActiveProjectID != other.ID {
-		t.Fatal("rejected patch changed raw")
+	if repo.userActive[1] != other.ID {
+		t.Fatal("rejected patch changed the choice")
 	}
 
 	empty := request(h, "POST", "/api/projects", `{"name":"empty"}`)
@@ -320,8 +320,8 @@ func TestActiveProjectSettingsHTTP(t *testing.T) {
 	if w = request(h, "DELETE", "/api/projects/"+itoa(doomed.ID), ""); w.Code != 204 {
 		t.Fatalf("delete active empty: %d %s", w.Code, w.Body)
 	}
-	if repo.settings.ActiveProjectID != doomed.ID {
-		t.Fatal("delete rewrote raw active")
+	if repo.settings.ActiveProjectID != 999 {
+		t.Fatal("delete rewrote the shared value")
 	}
 	w = request(h, "GET", "/api/board", "")
 	if err := json.Unmarshal(w.Body.Bytes(), &board); err != nil || board.Settings.ActiveProjectID != 1 {
diff --git a/backend/internal/kanban/project_integration_test.go b/backend/internal/kanban/project_integration_test.go
index d17d51ab..3880b0a2 100644
--- a/backend/internal/kanban/project_integration_test.go
+++ b/backend/internal/kanban/project_integration_test.go
@@ -58,6 +58,7 @@ func TestInitializeProjectsSeedsMainAndKeepsItemIdentity(t *testing.T) {
 	mustExec(t, db, `DROP TABLE IF EXISTS project_ai_messages`)
 	mustExec(t, db, `DROP TABLE IF EXISTS project_ai_conversations`)
 	mustExec(t, db, `DROP TABLE IF EXISTS project_members`)
+	mustExec(t, db, `DROP TABLE IF EXISTS user_active_projects`)
 	mustExec(t, db, `DROP TABLE projects`)
 
 	if err := r.InitializeProjects(ctx); err != nil {
diff --git a/backend/internal/kanban/users_migrate_test.go b/backend/internal/kanban/users_migrate_test.go
index bc00c9e2..7b68037e 100644
--- a/backend/internal/kanban/users_migrate_test.go
+++ b/backend/internal/kanban/users_migrate_test.go
@@ -27,6 +27,7 @@ func dropUsersTables(t *testing.T, db *sql.DB) {
 	mustExec(t, db, `ALTER TABLE items DROP FOREIGN KEY fk_items_created_by`)
 	mustExec(t, db, `ALTER TABLE projects DROP FOREIGN KEY fk_projects_created_by`)
 	mustExec(t, db, `DROP TABLE IF EXISTS project_members`)
+	mustExec(t, db, `DROP TABLE IF EXISTS user_active_projects`)
 	mustExec(t, db, `DROP TABLE IF EXISTS user_github_accounts`)
 	mustExec(t, db, `DROP TABLE IF EXISTS user_google_accounts`)
 	mustExec(t, db, `DROP TABLE IF EXISTS user_api_keys`)
diff --git a/backend/internal/kanban/user_active_project_test.go b/backend/internal/kanban/user_active_project_test.go
new file mode 100644
index 00000000..b59356e2
--- /dev/null
+++ b/backend/internal/kanban/user_active_project_test.go
@@ -0,0 +1,221 @@
+package kanban
+
+import (
+	"context"
+	"encoding/json"
+	"net/http"
+	"testing"
+	"time"
+)
+
+// Two users switch projects over HTTP. Every request that leaves projectId out must follow the
+// caller's own choice, on both repositories.
+func TestActiveProjectBelongsToTheUser(t *testing.T) {
+	t.Parallel()
+	m := fresh()
+	memberSession(t, m)
+	checkActiveProjectBelongsToTheUser(t, NewHandler(m), HandlerTestSessionID, "mem-sess")
+}
+
+func TestActiveProjectBelongsToTheUserMySQL(t *testing.T) {
+	db := mysqlTestDB(t, "")
+	mustExec(t, db, `DELETE FROM items`) // the sample items of 001_schema.sql
+	r := MySQLRepository{DB: db}
+	var ids [2]string
+	for i, name := range []string{"first", "second"} {
+		s, err := r.CreateSession(t.Context(), apiKeyTestUser(t, r, name, RoleMember).ID, time.Now().UTC())
+		if err != nil {
+			t.Fatal(err)
+		}
+		ids[i] = s.ID
+	}
+	checkActiveProjectBelongsToTheUser(t, NewHandler(r), ids[0], ids[1])
+}
+
+func checkActiveProjectBelongsToTheUser(t *testing.T, h http.Handler, switcher, other string) {
+	call := func(session, method, path, body string, want int, out any) {
+		t.Helper()
+		res := requestWithCookie(h, method, path, body, session)
+		if res.Code != want {
+			t.Fatalf("%s %s = %d %s, want %d", method, path, res.Code, res.Body, want)
+		}
+		if out != nil {
+			if err := json.Unmarshal(res.Body.Bytes(), out); err != nil {
+				t.Fatal(err)
+			}
+		}
+	}
+	var before Board
+	call(other, "GET", "/api/board", "", 200, &before)
+	shared, column := before.Settings.ActiveProjectID, itoa(before.Columns[0].ID)
+	var p Project
+	call(switcher, "POST", "/api/projects", `{"name":"mine"}`, 201, &p)
+	var patched struct{ Settings BoardSettings }
+	call(switcher, "PATCH", "/api/board/settings", `{"activeProjectId":`+itoa(p.ID)+`}`, 200, &patched)
+	if patched.Settings.ActiveProjectID != p.ID {
+		t.Errorf("PATCH answered active %d, want %d", patched.Settings.ActiveProjectID, p.ID)
+	}
+
+	for _, c := range []struct {
+		who, session string
+		project      int64
+	}{{"switcher", switcher, p.ID}, {"other", other, shared}} {
+		var a, b Item
+		call(c.session, "POST", "/api/items", `{"columnId":`+column+`,"title":"a"}`, 201, &a)
+		call(c.session, "POST", "/api/items", `{"columnId":`+column+`,"title":"b"}`, 201, &b)
+		if a.ProjectID != c.project {
+			t.Errorf("%s: created in project %d, want %d", c.who, a.ProjectID, c.project)
+		}
+		// Both answer 409 when the ids are not the living items of the project in use.
+		order := `[` + itoa(b.ID) + `,` + itoa(a.ID) + `]`
+		call(c.session, "PUT", "/api/backlog/order", `{"itemIds":`+order+`}`, 200, nil)
+		call(c.session, "PUT", "/api/items/order", `{"columns":[{"columnId":`+column+`,"itemIds":`+order+`}]}`, 200, nil)
+		var got Item
+		call(c.session, "GET", "/api/items/by-number/"+itoa(a.Number), "", 200, &got)
+		if got.ID != a.ID {
+			t.Errorf("%s: by-number gave item %d, want %d", c.who, got.ID, a.ID)
+		}
+
+		var board Board
+		var meta BoardMeta
+		var backlog struct{ Items []Item }
+		call(c.session, "GET", "/api/board", "", 200, &board)
+		call(c.session, "GET", "/api/board/meta", "", 200, &meta)
+		call(c.session, "GET", "/api/backlog", "", 200, &backlog)
+		if board.Settings.ActiveProjectID != c.project || meta.Settings.ActiveProjectID != c.project {
+			t.Errorf("%s: active = %d (board), %d (meta), want %d", c.who, board.Settings.ActiveProjectID, meta.Settings.ActiveProjectID, c.project)
+		}
+		// Going back to pack answers the items of the project in use.
+		var packed struct {
+			Settings BoardSettings
+			Items    []Item
+		}
+		call(c.session, "PATCH", "/api/board/settings", `{"cardLayout":"free"}`, 200, nil)
+		call(c.session, "PATCH", "/api/board/settings", `{"cardLayout":"pack"}`, 200, &packed)
+		if packed.Settings.ActiveProjectID != c.project {
+			t.Errorf("%s: PATCH cardLayout answered active %d, want %d", c.who, packed.Settings.ActiveProjectID, c.project)
+		}
+		for name, items := range map[string][]Item{"board": board.Items, "backlog": backlog.Items, "pack": packed.Items} {
+			if len(items) != 2 || items[0].ProjectID != c.project {
+				t.Errorf("%s: %s = %+v, want the 2 items of project %d", c.who, name, items, c.project)
+			}
+		}
+	}
+}
+
+func TestActiveProjectFallsBackToTheSharedValueMySQL(t *testing.T) {
+	db := mysqlTestDB(t, "")
+	r := MySQLRepository{DB: db}
+	ctx := withUser(t.Context(), apiKeyTestUser(t, r, "user", RoleMember))
+	create := func(name string) int64 {
+		t.Helper()
+		p, err := r.CreateProject(context.Background(), name)
+		if err != nil {
+			t.Fatal(err)
+		}
+		return p.ID
+	}
+	want := func(when string, id int64) {
+		t.Helper()
+		if got, err := r.ActiveProjectID(ctx); err != nil || got != id {
+			t.Errorf("%s: active = %d, %v, want %d", when, got, err, id)
+		}
+	}
+	shared, own := create("shared"), create("own")
+	if _, _, err := r.PatchBoardSettings(context.Background(), BoardSettingsPatch{ActiveProjectID: &shared}); err != nil {
+		t.Fatal(err)
+	}
+	want("never chose", shared)
+	if _, _, err := r.PatchBoardSettings(ctx, BoardSettingsPatch{ActiveProjectID: &own}); err != nil {
+		t.Fatal(err)
+	}
+	want("chose", own)
+	if raw := settingValue(t, db, settingKeyActiveProjectID); raw != itoa(shared) {
+		t.Errorf("shared value = %s, want %d: a user's choice must not move it", raw, shared)
+	}
+	if err := r.DeleteProject(ctx, own); err != nil {
+		t.Fatal(err)
+	}
+	want("chosen project deleted", shared)
+	if err := r.DeleteProject(ctx, shared); err != nil {
+		t.Fatal(err)
+	}
+	want("shared project deleted too", 1)
+}
+
+func TestInitializeUserActiveProjectsMySQL(t *testing.T) {
+	db := mysqlTestDB(t, "")
+	want := tableShape(t, db, "user_active_projects")
+	mustExec(t, db, `DROP TABLE user_active_projects`)
+	for range 2 {
+		if err := (MySQLRepository{DB: db}).InitializeUserActiveProjects(t.Context()); err != nil {
+			t.Fatal(err)
+		}
+	}
+	if got := tableShape(t, db, "user_active_projects"); got != want {
+		t.Errorf("got\n%s\nwant (001_schema.sql)\n%s", got, want)
+	}
+}
+
+// Saving the choice locks its project row, and repacking the cards locks the projects of the cards.
+// Another transaction that locks the projects in id order must not deadlock with the two together.
+func TestSwitchWithRepackLocksProjectsInOrderMySQL(t *testing.T) {
+	db := mysqlTestDB(t, "")
+	r := MySQLRepository{DB: db}
+	ctx := withUser(t.Context(), apiKeyTestUser(t, r, "switcher", RoleMember))
+	chosen, err := r.CreateProject(ctx, "chosen")
+	if err != nil {
+		t.Fatal(err)
+	}
+	free, pack := CardLayoutFree, CardLayoutPack
+	if _, _, err = r.PatchBoardSettings(ctx, BoardSettingsPatch{CardLayout: &free}); err != nil {
+		t.Fatal(err)
+	}
+	// Make the repack rewrite the sample cards of project 1.
+	if _, err = db.Exec(`UPDATE items SET position=position+7 WHERE project_id=1`); err != nil {
+		t.Fatal(err)
+	}
+	other, err := db.Begin()
+	if err != nil {
+		t.Fatal(err)
+	}
+	defer other.Rollback()
+	lock := func(id int64) {
+		t.Helper()
+		if err := other.QueryRow(`SELECT id FROM projects WHERE id=? FOR UPDATE`, id).Scan(new(int64)); err != nil {
+			t.Fatalf("lock project %d: %v", id, err)
+		}
+	}
+	lock(1)
+	base := rowLockWaits(t, db)
+	done := make(chan error, 1)
+	go func() {
+		_, _, err := r.PatchBoardSettings(ctx, BoardSettingsPatch{CardLayout: &pack, ActiveProjectID: &chosen.ID})
+		done <- err
+	}()
+	waitForRowLockWait(t, db, base, done, "switch with repack", func() { other.Rollback() })
+	lock(chosen.ID)
+	if err = other.Commit(); err != nil {
+		t.Fatal(err)
+	}
+	if err = <-done; err != nil {
+		t.Fatalf("switch with repack: %v", err)
+	}
+}
+
+func TestSwitchingAgainReplacesTheChoiceMySQL(t *testing.T) {
+	r := MySQLRepository{DB: mysqlTestDB(t, "")}
+	ctx := withUser(t.Context(), apiKeyTestUser(t, r, "switcher", RoleMember))
+	second, err := r.CreateProject(ctx, "second")
+	if err != nil {
+		t.Fatal(err)
+	}
+	for _, id := range []int64{second.ID, 1, second.ID} {
+		if _, _, err := r.PatchBoardSettings(ctx, BoardSettingsPatch{ActiveProjectID: &id}); err != nil {
+			t.Fatal(err)
+		}
+		if got, err := r.ActiveProjectID(ctx); err != nil || got != id {
+			t.Fatalf("active = %d, want %d (err=%v)", got, id, err)
+		}
+	}
+}
```

- [ ] **Step 2: 失敗を確かめる**

Run: `cd backend && go vet ./internal/kanban`
Expected: `InitializeUserActiveProjects` が無くてビルドに失敗する。

- [ ] **Step 3: 実装する**

```diff
diff --git a/backend/cmd/server/migrations.go b/backend/cmd/server/migrations.go
index 1ac4e3d1..56bc1582 100644
--- a/backend/cmd/server/migrations.go
+++ b/backend/cmd/server/migrations.go
@@ -59,6 +59,7 @@ func migrationSteps(repo kanban.MySQLRepository, getenv func(string) string) []m
 		{"InitializeUsers", repo.InitializeUsers},
 		// References both projects and users.
 		{"InitializeProjectMembers", repo.InitializeProjectMembers},
+		{"InitializeUserActiveProjects", repo.InitializeUserActiveProjects},
 		// project_ai_messages references users: it cannot be part of InitializeAIChat, which runs before InitializeUsers.
 		{"InitializeProjectAIChat", repo.InitializeProjectAIChat},
 		{"InitializeSessions", repo.InitializeSessions},
diff --git a/backend/cmd/server/migrations_test.go b/backend/cmd/server/migrations_test.go
index 0dda1a44..89b558a9 100644
--- a/backend/cmd/server/migrations_test.go
+++ b/backend/cmd/server/migrations_test.go
@@ -55,6 +55,7 @@ var startupOrder = []string{
 	"InitializeAIChat",
 	"InitializeUsers",
 	"InitializeProjectMembers",
+	"InitializeUserActiveProjects",
 	"InitializeProjectAIChat",
 	"InitializeSessions",
 	"InitializeUserAPIKeys",
diff --git a/backend/internal/kanban/backlog.go b/backend/internal/kanban/backlog.go
index 4e9f4a9c..b816d996 100644
--- a/backend/internal/kanban/backlog.go
+++ b/backend/internal/kanban/backlog.go
@@ -23,7 +23,7 @@ func (r MySQLRepository) loadBacklog(ctx context.Context, itemProjectID int64) (
 		return nil, err
 	}
 	defer tx.Rollback()
-	rawSettings, err := loadBoardSettings(ctx, tx)
+	rawSettings, err := loadUserBoardSettings(ctx, tx)
 	if err != nil {
 		return nil, err
 	}
diff --git a/backend/internal/kanban/board_settings.go b/backend/internal/kanban/board_settings.go
index 9c2ca90b..defc2fea 100644
--- a/backend/internal/kanban/board_settings.go
+++ b/backend/internal/kanban/board_settings.go
@@ -103,6 +103,8 @@ func applyBoardSettingsPatch(current BoardSettings, columns []Column, projects [
 	return next, nil
 }
 
+// loadBoardSettings reads the shared values only: ActiveProjectID is not the choice of the caller.
+// Use loadUserBoardSettings wherever the project in use matters.
 func loadBoardSettings(ctx context.Context, q interface {
 	QueryRowContext(context.Context, string, ...any) *sql.Row
 }) (BoardSettings, error) {
@@ -148,6 +150,13 @@ func loadBoardSettings(ctx context.Context, q interface {
 	return settings, nil
 }
 
+func upsertBoardSetting(ctx context.Context, tx *sql.Tx, key, value string) error {
+	_, err := tx.ExecContext(ctx, `
+INSERT INTO board_settings(setting_key, setting_value) VALUES(?, ?)
+ON DUPLICATE KEY UPDATE setting_value=VALUES(setting_value)`, key, value)
+	return err
+}
+
 func (r MySQLRepository) PatchBoardSettings(ctx context.Context, patch BoardSettingsPatch) (BoardSettings, []Item, error) {
 	tx, err := r.DB.BeginTx(ctx, nil)
 	if err != nil {
@@ -166,7 +175,7 @@ func (r MySQLRepository) PatchBoardSettings(ctx context.Context, patch BoardSett
 	if err != nil {
 		return BoardSettings{}, nil, err
 	}
-	current, err := loadBoardSettings(ctx, tx)
+	current, err := loadUserBoardSettings(ctx, tx)
 	if err != nil {
 		return BoardSettings{}, nil, err
 	}
@@ -174,34 +183,35 @@ func (r MySQLRepository) PatchBoardSettings(ctx context.Context, patch BoardSett
 	if err != nil {
 		return BoardSettings{}, nil, err
 	}
+	transitionToPack := current.CardLayout == CardLayoutFree && next.CardLayout == CardLayoutPack
+	if transitionToPack {
+		// Repacking locks the project rows of the moved cards (foreign keys) in board order, and saving
+		// the choice locks one more. Lock all of them in id order first, as CreateProject and
+		// ReorderProjects do, to avoid a deadlock. Without a repack only one project row is locked.
+		if err = lockProjectRowsForShare(ctx, tx); err != nil {
+			return BoardSettings{}, nil, err
+		}
+	}
 	if patch.CardLayout != nil {
 		if *patch.CardLayout != CardLayoutPack && *patch.CardLayout != CardLayoutFree {
 			return BoardSettings{}, nil, ErrBoardSettings
 		}
-		if _, err = tx.ExecContext(ctx, `
-INSERT INTO board_settings(setting_key, setting_value) VALUES(?, ?)
-ON DUPLICATE KEY UPDATE setting_value=VALUES(setting_value)`, settingKeyCardLayout, next.CardLayout); err != nil {
+		if err = upsertBoardSetting(ctx, tx, settingKeyCardLayout, next.CardLayout); err != nil {
 			return BoardSettings{}, nil, err
 		}
 	}
 	if patch.MobileBoardColumnID != nil {
-		if _, err = tx.ExecContext(ctx, `
-INSERT INTO board_settings(setting_key, setting_value) VALUES(?, ?)
-ON DUPLICATE KEY UPDATE setting_value=VALUES(setting_value)`, settingKeyMobileBoardColumnID, strconv.FormatInt(next.MobileBoardColumnID, 10)); err != nil {
+		if err = upsertBoardSetting(ctx, tx, settingKeyMobileBoardColumnID, strconv.FormatInt(next.MobileBoardColumnID, 10)); err != nil {
 			return BoardSettings{}, nil, err
 		}
 	}
 	if patch.ActiveProjectID != nil {
-		if _, err = tx.ExecContext(ctx, `
-INSERT INTO board_settings(setting_key, setting_value) VALUES(?, ?)
-ON DUPLICATE KEY UPDATE setting_value=VALUES(setting_value)`, settingKeyActiveProjectID, strconv.FormatInt(next.ActiveProjectID, 10)); err != nil {
+		if err = saveActiveProject(ctx, tx, next.ActiveProjectID); err != nil {
 			return BoardSettings{}, nil, err
 		}
 	}
 	if patch.PasswordMaxAgeDays != nil {
-		if _, err = tx.ExecContext(ctx, `
-INSERT INTO board_settings(setting_key, setting_value) VALUES(?, ?)
-ON DUPLICATE KEY UPDATE setting_value=VALUES(setting_value)`, settingKeyPasswordMaxAgeDays, strconv.Itoa(next.PasswordMaxAgeDays)); err != nil {
+		if err = upsertBoardSetting(ctx, tx, settingKeyPasswordMaxAgeDays, strconv.Itoa(next.PasswordMaxAgeDays)); err != nil {
 			return BoardSettings{}, nil, err
 		}
 	}
@@ -211,7 +221,6 @@ ON DUPLICATE KEY UPDATE setting_value=VALUES(setting_value)`, settingKeyPassword
 		ActiveProjectID:     resolveActiveProjectID(next.ActiveProjectID, projects),
 		PasswordMaxAgeDays:  next.PasswordMaxAgeDays,
 	}
-	transitionToPack := current.CardLayout == CardLayoutFree && next.CardLayout == CardLayoutPack
 	if !transitionToPack {
 		return settings, nil, tx.Commit()
 	}
diff --git a/backend/internal/kanban/model.go b/backend/internal/kanban/model.go
index f6ceb413..12874ca2 100644
--- a/backend/internal/kanban/model.go
+++ b/backend/internal/kanban/model.go
@@ -250,7 +250,7 @@ type Repository interface {
 	// BoardMeta returns the same columns and resolved settings as Board, without reading items.
 	BoardMeta(context.Context) (BoardMeta, error)
 	// ActiveProjectID returns the resolved active project id (same rule as Board's
-	// settings.activeProjectId) reading only settings and projects, not columns or items.
+	// settings.activeProjectId) reading only settings, the user's own choice and projects, not columns or items.
 	ActiveProjectID(context.Context) (int64, error)
 	// CountVisibleStatuses counts accessible Todo, Doing and Review items across all projects.
 	CountVisibleStatuses(context.Context, ItemSearchViewer) (StatusCounts, error)
diff --git a/backend/internal/kanban/project.go b/backend/internal/kanban/project.go
index 860559b6..71eeaab7 100644
--- a/backend/internal/kanban/project.go
+++ b/backend/internal/kanban/project.go
@@ -166,7 +166,7 @@ func resolvedActiveProjectID(ctx context.Context, q settingsQuery) (int64, error
 	if err != nil {
 		return 0, err
 	}
-	settings, err := loadBoardSettings(ctx, q)
+	settings, err := loadUserBoardSettings(ctx, q)
 	if err != nil {
 		return 0, err
 	}
diff --git a/backend/internal/kanban/project_order.go b/backend/internal/kanban/project_order.go
index 4503392e..11805c49 100644
--- a/backend/internal/kanban/project_order.go
+++ b/backend/internal/kanban/project_order.go
@@ -40,6 +40,11 @@ func lockProjectRows(ctx context.Context, tx *sql.Tx) ([]Project, error) {
 	return queryProjects(ctx, tx, `SELECT `+projectSelectCols+` FROM projects ORDER BY id FOR UPDATE`)
 }
 
+func lockProjectRowsForShare(ctx context.Context, tx *sql.Tx) error {
+	_, err := queryProjects(ctx, tx, `SELECT `+projectSelectCols+` FROM projects ORDER BY id FOR SHARE`)
+	return err
+}
+
 func sameProjectIDSet(existing []Project, requested []int64) bool {
 	if len(existing) != len(requested) {
 		return false
diff --git a/backend/internal/kanban/repository.go b/backend/internal/kanban/repository.go
index c9675cca..eacf9d21 100644
--- a/backend/internal/kanban/repository.go
+++ b/backend/internal/kanban/repository.go
@@ -161,7 +161,7 @@ func loadBoardHead(ctx context.Context, tx *sql.Tx) (boardHead, error) {
 	if err != nil {
 		return boardHead{}, err
 	}
-	rawSettings, err := loadBoardSettings(ctx, tx)
+	rawSettings, err := loadUserBoardSettings(ctx, tx)
 	if err != nil {
 		return boardHead{}, err
 	}
@@ -191,14 +191,14 @@ func (r MySQLRepository) BoardMeta(ctx context.Context) (BoardMeta, error) {
 	return BoardMeta{Columns: head.Columns, Settings: head.Settings}, tx.Commit()
 }
 
-// ActiveProjectID resolves the active project from settings and projects only.
+// ActiveProjectID resolves the active project from settings, the user's own choice and projects only.
 func (r MySQLRepository) ActiveProjectID(ctx context.Context) (int64, error) {
 	tx, err := r.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
 	if err != nil {
 		return 0, err
 	}
 	defer tx.Rollback()
-	rawSettings, err := loadBoardSettings(ctx, tx)
+	rawSettings, err := loadUserBoardSettings(ctx, tx)
 	if err != nil {
 		return 0, err
 	}
@@ -338,7 +338,7 @@ func createItemInTx(ctx context.Context, tx *sql.Tx, in ItemInput) (Item, error)
 	if err != nil {
 		return Item{}, err
 	}
-	layout, err := loadBoardSettings(ctx, tx)
+	settings, err := loadUserBoardSettings(ctx, tx)
 	if err != nil {
 		return Item{}, err
 	}
@@ -346,7 +346,7 @@ func createItemInTx(ctx context.Context, tx *sql.Tx, in ItemInput) (Item, error)
 	if err != nil {
 		return Item{}, err
 	}
-	projectID, err := resolveCreateProjectID(in, layout, projects)
+	projectID, err := resolveCreateProjectID(in, settings, projects)
 	if err != nil {
 		return Item{}, err
 	}
@@ -365,7 +365,7 @@ func createItemInTx(ctx context.Context, tx *sql.Tx, in ItemInput) (Item, error)
 		return Item{}, err
 	}
 	offsetY := 0
-	if layout.CardLayout == CardLayoutFree {
+	if settings.CardLayout == CardLayoutFree {
 		offsetY, err = nextFreeOffsetY(ctx, tx, in.ColumnID, projectID)
 		if err != nil {
 			return Item{}, err
diff --git a/database/init/001_schema.sql b/database/init/001_schema.sql
index d88d2e63..6502bc05 100644
--- a/database/init/001_schema.sql
+++ b/database/init/001_schema.sql
@@ -101,6 +101,12 @@ CREATE TABLE IF NOT EXISTS project_members (
  CONSTRAINT fk_project_members_project FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE,
  CONSTRAINT fk_project_members_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
 ) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
+CREATE TABLE IF NOT EXISTS user_active_projects (
+ user_id BIGINT NOT NULL PRIMARY KEY,
+ project_id BIGINT NOT NULL,
+ CONSTRAINT fk_user_active_projects_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
+ CONSTRAINT fk_user_active_projects_project FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE
+) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
 CREATE TABLE IF NOT EXISTS user_google_accounts (
  user_id BIGINT NOT NULL PRIMARY KEY,
  subject VARBINARY(255) NOT NULL UNIQUE,
diff --git a/backend/internal/kanban/user_active_project.go b/backend/internal/kanban/user_active_project.go
new file mode 100644
index 00000000..68c58e70
--- /dev/null
+++ b/backend/internal/kanban/user_active_project.go
@@ -0,0 +1,39 @@
+package kanban
+
+import (
+	"context"
+	"database/sql"
+	"errors"
+	"fmt"
+	"strconv"
+)
+
+// loadUserBoardSettings is loadBoardSettings with ActiveProjectID set to the project the user of
+// ctx chose. The shared value stays for a user who never chose one, and when ctx has no user.
+func loadUserBoardSettings(ctx context.Context, q settingsQuery) (BoardSettings, error) {
+	settings, err := loadBoardSettings(ctx, q)
+	if err != nil {
+		return BoardSettings{}, err
+	}
+	user, ok := CurrentUser(ctx)
+	if !ok {
+		return settings, nil
+	}
+	err = q.QueryRowContext(ctx, `SELECT project_id FROM user_active_projects WHERE user_id=?`, user.ID).Scan(&settings.ActiveProjectID)
+	if err != nil && !errors.Is(err, sql.ErrNoRows) {
+		return BoardSettings{}, fmt.Errorf("read active project of user %d: %w", user.ID, err)
+	}
+	return settings, nil
+}
+
+// saveActiveProject stores the choice of the user of ctx, or the shared value when ctx has no user.
+func saveActiveProject(ctx context.Context, tx *sql.Tx, projectID int64) error {
+	user, ok := CurrentUser(ctx)
+	if !ok {
+		return upsertBoardSetting(ctx, tx, settingKeyActiveProjectID, strconv.FormatInt(projectID, 10))
+	}
+	_, err := tx.ExecContext(ctx, `
+INSERT INTO user_active_projects(user_id, project_id) VALUES(?, ?)
+ON DUPLICATE KEY UPDATE project_id=VALUES(project_id)`, user.ID, projectID)
+	return err
+}
diff --git a/backend/internal/kanban/user_active_project_migrate.go b/backend/internal/kanban/user_active_project_migrate.go
new file mode 100644
index 00000000..485262f7
--- /dev/null
+++ b/backend/internal/kanban/user_active_project_migrate.go
@@ -0,0 +1,21 @@
+package kanban
+
+import (
+	"context"
+	"fmt"
+)
+
+// Keep in sync with database/init/001_schema.sql (user_active_projects).
+const userActiveProjectsDDL = `CREATE TABLE IF NOT EXISTS user_active_projects (
+ user_id BIGINT NOT NULL PRIMARY KEY,
+ project_id BIGINT NOT NULL,
+ CONSTRAINT fk_user_active_projects_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
+ CONSTRAINT fk_user_active_projects_project FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE
+) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci`
+
+func (r MySQLRepository) InitializeUserActiveProjects(ctx context.Context) error {
+	if _, err := r.DB.ExecContext(ctx, userActiveProjectsDDL); err != nil {
+		return fmt.Errorf("create user_active_projects: %w", err)
+	}
+	return nil
+}
```

- [ ] **Step 4: 通ることを確かめる**

Run: `cd backend && go vet ./... && go test ./...`
Run: `cd backend && KANBAN_TEST_DSN=<使い捨ての MySQL> go test ./internal/kanban -run 'ActiveProject|BoardQuery|BoardMeta|InitializeProjects|InitializeUsers|SwitchWithRepack|SwitchingAgain|Backlog'`
Expected: すべて成功。`loadUserBoardSettings` の呼び出しを 1 か所ずつ `loadBoardSettings` に戻すと、どれも `TestActiveProjectBelongsToTheUserMySQL` が落ちる。

- [ ] **Step 5: コミット**

`feat(project): 使用中のプロジェクトを利用者ごとに分ける`

### Task 2: 文書

**Files:**
- Modify: `README.md`（復元の前に削除する表）、`docs/openapi.yaml`、`mcp/README.md`、`mcp/src/tools.ts`、`frontend/src/app/project-session.ts`（コメント）、`frontend/src/app/app.spec.ts`（テスト名）、設計書とプラン

- [ ] **Step 1: 効く範囲と復元の手順を書く**

```diff
diff --git a/README.md b/README.md
index 27023b5a..422a3548 100644
--- a/README.md
+++ b/README.md
@@ -350,11 +350,11 @@ docker compose exec -T db sh -c 'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" exec mysqldump
 
 URLは起動時に `backend/internal/kanban/pr_link.go` が準備する補助表 `item_pr_links` に保存します（1アイテム複数行）。既存のアイテム・番号は変更しません。既存DBの更新では、APIを停止してバックアップを取り、新しいAPIとWebへ切り替えてください。起動時に旧スキーマ（1アイテム1行）から自動移行します。MySQLボリュームの削除や再初期化は不要です。古いAPIに戻してもURLデータは補助表に残りますが、古い画面では表示できません。
 
-更新前のバックアップから復元する場合は、ダンプに含まれない補助表が取り残されないよう、復元の前にAPIを止めて補助表を削除してください。取り残された行は、復元で戻ったアイテムやその後に作ったアイテムと内部IDが重なり、別のアイテムにPR URLや番号が付くおそれがあります。更新後に保存したPR URLは失われ、番号は次のAPI起動時に作成日時・内部ID順で採番し直されます。
+更新前のバックアップから復元する場合は、ダンプに含まれない補助表が取り残されないよう、復元の前にAPIを止めて補助表を削除してください。取り残された行は、復元で戻ったアイテムやその後に作ったアイテムと内部IDが重なり、別のアイテムにPR URLや番号が付くおそれがあります。`project_members`（プロジェクトの参加者）と`user_active_projects`（利用者ごとの使用中のプロジェクト）に残った行も、内部IDが重なった別のプロジェクトや利用者に適用されるおそれがあります。更新後に保存したPR URLは失われ、番号は次のAPI起動時に作成日時・内部ID順で採番し直されます。
 
 ```sh
 docker compose stop api
-docker compose exec -T db sh -c 'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" exec mysql --default-character-set=utf8mb4 -uroot "$MYSQL_DATABASE" -e "SET FOREIGN_KEY_CHECKS=0; DROP TABLE IF EXISTS item_history, item_pr_links, item_numbers, item_number_sequence;"'
+docker compose exec -T db sh -c 'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" exec mysql --default-character-set=utf8mb4 -uroot "$MYSQL_DATABASE" -e "SET FOREIGN_KEY_CHECKS=0; DROP TABLE IF EXISTS item_history, item_pr_links, item_numbers, item_number_sequence, project_members, user_active_projects;"'
 docker compose exec -T db sh -c 'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" exec mysql --default-character-set=utf8mb4 -uroot' < backups/<更新前のダンプ>.sql
 docker compose start api
 ```
diff --git a/docs/openapi.yaml b/docs/openapi.yaml
index 33d235e3..deb619cd 100644
--- a/docs/openapi.yaml
+++ b/docs/openapi.yaml
@@ -641,6 +641,7 @@ paths:
                 activeProjectId:
                   type: integer
                   format: int64
+                  description: 使用中のプロジェクト。呼び出した利用者にだけ効く（API キーでは持ち主）。一度も選んでいない利用者は、利用者ごとに分ける前の共有の値を使う
                 passwordMaxAgeDays:
                   type: integer
                   minimum: 0
diff --git a/frontend/src/app/app.spec.ts b/frontend/src/app/app.spec.ts
index 2a0599f1..805aa884 100644
--- a/frontend/src/app/app.spec.ts
+++ b/frontend/src/app/app.spec.ts
@@ -786,7 +786,7 @@ describe('App project URL deep link', () => {
     vi.restoreAllMocks();
   });
 
-  it('views the project from /?project= without patching shared settings', async () => {
+  it('views the project from /?project= without patching activeProjectId', async () => {
     const { api, session } = await setupAppAtUrl('/?project=2');
     expect(api.patchBoardSettings).not.toHaveBeenCalled();
     expect(session.activeId()).toBe(2);
diff --git a/frontend/src/app/project-session.ts b/frontend/src/app/project-session.ts
index ca81de26..0da64e70 100644
--- a/frontend/src/app/project-session.ts
+++ b/frontend/src/app/project-session.ts
@@ -292,7 +292,7 @@ export class ProjectSession {
   }
 
   /**
-   * Show a project from `/?project=` without persisting shared activeProjectId.
+   * Show a project from `/?project=` without persisting activeProjectId.
    * Notifies board/backlog to reload for `id` when listeners exist.
    */
   viewFromDeepLink(id: number): void {
diff --git a/mcp/README.md b/mcp/README.md
index af788268..fc35fb5a 100644
--- a/mcp/README.md
+++ b/mcp/README.md
@@ -65,13 +65,13 @@ npm run build
 
 ## ツール一覧
 
-アイテム操作の入力は公開 `number` / 列名のみ（内部 item `id` は取らない）。`projectId` 省略時はサーバの active project に委ねます。
+アイテム操作の入力は公開 `number` / 列名のみ（内部 item `id` は取らない）。`projectId` 省略時は、API キーの持ち主がサーバで選んでいる active project を使います（プロジェクト限定のキーでは、キーの対象）。
 
 | ツール | 用途 | 主な引数 |
 |--------|------|----------|
 | `list_projects` | プロジェクト一覧 | なし |
 | `get_board` | 列・アイテム・settings（アイテムの説明は先頭 500 文字まで、`solution` は空文字。全文は `get_item`） | なし |
-| `set_active_project` | アクティブプロジェクト切替 | **必須** `activeProjectId` |
+| `set_active_project` | アクティブプロジェクト切替（API キーの持ち主だけに効く。その人の画面も切り替わる） | **必須** `activeProjectId` |
 | `get_item` | 番号で取得 | **必須** `number`；任意 `projectId` |
 | `create_item` | 作成（列名を GET /api/board/meta から id 解決） | **必須** `title`, `description`, `column`；任意 `projectId`, `assignee` |
 | `update_status` | 列名で移動 | **必須** `number`, `status`；任意 `projectId` |
diff --git a/mcp/src/tools.ts b/mcp/src/tools.ts
index e159730a..ce30a2f3 100644
--- a/mcp/src/tools.ts
+++ b/mcp/src/tools.ts
@@ -176,7 +176,7 @@ export function registerTools(server: McpServer, client: HttpClient): void {
   server.registerTool(
     'set_active_project',
     {
-      description: 'Set the active project',
+      description: 'Set the active project of the API key owner (other users are not affected)',
       inputSchema: { activeProjectId: positiveInt },
     },
     async (args) => safeTool(() => handlers.set_active_project(args)),
```

- [ ] **Step 2: 確かめてコミット**

設計書とプランは、先に `docs:` で別にコミットする。

Run: `cd mcp && npm test && npx tsc --noEmit -p .`
Expected: 成功。`docs(api): 使用中のプロジェクトが利用者ごとであることを書く`
