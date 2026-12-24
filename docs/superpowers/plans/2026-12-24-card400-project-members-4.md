# #400 プロジェクトの参加者の権限 第 4 段階 実装プラン

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 参加者と管理者だけがプロジェクトを使えるようにし、作成者と管理者が参加者を管理できるようにする。

**Architecture:** 設計書（`docs/superpowers/specs/2026-12-24-card400-project-members-design.md`）の「分けて出す順」の 4。認証のときに参加しているプロジェクトを context に載せ、リポジトリの読み書きがそれで絞る。context に無いときは、何も見えないほうへ倒す。画面は、サーバが返す使用中のプロジェクトに従って移る。

**Tech Stack:** Go、MySQL 8.4、Angular 22、Vitest

## Global Constraints

- 参加していないプロジェクトの応答は、存在しないプロジェクトと本文まで同じにする。
- 引き継ぎ: 最初の起動で、その時点の全員を全プロジェクトの参加者にする。1 度だけ。
- 参加者の追加は 1 人 1 時間に 30 回まで。
- 使えるプロジェクトが 0 件のときの使用中の id は 0。

サーバの Task 1 と 2 は互いに依存する（判定が参加者の読み込みを使い、参加者の API が判定を使う）ので、Task 2 の後に 1 つのコミットにする。`handler.go` のうち `relatedItemsToSave` を呼ぶ行と、`item_acl_handler.go` から `requireEditOnRelatedPeerDiff` を消す変更だけは、Task 3 のコミットに入れる。どのコミットでもビルドとテストが通ることを確かめる。設計書とプランは、Task 1 の前に `docs:` で別にコミットする。

---

### Task 1: プロジェクトの使用の判定

**Files:**
- Create: `backend/internal/kanban/project_access.go`
- Modify: `backend/internal/kanban/ai_project_chat_image_handler.go`
- Modify: `backend/internal/kanban/ai_project_search.go`
- Modify: `backend/internal/kanban/api_key.go`
- Modify: `backend/internal/kanban/archive.go`
- Modify: `backend/internal/kanban/archive_handler.go`
- Modify: `backend/internal/kanban/auth_middleware.go`
- Modify: `backend/internal/kanban/backlog.go`
- Modify: `backend/internal/kanban/card_position.go`
- Modify: `backend/internal/kanban/etag_memo.go`
- Modify: `backend/internal/kanban/etag_revision_reply.go`
- Modify: `backend/internal/kanban/handler.go`
- Modify: `backend/internal/kanban/item_acl.go`
- Modify: `backend/internal/kanban/item_acl_handler.go`
- Modify: `backend/internal/kanban/item_acl_store.go`
- Modify: `backend/internal/kanban/model.go`
- Modify: `backend/internal/kanban/project.go`
- Modify: `backend/internal/kanban/project_handler.go`
- Modify: `backend/internal/kanban/project_members_migrate.go`
- Modify: `backend/internal/kanban/project_order.go`
- Modify: `backend/internal/kanban/recurring_handler.go`
- Modify: `backend/internal/kanban/refined_handler.go`
- Modify: `backend/internal/kanban/scheduler_job_auth.go`
- Modify: `backend/internal/kanban/sessions_handler.go`
- Modify: `backend/internal/kanban/sprint.go`
- Modify: `backend/internal/kanban/sprint_handler.go`
- Modify: `backend/internal/kanban/sprint_handler_helpers.go`
- Modify: `backend/internal/kanban/sprint_weekly_handler.go`
- Modify: `backend/internal/kanban/trash.go`
- Modify: `backend/internal/kanban/trash_handler.go`
- Modify: `backend/internal/kanban/weekly_report_repo.go`
- Test: `backend/internal/kanban/ai_project_chat_image_handler_test.go`
- Test: `backend/internal/kanban/ai_project_chat_memory_test.go`
- Test: `backend/internal/kanban/ai_project_chat_repo_test.go`
- Test: `backend/internal/kanban/ai_project_tool_view_test.go`
- Test: `backend/internal/kanban/ai_project_tools_test.go`
- Test: `backend/internal/kanban/api_key_project_test.go`
- Test: `backend/internal/kanban/archive_memory_test.go`
- Test: `backend/internal/kanban/assignee_handler_test.go`
- Test: `backend/internal/kanban/backlog_handler_test.go`
- Test: `backend/internal/kanban/board_settings_handler_test.go`
- Test: `backend/internal/kanban/card_order_handler_test.go`
- Test: `backend/internal/kanban/column_transition_integration_test.go`
- Test: `backend/internal/kanban/etag_memo_test.go`
- Test: `backend/internal/kanban/etag_revision_reply_test.go`
- Test: `backend/internal/kanban/free_layout_placement_test.go`
- Test: `backend/internal/kanban/handler_test.go`
- Test: `backend/internal/kanban/history_handler_test.go`
- Test: `backend/internal/kanban/item_acl_test.go`
- Test: `backend/internal/kanban/item_search_index_plan_integration_test.go`
- Test: `backend/internal/kanban/label_ai_test.go`
- Test: `backend/internal/kanban/label_test.go`
- Test: `backend/internal/kanban/offset_ys_validation_test.go`
- Test: `backend/internal/kanban/pr_title_access_test.go`
- Test: `backend/internal/kanban/project_members_migrate_test.go`
- Test: `backend/internal/kanban/repo_sql_helpers_integration_test.go`
- Test: `backend/internal/kanban/roadmap_batch_integration_test.go`
- Test: `backend/internal/kanban/roadmap_enrich_test.go`
- Test: `backend/internal/kanban/route_access_test.go`
- Test: `backend/internal/kanban/sprint_memory_test.go`
- Test: `backend/internal/kanban/status_handler_test.go`
- Test: `backend/internal/kanban/testdata/routes.golden.txt`
- Test: `backend/internal/kanban/todo_count_test.go`
- Test: `backend/internal/kanban/trash_list_test.go`
- Test: `backend/internal/kanban/trash_test.go`
- Test: `backend/internal/kanban/user_active_project_test.go`
- Test: `backend/internal/kanban/users_migrate_test.go`
- Test: `backend/internal/kanban/project_outsider_integration_test.go`
- Test: `backend/internal/kanban/project_outsider_routes_test.go`

**Interfaces:**
- Produces: `projectAccess`（`allows(id int64) bool`）、`withProjectAccess(ctx, access)`、`projectAccessFrom(ctx)`、`listAllProjects`、`loadAnyProject`

- [ ] **Step 1: テストを足す**

````diff
diff --git a/backend/internal/kanban/ai_project_chat_image_handler_test.go b/backend/internal/kanban/ai_project_chat_image_handler_test.go
index 058c237c..fa9fd6c7 100644
--- a/backend/internal/kanban/ai_project_chat_image_handler_test.go
+++ b/backend/internal/kanban/ai_project_chat_image_handler_test.go
@@ -18,2 +18,6 @@ func multipartImageRequest(t *testing.T, method, path, filename, contentType str
 	hdr.Set("Content-Type", contentType)
+	// Item attachments want to know what the file belongs to; the other routes ignore it.
+	if err := mw.WriteField("field", "description"); err != nil {
+		t.Fatal(err)
+	}
 	part, err := mw.CreatePart(hdr)
diff --git a/backend/internal/kanban/ai_project_chat_memory_test.go b/backend/internal/kanban/ai_project_chat_memory_test.go
index 758681e1..c88510a8 100644
--- a/backend/internal/kanban/ai_project_chat_memory_test.go
+++ b/backend/internal/kanban/ai_project_chat_memory_test.go
@@ -247,2 +247,3 @@ func (m *memoryRepo) searchViewerCanView(card Item, v ItemSearchViewer) bool {
 	state := aclStateFromItem(card)
+	state.ProjectID = m.cardProjectID(card)
 	if acl, ok := m.aclEntries[card.ID]; ok {
@@ -250,3 +251,3 @@ func (m *memoryRepo) searchViewerCanView(card Item, v ItemSearchViewer) bool {
 	}
-	viewer := User{ID: v.UserID, Role: RoleMember}
+	viewer := User{ID: v.UserID, Role: RoleMember, memberOf: v.Projects}
 	if v.Admin {
diff --git a/backend/internal/kanban/ai_project_chat_repo_test.go b/backend/internal/kanban/ai_project_chat_repo_test.go
index ddee9752..a04595ed 100644
--- a/backend/internal/kanban/ai_project_chat_repo_test.go
+++ b/backend/internal/kanban/ai_project_chat_repo_test.go
@@ -288,3 +288,3 @@ func mysqlSecondUserAndProject(t *testing.T, repo MySQLRepository) (User, Projec
 	}
-	return member, other
+	return joinProjects(t, repo, member, 1, other.ID), other
 }
@@ -379,2 +379,3 @@ func TestSearchProjectItemsMySQL(t *testing.T) {
 		t.Helper()
+		s.Viewer.Projects = allProjects()
 		items, err := repo.SearchProjectItems(ctx, 1, s)
@@ -422,3 +423,3 @@ func TestSearchProjectItemsMySQL(t *testing.T) {
 	}
-	items, err := repo.SearchProjectItems(ctx, 1, ItemSearch{Terms: []string{"アーカイブ"}})
+	items, err := repo.SearchProjectItems(ctx, 1, ItemSearch{Terms: []string{"アーカイブ"}, Viewer: ItemSearchViewer{Projects: allProjects()}})
 	if err != nil || len(items) != 1 || items[0].ArchivedAt == nil {
@@ -493,3 +494,3 @@ func TestSearchProjectItemsMySQL(t *testing.T) {
 	// 別プロジェクトは、そのプロジェクトの検索にだけ出る。
-	elsewhere, err := repo.SearchProjectItems(ctx, other.ID, ItemSearch{Terms: []string{"oauth"}})
+	elsewhere, err := repo.SearchProjectItems(ctx, other.ID, ItemSearch{Terms: []string{"oauth"}, Viewer: ItemSearchViewer{Projects: allProjects()}})
 	if err != nil || len(elsewhere) != 1 || elsewhere[0].Title != "OAuth 別プロジェクト" {
@@ -519,3 +520,3 @@ func TestSearchProjectItemsReturnsAtMost201MySQL(t *testing.T) {
 	}
-	items, err := repo.SearchProjectItems(t.Context(), 1, ItemSearch{Terms: []string{"大量"}})
+	items, err := repo.SearchProjectItems(t.Context(), 1, ItemSearch{Terms: []string{"大量"}, Viewer: ItemSearchViewer{Projects: allProjects()}})
 	if err != nil {
@@ -531,3 +532,3 @@ func TestProjectItemSearchSQLEscapesAndBinds(t *testing.T) {
 	from := time.Date(2026, 11, 26, 0, 0, 0, 0, tokyo)
-	query, args := projectItemSearchSQL(7, ItemSearch{Terms: []string{"50%_QQQ", "#12"}, ColumnID: &col, Assignee: "Sato", DueFrom: &from, SortByDue: true, Viewer: ItemSearchViewer{UserID: 7341}})
+	query, args := projectItemSearchSQL(7, ItemSearch{Terms: []string{"50%_QQQ", "#12"}, ColumnID: &col, Assignee: "Sato", DueFrom: &from, SortByDue: true, Viewer: ItemSearchViewer{UserID: 7341, Projects: someProjects([]int64{7})}})
 	// 利用者の語と閲覧者の ID は、SQL の文字列には入らない（すべてプレースホルダー）。
@@ -554,10 +555,16 @@ func TestProjectItemSearchSQLEscapesAndBinds(t *testing.T) {
 	want := `%50\%\_QQQ%`
-	if args[6] != want || args[0] != int64(7) || args[1] != int64(7341) || args[2] != int64(7341) || args[len(args)-1] != int64(12) {
+	if args[7] != want || args[0] != int64(7) || args[1] != int64(7) || args[2] != int64(7341) || args[3] != int64(7341) || args[len(args)-1] != int64(12) {
 		t.Fatalf("args=%v", args)
 	}
-	if due, ok := args[5].(time.Time); !ok || due.Location() != time.UTC || !due.Equal(from) {
-		t.Fatalf("due bound must be sent as UTC: %v", args[5])
+	if due, ok := args[6].(time.Time); !ok || due.Location() != time.UTC || !due.Equal(from) {
+		t.Fatalf("due bound must be sent as UTC: %v", args[6])
+	}
+	// 参加先が無い人の条件は常に偽で、対象のプロジェクトを省いても広がらない。
+	for _, project := range []int64{0, 7} {
+		if query, _ := projectItemSearchSQL(project, ItemSearch{Viewer: ItemSearchViewer{UserID: 7341}}); !strings.Contains(query, "AND FALSE") {
+			t.Fatalf("no projects: %s", query)
+		}
 	}
 	// 管理者は、作成者と許可の一覧を見ない（束縛する値も無い）。
-	query, args = projectItemSearchSQL(7, ItemSearch{Viewer: ItemSearchViewer{UserID: 7341, Admin: true}})
+	query, args = projectItemSearchSQL(7, ItemSearch{Viewer: ItemSearchViewer{UserID: 7341, Admin: true, Projects: allProjects()}})
 	if strings.Contains(query, "item_acl_entries") || !strings.Contains(query, "c.view_access") || len(args) != 1 {
@@ -570,3 +577,3 @@ func TestProjectItemSearchSQLEscapesAndBinds(t *testing.T) {
 	// FetchLimit shrinks LIMIT; OmitCommentMatch skips comment LIKE.
-	query, _ = projectItemSearchSQL(7, ItemSearch{FetchLimit: 11, Viewer: ItemSearchViewer{UserID: 1, Admin: true}})
+	query, _ = projectItemSearchSQL(7, ItemSearch{FetchLimit: 11, Viewer: ItemSearchViewer{UserID: 1, Admin: true, Projects: allProjects()}})
 	if !strings.HasSuffix(query, "LIMIT 11") {
@@ -574,3 +581,3 @@ func TestProjectItemSearchSQLEscapesAndBinds(t *testing.T) {
 	}
-	query, _ = projectItemSearchSQL(0, ItemSearch{Terms: []string{"zz"}, OmitCommentMatch: true, Viewer: ItemSearchViewer{UserID: 1, Admin: true}})
+	query, _ = projectItemSearchSQL(0, ItemSearch{Terms: []string{"zz"}, OmitCommentMatch: true, Viewer: ItemSearchViewer{UserID: 1, Admin: true, Projects: allProjects()}})
 	if strings.Contains(query, "item_comments") || !strings.HasPrefix(query, "SELECT "+cardListFields) {
@@ -696,3 +703,3 @@ func TestProjectItemSearchViewConditionMatchesCanViewMySQL(t *testing.T) {
 		}
-		return u
+		return joinProjects(t, repo, u, 1)
 	}
@@ -700,3 +707,4 @@ func TestProjectItemSearchViewConditionMatchesCanViewMySQL(t *testing.T) {
 	secondAdmin := user("admin2", RoleAdmin)
-	viewers := map[string]User{"admin": admin, "second admin": secondAdmin, "creator": creator, "view allowed": viewAllowed, "edit allowed": editAllowed, "not allowed": stranger}
+	outside := apiKeyTestUser(t, repo, "outside", RoleMember)
+	viewers := map[string]User{"admin": admin, "second admin": secondAdmin, "creator": creator, "view allowed": viewAllowed, "edit allowed": editAllowed, "not allowed": stranger, "not a member": outside}
 
@@ -749,3 +757,3 @@ func TestProjectItemSearchViewConditionMatchesCanViewMySQL(t *testing.T) {
 			}
-			state := ItemACLState{ViewAccess: view, EditAccess: edit, ViewUserIDs: entries[id].ViewUserIDs, EditUserIDs: entries[id].EditUserIDs}
+			state := ItemACLState{ProjectID: 1, ViewAccess: view, EditAccess: edit, ViewUserIDs: entries[id].ViewUserIDs, EditUserIDs: entries[id].EditUserIDs}
 			if createdBy.Valid {
@@ -774,3 +782,3 @@ func TestItemSearchCountSQLSharesFromWhereWithTheList(t *testing.T) {
 	}{
-		"empty":       {1, ItemSearch{}, []string{"c.deleted_at IS NULL", "c.project_id=?", "c.view_access"}},
+		"empty":       {1, ItemSearch{Viewer: ItemSearchViewer{Projects: allProjects()}}, []string{"c.deleted_at IS NULL", "c.project_id=?", "c.view_access"}},
 		"column":      {1, ItemSearch{ColumnID: &col}, []string{"c.column_id=?"}},
@@ -840,2 +848,3 @@ func TestSearchProjectItemsDoneRangeMySQL(t *testing.T) {
 	nums := func(s ItemSearch) []int64 {
+		s.Viewer.Projects = allProjects()
 		items, err := repo.SearchProjectItems(ctx, 1, s)
@@ -862,3 +871,3 @@ func TestSearchProjectItemsDoneRangeMySQL(t *testing.T) {
 	}
-	n, err := repo.CountItemSearch(ctx, 1, ItemSearch{DoneFrom: &from, DoneTo: &to, Terms: []string{"zzdone"}})
+	n, err := repo.CountItemSearch(ctx, 1, ItemSearch{DoneFrom: &from, DoneTo: &to, Terms: []string{"zzdone"}, Viewer: ItemSearchViewer{Projects: allProjects()}})
 	if err != nil {
@@ -879,2 +888,3 @@ func TestCountItemSearchMatchesSearchMySQL(t *testing.T) {
 	}
+	member = joinProjects(t, repo, member, other.ID)
 	mk := func(title string, projectID int64) Item {
diff --git a/backend/internal/kanban/ai_project_tool_view_test.go b/backend/internal/kanban/ai_project_tool_view_test.go
index 5d326057..7a978a5b 100644
--- a/backend/internal/kanban/ai_project_tool_view_test.go
+++ b/backend/internal/kanban/ai_project_tool_view_test.go
@@ -51,9 +51,9 @@ func TestViewableProjectItems(t *testing.T) {
 	}
-	if got := ids(&User{ID: member}); !equal(got, []int64{10, 13, 15}) {
+	if got := ids(&User{ID: member, memberOf: someProjects([]int64{1})}); !equal(got, []int64{10, 13, 15}) {
 		t.Fatalf("member sees %v", got)
 	}
-	if got := ids(&User{ID: stranger}); !equal(got, []int64{10, 15}) {
+	if got := ids(&User{ID: stranger, memberOf: someProjects([]int64{1})}); !equal(got, []int64{10, 15}) {
 		t.Fatalf("stranger sees %v", got)
 	}
-	if got := ids(&User{ID: owner}); !equal(got, []int64{10, 13, 14, 15}) {
+	if got := ids(&User{ID: owner, memberOf: someProjects([]int64{1})}); !equal(got, []int64{10, 13, 14, 15}) {
 		t.Fatalf("owner sees %v", got)
@@ -61,6 +61,6 @@ func TestViewableProjectItems(t *testing.T) {
 	// 許可の一覧が読めていなくても（空）、制限付きは持ち主以外に見せない。
-	if got := viewableProjectItems(items, map[int64]ItemACL{}, 1, &User{ID: member}, false); len(got) != 2 {
+	if got := viewableProjectItems(items, map[int64]ItemACL{}, 1, &User{ID: member, memberOf: someProjects([]int64{1})}, false); len(got) != 2 {
 		t.Fatalf("without entries a restricted item must stay hidden: %d", len(got))
 	}
-	if got := viewableProjectItems(nil, entries, 1, &User{ID: member}, false); got == nil || len(got) != 0 {
+	if got := viewableProjectItems(nil, entries, 1, &User{ID: member, memberOf: someProjects([]int64{1})}, false); got == nil || len(got) != 0 {
 		t.Fatalf("no items: %#v", got)
diff --git a/backend/internal/kanban/ai_project_tools_test.go b/backend/internal/kanban/ai_project_tools_test.go
index e04906a1..bfeb668d 100644
--- a/backend/internal/kanban/ai_project_tools_test.go
+++ b/backend/internal/kanban/ai_project_tools_test.go
@@ -191,3 +191,3 @@ func newToolFixture(t *testing.T) *toolFixture {
 	repo.putSession(Session{ID: "member-session", UserID: member.ID, ExpiresAt: now.Add(time.Hour), CreatedAt: now})
-	return &toolFixture{repo: repo, admin: repo.users[0], member: member, other: other}
+	return &toolFixture{repo: repo, admin: repo.users[0], member: repo.withMemberProjects(member), other: other}
 }
diff --git a/backend/internal/kanban/api_key_project_test.go b/backend/internal/kanban/api_key_project_test.go
index eebdfe8c..8139e609 100644
--- a/backend/internal/kanban/api_key_project_test.go
+++ b/backend/internal/kanban/api_key_project_test.go
@@ -50,3 +50,3 @@ func TestMySQLProjectAPIKeyLifecycle(t *testing.T) {
 	u := apiKeyTestUser(t, r, "key-project", RoleMember)
-	p, err := r.CreateProject(ctx, "API key scope")
+	p, err := r.CreateProject(withUser(ctx, u), "API key scope")
 	if err != nil {
diff --git a/backend/internal/kanban/archive_memory_test.go b/backend/internal/kanban/archive_memory_test.go
index b0546136..4b4cc554 100644
--- a/backend/internal/kanban/archive_memory_test.go
+++ b/backend/internal/kanban/archive_memory_test.go
@@ -7,4 +7,4 @@ import (
 
-func (m *memoryRepo) ListArchivedItems(_ context.Context, projectID int64, limit int, before int64) ([]Item, int64, error) {
-	if projectID <= 0 || !m.projectExists(projectID) {
+func (m *memoryRepo) ListArchivedItems(ctx context.Context, projectID int64, limit int, before int64) ([]Item, int64, error) {
+	if projectID <= 0 || !m.usableProject(ctx, projectID) {
 		return nil, 0, ErrProject
diff --git a/backend/internal/kanban/assignee_handler_test.go b/backend/internal/kanban/assignee_handler_test.go
index 44ba2180..e66ae8e3 100644
--- a/backend/internal/kanban/assignee_handler_test.go
+++ b/backend/internal/kanban/assignee_handler_test.go
@@ -13,6 +13,6 @@ func TestChangeAssigneeByNumber(t *testing.T) {
 	r.cards[22] = Item{
-		ID: 22, Number: 7, ColumnID: 1, Title: "keep", Description: "body",
+		ID: 22, ProjectID: 1, Number: 7, ColumnID: 1, Title: "keep", Description: "body",
 		PRURLs: []string{}, CreatedAt: time.Date(2026, 11, 14, 0, 0, 0, 0, time.UTC),
 	}
-	r.cards[7] = Item{ID: 7, Number: 22, ColumnID: 1, Title: "other", PRURLs: []string{}}
+	r.cards[7] = Item{ID: 7, ProjectID: 1, Number: 22, ColumnID: 1, Title: "other", PRURLs: []string{}}
 	h := NewHandler(r)
@@ -51,3 +51,3 @@ func TestChangeAssigneeByNumberValidation(t *testing.T) {
 	r := fresh()
-	r.cards[1] = Item{ID: 1, Number: 1, ColumnID: 1, Title: "t", PRURLs: []string{}}
+	r.cards[1] = Item{ID: 1, ProjectID: 1, Number: 1, ColumnID: 1, Title: "t", PRURLs: []string{}}
 	h := NewHandler(r)
@@ -110,3 +110,3 @@ func TestUpdateItemAssigneeByID(t *testing.T) {
 	r := fresh()
-	r.cards[5] = Item{ID: 5, Number: 9, ColumnID: 1, Title: "t", Description: "d", PRURLs: []string{}}
+	r.cards[5] = Item{ID: 5, ProjectID: 1, Number: 9, ColumnID: 1, Title: "t", Description: "d", PRURLs: []string{}}
 	h := NewHandler(r)
diff --git a/backend/internal/kanban/backlog_handler_test.go b/backend/internal/kanban/backlog_handler_test.go
index c49791c4..604e0edc 100644
--- a/backend/internal/kanban/backlog_handler_test.go
+++ b/backend/internal/kanban/backlog_handler_test.go
@@ -78,5 +78,5 @@ func TestReorderBacklogValidationAndConflict(t *testing.T) {
 		r := fresh()
-		r.cards[1] = Item{ID: 1, Number: 1, ColumnID: 1, Title: "A", BacklogPosition: 0}
-		r.cards[2] = Item{ID: 2, Number: 2, ColumnID: 1, Title: "B", BacklogPosition: 1}
-		r.cards[3] = Item{ID: 3, Number: 3, ColumnID: 3, Title: "C", BacklogPosition: 2}
+		r.cards[1] = Item{ID: 1, ProjectID: 1, Number: 1, ColumnID: 1, Title: "A", BacklogPosition: 0}
+		r.cards[2] = Item{ID: 2, ProjectID: 1, Number: 2, ColumnID: 1, Title: "B", BacklogPosition: 1}
+		r.cards[3] = Item{ID: 3, ProjectID: 1, Number: 3, ColumnID: 3, Title: "C", BacklogPosition: 2}
 		r.next = 4
@@ -129,4 +129,4 @@ func TestReorderBacklogStorageFailure(t *testing.T) {
 	mem := fresh()
-	mem.cards[1] = Item{ID: 1, Number: 1, ColumnID: 1, Title: "A", BacklogPosition: 0}
-	mem.cards[2] = Item{ID: 2, Number: 2, ColumnID: 1, Title: "B", BacklogPosition: 1}
+	mem.cards[1] = Item{ID: 1, ProjectID: 1, Number: 1, ColumnID: 1, Title: "A", BacklogPosition: 0}
+	mem.cards[2] = Item{ID: 2, ProjectID: 1, Number: 2, ColumnID: 1, Title: "B", BacklogPosition: 1}
 	r := backlogOrderFailureRepo{memoryRepo: mem, err: errors.New(internalSecret)}
@@ -148,3 +148,3 @@ func seedBacklogCards(n int) *memoryRepo {
 	for i := 1; i <= n; i++ {
-		r.cards[int64(i)] = Item{ID: int64(i), Number: int64(i), ColumnID: 1, Title: string(rune('A' + i - 1)), BacklogPosition: i - 1}
+		r.cards[int64(i)] = Item{ID: int64(i), ProjectID: 1, Number: int64(i), ColumnID: 1, Title: string(rune('A' + i - 1)), BacklogPosition: i - 1}
 	}
diff --git a/backend/internal/kanban/board_settings_handler_test.go b/backend/internal/kanban/board_settings_handler_test.go
index b083b394..f1175316 100644
--- a/backend/internal/kanban/board_settings_handler_test.go
+++ b/backend/internal/kanban/board_settings_handler_test.go
@@ -12,5 +12,5 @@ func TestUpdateBoardSettingsHandler(t *testing.T) {
 	repo := fresh()
-	repo.cards[1] = Item{ID: 1, Number: 1, ColumnID: 1, Title: "low", Position: 0, OffsetY: 320}
-	repo.cards[2] = Item{ID: 2, Number: 2, ColumnID: 1, Title: "high", Position: 1, OffsetY: 0}
-	repo.cards[3] = Item{ID: 3, Number: 3, ColumnID: 2, Title: "other", Position: 0, OffsetY: 80}
+	repo.cards[1] = Item{ID: 1, ProjectID: 1, Number: 1, ColumnID: 1, Title: "low", Position: 0, OffsetY: 320}
+	repo.cards[2] = Item{ID: 2, ProjectID: 1, Number: 2, ColumnID: 1, Title: "high", Position: 1, OffsetY: 0}
+	repo.cards[3] = Item{ID: 3, ProjectID: 1, Number: 3, ColumnID: 2, Title: "other", Position: 0, OffsetY: 80}
 	repo.settings.CardLayout = CardLayoutFree
diff --git a/backend/internal/kanban/card_order_handler_test.go b/backend/internal/kanban/card_order_handler_test.go
index 93831397..bd28b8e6 100644
--- a/backend/internal/kanban/card_order_handler_test.go
+++ b/backend/internal/kanban/card_order_handler_test.go
@@ -13,5 +13,5 @@ import (
 func seedCards(repo *memoryRepo) {
-	repo.cards[1] = Item{ID: 1, Number: 1, ColumnID: 1, Title: "a", Position: 0}
-	repo.cards[2] = Item{ID: 2, Number: 2, ColumnID: 1, Title: "b", Position: 1}
-	repo.cards[3] = Item{ID: 3, Number: 3, ColumnID: 2, Title: "c", Position: 0}
+	repo.cards[1] = Item{ID: 1, ProjectID: 1, Number: 1, ColumnID: 1, Title: "a", Position: 0}
+	repo.cards[2] = Item{ID: 2, ProjectID: 1, Number: 2, ColumnID: 1, Title: "b", Position: 1}
+	repo.cards[3] = Item{ID: 3, ProjectID: 1, Number: 3, ColumnID: 2, Title: "c", Position: 0}
 	repo.next = 4
diff --git a/backend/internal/kanban/column_transition_integration_test.go b/backend/internal/kanban/column_transition_integration_test.go
index ac866725..f20ec4df 100644
--- a/backend/internal/kanban/column_transition_integration_test.go
+++ b/backend/internal/kanban/column_transition_integration_test.go
@@ -310,3 +310,3 @@ func TestMySQLWeeklyReportSuggestionsFinishedColumnsOnly(t *testing.T) {
 	}
-	got, err := f.repo.ListWeeklyReportSuggestions(context.Background(), User{ID: 1, LoginName: "admin", DisplayName: "admin"}, weekStart)
+	got, err := f.repo.ListWeeklyReportSuggestions(context.Background(), User{ID: 1, LoginName: "admin", DisplayName: "admin", Role: RoleAdmin}, weekStart)
 	if err != nil {
diff --git a/backend/internal/kanban/etag_memo_test.go b/backend/internal/kanban/etag_memo_test.go
index 799e49b8..b386d7b3 100644
--- a/backend/internal/kanban/etag_memo_test.go
+++ b/backend/internal/kanban/etag_memo_test.go
@@ -16,3 +16,3 @@ func newTestMemo() (*etagMemo, *time.Time) {
 
-var memoKeyA = memoKey{viewerID: 1, path: "/api/board", rawQuery: "projectId=1"}
+var memoKeyA = memoKey{viewerID: 1, projects: "[1]", path: "/api/board", rawQuery: "projectId=1"}
 
@@ -31,5 +31,6 @@ func TestETagMemoMatchesOnlyTheSameKeyRevisionAndETag(t *testing.T) {
 		"other revision": {memoKeyA, 6, `"abc"`},
-		"other viewer":   {memoKey{viewerID: 2, path: memoKeyA.path, rawQuery: memoKeyA.rawQuery}, 5, `"abc"`},
-		"other path":     {memoKey{viewerID: 1, path: "/api/backlog", rawQuery: memoKeyA.rawQuery}, 5, `"abc"`},
-		"other query":    {memoKey{viewerID: 1, path: memoKeyA.path, rawQuery: "projectId=2"}, 5, `"abc"`},
+		"other viewer":   {memoKey{viewerID: 2, projects: "[1]", path: memoKeyA.path, rawQuery: memoKeyA.rawQuery}, 5, `"abc"`},
+		"other path":     {memoKey{viewerID: 1, projects: "[1]", path: "/api/backlog", rawQuery: memoKeyA.rawQuery}, 5, `"abc"`},
+		"other projects": {memoKey{viewerID: 1, projects: "[]", path: memoKeyA.path, rawQuery: memoKeyA.rawQuery}, 5, `"abc"`},
+		"other query":    {memoKey{viewerID: 1, projects: "[1]", path: memoKeyA.path, rawQuery: "projectId=2"}, 5, `"abc"`},
 		"other etag":     {memoKeyA, 5, `"zzz"`},
diff --git a/backend/internal/kanban/etag_revision_reply_test.go b/backend/internal/kanban/etag_revision_reply_test.go
index 399ca11e..f410952e 100644
--- a/backend/internal/kanban/etag_revision_reply_test.go
+++ b/backend/internal/kanban/etag_revision_reply_test.go
@@ -108,2 +108,16 @@ func TestRevisionShortcutWithoutAMatchingETagStillReturnsTheBody(t *testing.T) {
 
+// Membership is read before the revision, so a removal in between must not be answered from the memo.
+func TestRevisionShortcutDependsOnTheProjectsOfTheViewer(t *testing.T) {
+	f := newRevisionFixture(t)
+	path := "/api/items/" + strconv.FormatInt(f.item.ID, 10)
+	etag := f.get(path, "", f.memberSess).Header().Get("ETag")
+	if again := f.get(path, etag, f.memberSess); etag == "" || again.Code != 304 {
+		t.Fatalf("before: etag=%q, %d, want 304", etag, again.Code)
+	}
+	f.repo.members = map[int64][]int64{} // without moving the revision
+	if after := f.get(path, etag, f.memberSess); after.Code != 404 {
+		t.Errorf("after losing the project at the same revision: %d, want 404", after.Code)
+	}
+}
+
 // Every kind of write moves the revision, so the next poll reads the body again.
@@ -228,2 +242,5 @@ func TestRevisionShortcutDoesNotOutliveALossOfAccess(t *testing.T) {
 		}, http.StatusUnauthorized},
+		"left the project": {func(f revisionFixture) *httptest.ResponseRecorder {
+			return request(f.h, "DELETE", "/api/projects/1/members/2", "")
+		}, http.StatusNotFound},
 	}
@@ -255,4 +272,8 @@ func TestRevisionShortcutDoesNotOutliveALossOfAccess(t *testing.T) {
 				after := f.get(path, etag, f.memberSess)
-				if after.Code != tc.want {
-					t.Fatalf("after losing access: %d, want %d (never 304)", after.Code, tc.want)
+				want := tc.want
+				if name == "left the project" && strings.Contains(path, "projectId") {
+					want = http.StatusBadRequest // the answer for an unknown project
+				}
+				if after.Code != want {
+					t.Fatalf("after losing access: %d, want %d (never 304)", after.Code, want)
 				}
diff --git a/backend/internal/kanban/free_layout_placement_test.go b/backend/internal/kanban/free_layout_placement_test.go
index f4d10447..adfb2bca 100644
--- a/backend/internal/kanban/free_layout_placement_test.go
+++ b/backend/internal/kanban/free_layout_placement_test.go
@@ -48,3 +48,3 @@ func TestCreateAndMoveFreeOffsetY(t *testing.T) {
 
-	repo.cards[3] = Item{ID: 3, Number: 3, ColumnID: 2, Title: "anchor", Position: 0, OffsetY: 40}
+	repo.cards[3] = Item{ID: 3, ProjectID: 1, Number: 3, ColumnID: 2, Title: "anchor", Position: 0, OffsetY: 40}
 	repo.next = 4
@@ -66,4 +66,4 @@ func TestCreateFreeOffsetYCapsAtMax(t *testing.T) {
 	repo.settings.CardLayout = CardLayoutFree
-	repo.cards[1] = Item{ID: 1, Number: 1, ColumnID: 1, Title: "near-max", Position: 0, OffsetY: MaxOffsetY - 10}
-	repo.cards[2] = Item{ID: 2, Number: 2, ColumnID: 2, Title: "at-max", Position: 0, OffsetY: MaxOffsetY}
+	repo.cards[1] = Item{ID: 1, ProjectID: 1, Number: 1, ColumnID: 1, Title: "near-max", Position: 0, OffsetY: MaxOffsetY - 10}
+	repo.cards[2] = Item{ID: 2, ProjectID: 1, Number: 2, ColumnID: 2, Title: "at-max", Position: 0, OffsetY: MaxOffsetY}
 	repo.next = 3
@@ -99,3 +99,3 @@ func TestCreateAndMovePackLeavesOffsetY(t *testing.T) {
 	repo.settings.CardLayout = CardLayoutPack
-	repo.cards[1] = Item{ID: 1, Number: 1, ColumnID: 1, Title: "a", Position: 0, OffsetY: 99}
+	repo.cards[1] = Item{ID: 1, ProjectID: 1, Number: 1, ColumnID: 1, Title: "a", Position: 0, OffsetY: 99}
 	repo.next = 2
diff --git a/backend/internal/kanban/handler_test.go b/backend/internal/kanban/handler_test.go
index e570f3d7..6507df63 100644
--- a/backend/internal/kanban/handler_test.go
+++ b/backend/internal/kanban/handler_test.go
@@ -20,24 +20,27 @@ import (
 type memoryRepo struct {
-	accountLinkMu            sync.Mutex
-	googleSubjects           map[int64]string
-	githubIDs                map[int64]int64
-	columns                  []Column
-	cards                    map[int64]Item
-	next                     int64
-	templates                []CommandTemplate
-	nextTemplateID           int64
-	itemTemplates            []ItemTemplate
-	nextItemTemplateID       int64
-	itemTemplateSeedFail     error
-	roadmapNodes             []RoadmapNodeRecord
-	roadmapNodeItems         map[int64][]int64
-	roadmapEdges             []RoadmapNodeEdge
-	nextRoadmapNodeID        int64
-	nextRoadmapEdgeID        int64
-	labels                   []Label
-	nextLabelID              int64
-	cardTemplateIDs          map[int64][]int64
-	defaultTemplateIDs       []int64
-	settings                 BoardSettings
-	userActive               map[int64]int64 // user_active_projects
+	accountLinkMu        sync.Mutex
+	googleSubjects       map[int64]string
+	githubIDs            map[int64]int64
+	columns              []Column
+	cards                map[int64]Item
+	next                 int64
+	templates            []CommandTemplate
+	nextTemplateID       int64
+	itemTemplates        []ItemTemplate
+	nextItemTemplateID   int64
+	itemTemplateSeedFail error
+	roadmapNodes         []RoadmapNodeRecord
+	roadmapNodeItems     map[int64][]int64
+	roadmapEdges         []RoadmapNodeEdge
+	nextRoadmapNodeID    int64
+	nextRoadmapEdgeID    int64
+	labels               []Label
+	nextLabelID          int64
+	cardTemplateIDs      map[int64][]int64
+	defaultTemplateIDs   []int64
+	settings             BoardSettings
+	userActive           map[int64]int64 // user_active_projects
+	// members is project_members: project ids by user. nil puts everyone in every project, which is
+	// what the tests that are not about membership expect.
+	members                  map[int64][]int64
 	settingsFail             error
@@ -167,3 +170,3 @@ func (m *memoryRepo) BoardForProject(ctx context.Context, projectID int64) (Boar
 	m.boardForProjectCalls.Add(1)
-	if projectID <= 0 || !m.projectExists(projectID) {
+	if !m.usableProject(ctx, projectID) {
 		return Board{}, ErrProject
@@ -225,3 +228,3 @@ func (m *memoryRepo) boardForScope(ctx context.Context, itemProjectID int64) (Bo
 	settings := m.resolvedSettings(ctx, cols)
-	scope, err := resolveItemListScope(active, itemProjectID, m.projects)
+	scope, err := resolveItemListScope(active, itemProjectID, m.usableProjects(ctx))
 	if err != nil {
@@ -248,3 +251,3 @@ func (m *memoryRepo) PatchBoardSettings(ctx context.Context, patch BoardSettings
 	prev := normalizeCardLayout(m.settings.CardLayout)
-	next, err := applyBoardSettingsPatch(m.userSettings(ctx), m.columns, m.projects, patch)
+	next, err := applyBoardSettingsPatch(m.userSettings(ctx), m.columns, m.usableProjects(ctx), patch)
 	if err != nil {
@@ -337,3 +340,3 @@ func (m *memoryRepo) userSettings(ctx context.Context) BoardSettings {
 func (m *memoryRepo) resolvedActive(ctx context.Context) int64 {
-	return resolveActiveProjectID(m.userSettings(ctx).ActiveProjectID, m.projects)
+	return resolveActiveProjectID(m.userSettings(ctx).ActiveProjectID, m.usableProjects(ctx))
 }
@@ -446,3 +449,3 @@ func (m *memoryRepo) CreateItem(ctx context.Context, in ItemInput) (Item, error)
 	if in.ProjectID != nil {
-		if *in.ProjectID <= 0 || !m.validProject(*in.ProjectID) {
+		if *in.ProjectID <= 0 || !m.usableProject(ctx, *in.ProjectID) {
 			return Item{}, ErrProject
@@ -504,3 +507,3 @@ func (m *memoryRepo) UpdateItem(ctx context.Context, id int64, p ItemPatch) (Ite
 	}
-	if p.ProjectID != nil && (*p.ProjectID <= 0 || !m.validProject(*p.ProjectID)) {
+	if p.ProjectID != nil && (*p.ProjectID <= 0 || !m.usableProject(ctx, *p.ProjectID)) {
 		return c, ErrProject
@@ -808,3 +811,3 @@ func (m *memoryRepo) backlogForScope(ctx context.Context, itemProjectID int64) (
 	active := m.resolvedActive(ctx)
-	scope, err := resolveItemListScope(active, itemProjectID, m.projects)
+	scope, err := resolveItemListScope(active, itemProjectID, m.usableProjects(ctx))
 	if err != nil {
@@ -845,3 +848,3 @@ func (m *memoryRepo) BacklogOrder(ctx context.Context) ([]Item, error) {
 	for i, c := range cards {
-		out[i] = Item{ID: c.ID, ViewAccess: c.ViewAccess, EditAccess: c.EditAccess, CreatedByUserID: c.CreatedByUserID}
+		out[i] = Item{ID: c.ID, ProjectID: m.cardProjectID(c), ViewAccess: c.ViewAccess, EditAccess: c.EditAccess, CreatedByUserID: c.CreatedByUserID}
 	}
@@ -884,4 +887,72 @@ func (m *memoryRepo) ReorderBacklog(ctx context.Context, cardIDs []int64) ([]Ite
 }
-func (m *memoryRepo) ListProjects(context.Context) ([]Project, error) {
-	out := slices.Clone(m.projects)
+
+// withMemberProjects mirrors MySQLRepository.withMemberProjects.
+func (m *memoryRepo) withMemberProjects(u User) User {
+	ids := m.members[u.ID]
+	if m.members == nil {
+		for _, p := range m.projects {
+			ids = append(ids, p.ID)
+		}
+	}
+	u.memberOf = someProjects(ids)
+	return u
+}
+
+// memberIDs materialises members, so that a change to them has something to change.
+func (m *memoryRepo) memberIDs() map[int64][]int64 {
+	if m.members == nil {
+		m.members = map[int64][]int64{}
+		for _, u := range m.users {
+			for _, p := range m.projects {
+				m.members[u.ID] = append(m.members[u.ID], p.ID)
+			}
+		}
+	}
+	return m.members
+}
+
+func (m *memoryRepo) ListProjectMembers(_ context.Context, projectID int64) ([]User, error) {
+	members := m.memberIDs()
+	return slices.DeleteFunc(slices.Clone(m.users), func(u User) bool { return !slices.Contains(members[u.ID], projectID) }), nil
+}
+
+func (m *memoryRepo) AddProjectMember(_ context.Context, projectID, userID int64) (bool, error) {
+	if !m.validProject(projectID) || !slices.ContainsFunc(m.users, func(u User) bool { return u.ID == userID }) {
+		return false, ErrNotFound
+	}
+	members := m.memberIDs()
+	if slices.Contains(members[userID], projectID) {
+		return false, nil
+	}
+	members[userID] = append(members[userID], projectID)
+	return true, nil
+}
+
+func (m *memoryRepo) RemoveProjectMember(_ context.Context, projectID, userID int64) error {
+	members := m.memberIDs()
+	i := slices.Index(members[userID], projectID)
+	if i < 0 {
+		return ErrNotFound
+	}
+	members[userID] = slices.Delete(members[userID], i, i+1)
+	return nil
+}
+
+func (m *memoryRepo) ListCoMembers(_ context.Context, userID int64) ([]User, error) {
+	members := m.memberIDs()
+	return slices.DeleteFunc(slices.Clone(m.users), func(u User) bool {
+		return u.ID == userID || !slices.ContainsFunc(members[u.ID], func(id int64) bool { return slices.Contains(members[userID], id) })
+	}), nil
+}
+
+func (m *memoryRepo) usableProject(ctx context.Context, id int64) bool {
+	return projectAccessFrom(ctx).allows(id) && m.validProject(id)
+}
+
+func (m *memoryRepo) usableProjects(ctx context.Context) []Project {
+	return projectAccessFrom(ctx).filter(m.projects)
+}
+
+func (m *memoryRepo) ListProjects(ctx context.Context) ([]Project, error) {
+	out := m.usableProjects(ctx)
 	slices.SortFunc(out, func(a, b Project) int {
@@ -898,6 +969,6 @@ func (m *memoryRepo) ListProjects(context.Context) ([]Project, error) {
 
-func (m *memoryRepo) ProjectExists(_ context.Context, id int64) (bool, error) {
-	return m.validProject(id), nil
+func (m *memoryRepo) ProjectExists(ctx context.Context, id int64) (bool, error) {
+	return m.usableProject(ctx, id), nil
 }
-func (m *memoryRepo) CreateProject(_ context.Context, name string) (Project, error) {
+func (m *memoryRepo) CreateProject(ctx context.Context, name string) (Project, error) {
 	name, err := normalizeProjectName(name)
@@ -924,2 +995,9 @@ func (m *memoryRepo) CreateProject(_ context.Context, name string) (Project, err
 	m.projects = append(m.projects, p)
+	if u, ok := CurrentUser(ctx); ok {
+		m.projects[len(m.projects)-1].CreatedByUserID = &u.ID
+		p.CreatedByUserID = &u.ID
+		if m.members != nil {
+			m.members[u.ID] = append(m.members[u.ID], id)
+		}
+	}
 	return p, nil
@@ -927,3 +1005,3 @@ func (m *memoryRepo) CreateProject(_ context.Context, name string) (Project, err
 
-func (m *memoryRepo) GetProject(_ context.Context, id int64) (Project, error) {
+func (m *memoryRepo) GetProject(ctx context.Context, id int64) (Project, error) {
 	if m.getProjectFail != nil {
@@ -931,3 +1009,3 @@ func (m *memoryRepo) GetProject(_ context.Context, id int64) (Project, error) {
 	}
-	for _, p := range m.projects {
+	for _, p := range m.usableProjects(ctx) {
 		if p.ID == id {
@@ -939,3 +1017,3 @@ func (m *memoryRepo) GetProject(_ context.Context, id int64) (Project, error) {
 
-func (m *memoryRepo) GetProjectDrawMyMapEmbedURL(_ context.Context, id int64) (*string, error) {
+func (m *memoryRepo) GetProjectDrawMyMapEmbedURL(ctx context.Context, id int64) (*string, error) {
 	if m.getDrawMyMapEmbedFail != nil {
@@ -943,3 +1021,3 @@ func (m *memoryRepo) GetProjectDrawMyMapEmbedURL(_ context.Context, id int64) (*
 	}
-	if !m.projectExists(id) {
+	if !m.usableProject(ctx, id) {
 		return nil, ErrNotFound
@@ -957,3 +1035,6 @@ func (m *memoryRepo) GetProjectDrawMyMapEmbedURL(_ context.Context, id int64) (*
 
-func (m *memoryRepo) PatchProject(_ context.Context, id int64, patch ProjectPatch) (Project, error) {
+func (m *memoryRepo) PatchProject(ctx context.Context, id int64, patch ProjectPatch) (Project, error) {
+	if !m.usableProject(ctx, id) {
+		return Project{}, ErrNotFound
+	}
 	if patch.Empty() {
@@ -1015,11 +1096,4 @@ func (m *memoryRepo) UpdateProject(ctx context.Context, id int64, name string) (
 }
-func (m *memoryRepo) DeleteProject(_ context.Context, id int64) error {
-	found := false
-	for _, p := range m.projects {
-		if p.ID == id {
-			found = true
-			break
-		}
-	}
-	if !found {
+func (m *memoryRepo) DeleteProject(ctx context.Context, id int64) error {
+	if !m.usableProject(ctx, id) {
 		return ErrNotFound
@@ -1071,3 +1145,3 @@ func (m *memoryRepo) DeleteProject(_ context.Context, id int64) error {
 }
-func (m *memoryRepo) ReorderProjects(_ context.Context, projectIDs []int64) ([]Project, error) {
+func (m *memoryRepo) ReorderProjects(ctx context.Context, projectIDs []int64) ([]Project, error) {
 	if err := validateProjectOrder(projectIDs); err != nil {
@@ -1075,3 +1149,5 @@ func (m *memoryRepo) ReorderProjects(_ context.Context, projectIDs []int64) ([]P
 	}
-	if !sameProjectIDSet(m.projects, projectIDs) {
+	existing, _ := m.ListProjects(withProjectAccess(ctx, allProjects()))
+	order, ok := mergeProjectOrder(existing, projectIDs, projectAccessFrom(ctx))
+	if !ok {
 		return nil, ErrProjectMismatch
@@ -1083,4 +1159,4 @@ func (m *memoryRepo) ReorderProjects(_ context.Context, projectIDs []int64) ([]P
 	now := time.Now().UTC()
-	next := make([]Project, 0, len(projectIDs))
-	for pos, id := range projectIDs {
+	next := make([]Project, 0, len(order))
+	for pos, id := range order {
 		p := byID[id]
@@ -1091,3 +1167,3 @@ func (m *memoryRepo) ReorderProjects(_ context.Context, projectIDs []int64) ([]P
 	m.projects = next
-	out, err := m.ListProjects(context.Background())
+	out, err := m.ListProjects(ctx)
 	return out, err
@@ -1356,4 +1432,4 @@ func TestGetItemByNumber(t *testing.T) {
 	repo := fresh()
-	repo.cards[18] = Item{ID: 18, Number: 3, ColumnID: 1, Title: "number three"}
-	repo.cards[3] = Item{ID: 3, Number: 18, ColumnID: 1, Title: "number eighteen"}
+	repo.cards[18] = Item{ID: 18, ProjectID: 1, Number: 3, ColumnID: 1, Title: "number three"}
+	repo.cards[3] = Item{ID: 3, ProjectID: 1, Number: 18, ColumnID: 1, Title: "number eighteen"}
 	h := NewHandler(repo)
@@ -1940,3 +2016,3 @@ func TestByNumberWithoutProjectIDDoesNotReadWholeBoard(t *testing.T) {
 	repo := fresh()
-	repo.cards[18] = Item{ID: 18, Number: 3, ColumnID: 1, Title: "number three"}
+	repo.cards[18] = Item{ID: 18, ProjectID: 1, Number: 3, ColumnID: 1, Title: "number three"}
 	h := NewHandler(repo)
@@ -1958,3 +2034,3 @@ func TestListResponsesTrimDescriptionAndDropSolution(t *testing.T) {
 	repo := fresh()
-	repo.cards[18] = Item{ID: 18, Number: 3, ColumnID: 1, Title: "long", Description: long, Solution: "sol", BacklogPosition: 5}
+	repo.cards[18] = Item{ID: 18, ProjectID: 1, Number: 3, ColumnID: 1, Title: "long", Description: long, Solution: "sol", BacklogPosition: 5}
 	h := NewHandler(repo)
diff --git a/backend/internal/kanban/history_handler_test.go b/backend/internal/kanban/history_handler_test.go
index 7de6a110..952364be 100644
--- a/backend/internal/kanban/history_handler_test.go
+++ b/backend/internal/kanban/history_handler_test.go
@@ -6,3 +6,3 @@ func TestHistoryCursorValidationWithoutDatabase(t *testing.T) {
 	repo := fresh()
-	repo.cards[1] = Item{ID: 1, Number: 1, ColumnID: 1, Title: "history"}
+	repo.cards[1] = Item{ID: 1, ProjectID: 1, Number: 1, ColumnID: 1, Title: "history"}
 	h := NewHandler(repo)
diff --git a/backend/internal/kanban/item_acl_test.go b/backend/internal/kanban/item_acl_test.go
index cc62099b..88ee1c04 100644
--- a/backend/internal/kanban/item_acl_test.go
+++ b/backend/internal/kanban/item_acl_test.go
@@ -6,4 +6,5 @@ func TestApplyViewerACLFlags(t *testing.T) {
 	creatorID := int64(10)
-	member := &User{ID: 2, Role: RoleMember}
+	member := &User{ID: 2, Role: RoleMember, memberOf: someProjects([]int64{1})}
 	st := ItemACLState{
+			ProjectID: 1,
 		ViewAccess:      ViewAccessRestricted,
@@ -27,5 +28,6 @@ func TestCanViewEditManageMatrix(t *testing.T) {
 	creatorID := int64(10)
-	stateOpen := ItemACLState{ViewAccess: ViewAccessOpen, EditAccess: EditAccessOpen, CreatedByUserID: &creatorID}
-	statePublic := ItemACLState{ViewAccess: ViewAccessPublic, EditAccess: EditAccessOpen, CreatedByUserID: &creatorID}
+	stateOpen := ItemACLState{ProjectID: 1, ViewAccess: ViewAccessOpen, EditAccess: EditAccessOpen, CreatedByUserID: &creatorID}
+	statePublic := ItemACLState{ProjectID: 1, ViewAccess: ViewAccessPublic, EditAccess: EditAccessOpen, CreatedByUserID: &creatorID}
 	stateRest := ItemACLState{
+			ProjectID: 1,
 		ViewAccess: ViewAccessRestricted, EditAccess: EditAccessRestricted, CreatedByUserID: &creatorID,
@@ -35,7 +37,11 @@ func TestCanViewEditManageMatrix(t *testing.T) {
 	admin := &User{ID: 1, Role: RoleAdmin}
-	member := &User{ID: 99, Role: RoleMember}
-	viewer := &User{ID: 2, Role: RoleMember}
-	editor := &User{ID: 3, Role: RoleMember}
-	creator := &User{ID: creatorID, Role: RoleMember}
-	disabledViewer := &User{ID: 2, Role: RoleMember, Disabled: true}
+	member := &User{ID: 99, Role: RoleMember, memberOf: someProjects([]int64{1})}
+	viewer := &User{ID: 2, Role: RoleMember, memberOf: someProjects([]int64{1})}
+	editor := &User{ID: 3, Role: RoleMember, memberOf: someProjects([]int64{1})}
+	creator := &User{ID: creatorID, Role: RoleMember, memberOf: someProjects([]int64{1})}
+	disabledViewer := &User{ID: 2, Role: RoleMember, memberOf: someProjects([]int64{1}), Disabled: true}
+
+	outside := &User{ID: 99, Role: RoleMember, memberOf: someProjects([]int64{2})}
+	outsideEditor := &User{ID: 3, Role: RoleMember}
+	outsideCreator := &User{ID: creatorID, Role: RoleMember, memberOf: someProjects([]int64{2})}
 
@@ -49,3 +55,7 @@ func TestCanViewEditManageMatrix(t *testing.T) {
 	}{
-		{"anon public", statePublic, nil, true, false, false},
+		{"anon public", statePublic, nil, false, false, false},
+		{"outside the project, public", statePublic, outside, false, false, false},
+		{"outside the project, listed editor", stateRest, outsideEditor, false, false, false},
+		{"outside the project, creator", stateOpen, outsideCreator, false, false, false},
+		{"item without a project", ItemACLState{ViewAccess: ViewAccessPublic}, admin, false, false, false},
 		{"anon open", stateOpen, nil, false, false, false},
@@ -62,2 +72,3 @@ func TestCanViewEditManageMatrix(t *testing.T) {
 		{"edit-only implies view", ItemACLState{
+			ProjectID: 1,
 			ViewAccess: ViewAccessRestricted, EditAccess: EditAccessRestricted, CreatedByUserID: &creatorID,
@@ -88,4 +99,4 @@ func TestValidateEditAccessRejectsPublic(t *testing.T) {
 func TestExistingNullCreatorManageAdminOnly(t *testing.T) {
-	st := ItemACLState{ViewAccess: ViewAccessOpen, EditAccess: EditAccessOpen, CreatedByUserID: nil}
-	member := &User{ID: 5, Role: RoleMember}
+	st := ItemACLState{ProjectID: 1, ViewAccess: ViewAccessOpen, EditAccess: EditAccessOpen, CreatedByUserID: nil}
+	member := &User{ID: 5, Role: RoleMember, memberOf: someProjects([]int64{1})}
 	admin := &User{ID: 1, Role: RoleAdmin}
diff --git a/backend/internal/kanban/item_search_index_plan_integration_test.go b/backend/internal/kanban/item_search_index_plan_integration_test.go
index 0ac88b4d..fc82fa87 100644
--- a/backend/internal/kanban/item_search_index_plan_integration_test.go
+++ b/backend/internal/kanban/item_search_index_plan_integration_test.go
@@ -156,3 +156,3 @@ func TestMySQLItemSearchIndexPlanReadsInUpdatedOrder(t *testing.T) {
 	f := newSearchIndexFixture(t, r)
-	viewers := map[string]ItemSearchViewer{"admin": {Admin: true}, "member": {UserID: f.viewerID}}
+	viewers := map[string]ItemSearchViewer{"admin": {Admin: true, Projects: allProjects()}, "member": {UserID: f.viewerID, Projects: someProjects(f.projects[:])}}
 	cases := []struct {
diff --git a/backend/internal/kanban/label_ai_test.go b/backend/internal/kanban/label_ai_test.go
index fe81e1d2..ab826b3c 100644
--- a/backend/internal/kanban/label_ai_test.go
+++ b/backend/internal/kanban/label_ai_test.go
@@ -104,2 +104,3 @@ func TestSearchItemsAndGetItemLabelsSingleCrossProjectAndACL(t *testing.T) {
 	}
+	f.member = f.repo.withMemberProjects(f.member) // p2 was created after the fixture
 	lBug, _ := f.repo.CreateLabel(ctx, LabelInput{Name: "Bug", Color: "#ef4444"})
diff --git a/backend/internal/kanban/label_test.go b/backend/internal/kanban/label_test.go
index 9ff2dfeb..9322c7b9 100644
--- a/backend/internal/kanban/label_test.go
+++ b/backend/internal/kanban/label_test.go
@@ -199,3 +199,3 @@ func TestLabelsMySQLRepository(t *testing.T) {
 		LabelIDs: []int64{l2.ID},
-		Viewer:   ItemSearchViewer{Admin: true},
+		Viewer:   ItemSearchViewer{Admin: true, Projects: allProjects()},
 	})
diff --git a/backend/internal/kanban/offset_ys_validation_test.go b/backend/internal/kanban/offset_ys_validation_test.go
index 54dc5e7e..dc76ce5a 100644
--- a/backend/internal/kanban/offset_ys_validation_test.go
+++ b/backend/internal/kanban/offset_ys_validation_test.go
@@ -96,4 +96,4 @@ func TestReorderItemsOffsetYsHandler(t *testing.T) {
 	seedCards(repo)
-	repo.cards[1] = Item{ID: 1, Number: 1, ColumnID: 1, Title: "a", Position: 0, OffsetY: 10}
-	repo.cards[2] = Item{ID: 2, Number: 2, ColumnID: 1, Title: "b", Position: 1, OffsetY: 20}
+	repo.cards[1] = Item{ID: 1, ProjectID: 1, Number: 1, ColumnID: 1, Title: "a", Position: 0, OffsetY: 10}
+	repo.cards[2] = Item{ID: 2, ProjectID: 1, Number: 2, ColumnID: 1, Title: "b", Position: 1, OffsetY: 20}
 	h := NewHandler(repo)
diff --git a/backend/internal/kanban/pr_title_access_test.go b/backend/internal/kanban/pr_title_access_test.go
index 79e36783..070b4be2 100644
--- a/backend/internal/kanban/pr_title_access_test.go
+++ b/backend/internal/kanban/pr_title_access_test.go
@@ -136,3 +136,4 @@ func TestUserCanResolvePRURLsAnyCanViewAmongLinkedItems(t *testing.T) {
 	}
-	out, err := repo.UserCanResolvePRURLs(t.Context(), &repo.users[1], []string{u})
+	member := repo.withMemberProjects(repo.users[1])
+	out, err := repo.UserCanResolvePRURLs(t.Context(), &member, []string{u})
 	if err != nil {
diff --git a/backend/internal/kanban/project_members_migrate_test.go b/backend/internal/kanban/project_members_migrate_test.go
index 8ffb0376..e4c356ca 100644
--- a/backend/internal/kanban/project_members_migrate_test.go
+++ b/backend/internal/kanban/project_members_migrate_test.go
@@ -158 +158,63 @@ func TestProjectMembersFollowDeletesMySQL(t *testing.T) {
 }
+
+// The first start with membership keeps what everyone could do before; later ones add nobody.
+func TestProjectMembersAreSeededOnceMySQL(t *testing.T) {
+	db := mysqlTestDB(t, "")
+	r := MySQLRepository{DB: db}
+	a, b := apiKeyTestUser(t, r, "a", RoleMember), apiKeyTestUser(t, r, "b", RoleMember)
+	p, err := r.CreateProject(t.Context(), "second")
+	if err != nil {
+		t.Fatal(err)
+	}
+	mustExec(t, db, `DELETE FROM project_members`)
+	mustExec(t, db, `DELETE FROM board_settings WHERE setting_key=?`, settingKeyProjectMembersSeeded)
+	mustExec(t, db, `INSERT INTO project_members(project_id, user_id) VALUES(?, ?)`, p.ID, a.ID) // from an older start
+
+	errs := make([]error, 4)
+	var wg sync.WaitGroup
+	for i := range errs {
+		wg.Go(func() { errs[i] = r.InitializeProjectMembers(t.Context()) })
+	}
+	wg.Wait()
+	for i, err := range errs {
+		if err != nil {
+			t.Errorf("start %d: %v", i, err)
+		}
+	}
+	const pairs = `SELECT COUNT(*) FROM project_members`
+	if got := scalar[int](t, db, pairs); got != 6 { // admin, a and b in both projects
+		t.Fatalf("members = %d, want 6", got)
+	}
+	for _, u := range []User{a, b} {
+		u, err := r.withMemberProjects(t.Context(), u)
+		if err != nil {
+			t.Fatal(err)
+		}
+		if got, err := r.ListProjects(withUser(t.Context(), u)); err != nil || len(got) != 2 {
+			t.Errorf("%s sees %d projects after the first start, %v, want both", u.LoginName, len(got), err)
+		}
+	}
+
+	mustExec(t, db, `DELETE FROM project_members WHERE user_id=?`, b.ID)
+	apiKeyTestUser(t, r, "later", RoleMember)
+	if err := r.InitializeProjectMembers(t.Context()); err != nil {
+		t.Fatal(err)
+	}
+	if got := scalar[int](t, db, pairs); got != 4 {
+		t.Errorf("members after another start = %d, want 4: it must not add anyone again", got)
+	}
+}
+
+// Without the rows there must be no marker, or everyone would stay locked out.
+func TestProjectMembersSeedIsAllOrNothingMySQL(t *testing.T) {
+	db := mysqlTestDB(t, "")
+	r := MySQLRepository{DB: db}
+	mustExec(t, db, `DELETE FROM board_settings WHERE setting_key=?`, settingKeyProjectMembersSeeded)
+	mustExec(t, db, `ALTER TABLE project_members RENAME COLUMN user_id TO x`)
+	if err := r.InitializeProjectMembers(t.Context()); err == nil {
+		t.Fatal("the seed succeeded without the column it writes")
+	}
+	if n := scalar[int](t, db, `SELECT COUNT(*) FROM board_settings WHERE setting_key=?`, settingKeyProjectMembersSeeded); n != 0 {
+		t.Error("the marker stayed although nobody was added")
+	}
+}
diff --git a/backend/internal/kanban/repo_sql_helpers_integration_test.go b/backend/internal/kanban/repo_sql_helpers_integration_test.go
index 7108f035..e1d9d0dd 100644
--- a/backend/internal/kanban/repo_sql_helpers_integration_test.go
+++ b/backend/internal/kanban/repo_sql_helpers_integration_test.go
@@ -360,3 +360,3 @@ func TestRepositoryNullColumnsBecomePointers(t *testing.T) {
 		}{{f.u1, a.Number}, {f.u2, b.Number}} {
-			got := must(r.ListWeeklyReportSuggestions(ctx, User{ID: c.user}, week))(t)
+			got := must(r.ListWeeklyReportSuggestions(ctx, User{ID: c.user, memberOf: someProjects([]int64{1})}, week))(t)
 			var numbers []int64
diff --git a/backend/internal/kanban/roadmap_batch_integration_test.go b/backend/internal/kanban/roadmap_batch_integration_test.go
index 5ef7aa4a..55c47901 100644
--- a/backend/internal/kanban/roadmap_batch_integration_test.go
+++ b/backend/internal/kanban/roadmap_batch_integration_test.go
@@ -239,2 +239,3 @@ func TestMySQLRoadmapExportAllowlistsAcrossTheChunkBoundary(t *testing.T) {
 	sessionOf := func(u User) string {
+		joinProjects(t, f.r, u, f.projectID)
 		s, err := f.r.CreateSession(ctx, u.ID, time.Now().UTC())
diff --git a/backend/internal/kanban/roadmap_enrich_test.go b/backend/internal/kanban/roadmap_enrich_test.go
index e34346ef..cf68e7c8 100644
--- a/backend/internal/kanban/roadmap_enrich_test.go
+++ b/backend/internal/kanban/roadmap_enrich_test.go
@@ -14,11 +14,11 @@ func TestBuildRoadmapNode(t *testing.T) {
 	admin := &User{ID: 1, Role: RoleAdmin}
-	creator := &User{ID: 2, Role: RoleMember}
-	listed := &User{ID: 3, Role: RoleMember}
-	editListed := &User{ID: 4, Role: RoleMember}
-	other := &User{ID: 5, Role: RoleMember}
-	disabled := &User{ID: 6, Role: RoleMember, Disabled: true}
+	creator := &User{ID: 2, Role: RoleMember, memberOf: someProjects([]int64{1})}
+	listed := &User{ID: 3, Role: RoleMember, memberOf: someProjects([]int64{1})}
+	editListed := &User{ID: 4, Role: RoleMember, memberOf: someProjects([]int64{1})}
+	other := &User{ID: 5, Role: RoleMember, memberOf: someProjects([]int64{1})}
+	disabled := &User{ID: 6, Role: RoleMember, memberOf: someProjects([]int64{1}), Disabled: true}
 
-	restricted := Item{ID: 10, ViewAccess: ViewAccessRestricted, EditAccess: EditAccessOpen, CreatedByUserID: i64(2)}
-	open := Item{ID: 10, ViewAccess: ViewAccessOpen, EditAccess: EditAccessOpen}
-	public := Item{ID: 10, ViewAccess: ViewAccessPublic, EditAccess: EditAccessOpen}
+	restricted := Item{ID: 10, ProjectID: 1, ViewAccess: ViewAccessRestricted, EditAccess: EditAccessOpen, CreatedByUserID: i64(2)}
+	open := Item{ID: 10, ProjectID: 1, ViewAccess: ViewAccessOpen, EditAccess: EditAccessOpen}
+	public := Item{ID: 10, ProjectID: 1, ViewAccess: ViewAccessPublic, EditAccess: EditAccessOpen}
 	aclBoth := map[int64]ItemACL{10: {ViewUserIDs: []int64{3}, EditUserIDs: []int64{4}}}
@@ -36,3 +36,3 @@ func TestBuildRoadmapNode(t *testing.T) {
 		{"open item, anonymous viewer", roadmapTestLink(10, 7, "Done"), map[int64]Item{10: open}, nil, nil, false, RoadmapStatusIncomplete},
-		{"public item, anonymous viewer", roadmapTestLink(10, 7, "Done"), map[int64]Item{10: public}, nil, nil, true, RoadmapStatusItemsDone},
+		{"public item, anonymous viewer", roadmapTestLink(10, 7, "Done"), map[int64]Item{10: public}, nil, nil, false, RoadmapStatusIncomplete},
 		{"open item, disabled viewer", roadmapTestLink(10, 7, "Done"), map[int64]Item{10: open}, nil, disabled, false, RoadmapStatusIncomplete},
@@ -44,3 +44,3 @@ func TestBuildRoadmapNode(t *testing.T) {
 		{"restricted, unlisted viewer", roadmapTestLink(10, 7, "Done"), map[int64]Item{10: restricted}, aclBoth, other, false, RoadmapStatusIncomplete},
-		{"empty view_access reads as open", roadmapTestLink(10, 7, "Done"), map[int64]Item{10: {ID: 10}}, nil, other, true, RoadmapStatusItemsDone},
+		{"empty view_access reads as open", roadmapTestLink(10, 7, "Done"), map[int64]Item{10: {ID: 10, ProjectID: 1}}, nil, other, true, RoadmapStatusItemsDone},
 		{"item missing from the batch (deleted)", roadmapTestLink(10, 7, "Done"), map[int64]Item{}, nil, admin, false, RoadmapStatusIncomplete},
@@ -70,3 +70,3 @@ func TestBuildRoadmapNode(t *testing.T) {
 		archived.Archived = true
-		items := map[int64]Item{10: open, 11: {ID: 11, ViewAccess: ViewAccessOpen}}
+		items := map[int64]Item{10: open, 11: {ID: 11, ProjectID: 1, ViewAccess: ViewAccessOpen}}
 		node := buildRoadmapNode(RoadmapNodeRecord{ID: 1}, []RoadmapItemLink{trashed, archived}, items, nil, other)
@@ -86,3 +86,3 @@ func TestBuildRoadmapNode(t *testing.T) {
 		links := []RoadmapItemLink{roadmapTestLink(10, 1, "Done"), roadmapTestLink(11, 2, "Done"), roadmapTestLink(12, 3, "Done")}
-		items := map[int64]Item{10: open, 11: {ID: 11, ViewAccess: ViewAccessOpen}, 12: {ID: 12, ViewAccess: ViewAccessOpen}}
+		items := map[int64]Item{10: open, 11: {ID: 11, ProjectID: 1, ViewAccess: ViewAccessOpen}, 12: {ID: 12, ProjectID: 1, ViewAccess: ViewAccessOpen}}
 		node := buildRoadmapNode(RoadmapNodeRecord{ID: 1}, links, items, nil, other)
diff --git a/backend/internal/kanban/route_access_test.go b/backend/internal/kanban/route_access_test.go
index c82d1a9d..e5d79b7c 100644
--- a/backend/internal/kanban/route_access_test.go
+++ b/backend/internal/kanban/route_access_test.go
@@ -108,2 +108,3 @@ var routeAccessTable = map[routeAccess][]string{
 		"DELETE /api/projects/{id}/ai-conversations/{cid}",
+		"DELETE /api/projects/{id}/members/{userId}",
 		"DELETE /api/recurring-rules/{id}",
@@ -131,2 +132,3 @@ var routeAccessTable = map[routeAccess][]string{
 		"GET /api/projects/{id}/ai-chat",
+		"GET /api/projects/{id}/members",
 		"GET /api/projects/{id}/ai-chat-images/{iid}/content",
@@ -169,2 +171,3 @@ var routeAccessTable = map[routeAccess][]string{
 		"POST /api/projects/{id}/ai-chat",
+		"POST /api/projects/{id}/members",
 		"POST /api/projects/{id}/ai-chat-images",
diff --git a/backend/internal/kanban/sprint_memory_test.go b/backend/internal/kanban/sprint_memory_test.go
index 2c130cf6..7a53153d 100644
--- a/backend/internal/kanban/sprint_memory_test.go
+++ b/backend/internal/kanban/sprint_memory_test.go
@@ -378,3 +378,3 @@ func (m *memoryRepo) sprintWithItems(id int64) Sprint {
 		}
-		items = append(items, SprintItem{ID: c.ID, Number: c.Number, Title: c.Title, ColumnID: c.ColumnID, ViewAccess: c.ViewAccess, EditAccess: c.EditAccess, CreatedByUserID: c.CreatedByUserID})
+		items = append(items, SprintItem{ID: c.ID, ProjectID: m.cardProjectID(c), Number: c.Number, Title: c.Title, ColumnID: c.ColumnID, ViewAccess: c.ViewAccess, EditAccess: c.EditAccess, CreatedByUserID: c.CreatedByUserID})
 	}
@@ -395,3 +395,3 @@ func (m *memoryRepo) sprintWithACLStubs(id int64) Sprint {
 		}
-		items = append(items, SprintItem{ID: c.ID, ViewAccess: c.ViewAccess, EditAccess: c.EditAccess, CreatedByUserID: c.CreatedByUserID})
+		items = append(items, SprintItem{ID: c.ID, ProjectID: m.cardProjectID(c), ViewAccess: c.ViewAccess, EditAccess: c.EditAccess, CreatedByUserID: c.CreatedByUserID})
 	}
diff --git a/backend/internal/kanban/status_handler_test.go b/backend/internal/kanban/status_handler_test.go
index 679e8179..39560661 100644
--- a/backend/internal/kanban/status_handler_test.go
+++ b/backend/internal/kanban/status_handler_test.go
@@ -15,4 +15,4 @@ func statusRepo() *memoryRepo {
 	r.columns = append(r.columns, Column{ID: 4, Name: "レビュー待ち"}, Column{ID: 5, Name: strings.Repeat("あ", 60)})
-	r.cards[22] = Item{ID: 22, Number: 7, ColumnID: 1, Title: "keep title", Description: "keep description", PRURLs: []string{}, CreatedAt: time.Date(2026, 11, 12, 0, 0, 0, 0, time.UTC)}
-	r.cards[7] = Item{ID: 7, Number: 22, ColumnID: 1, Title: "other card", PRURLs: []string{}}
+	r.cards[22] = Item{ID: 22, ProjectID: 1, Number: 7, ColumnID: 1, Title: "keep title", Description: "keep description", PRURLs: []string{}, CreatedAt: time.Date(2026, 11, 12, 0, 0, 0, 0, time.UTC)}
+	r.cards[7] = Item{ID: 7, ProjectID: 1, Number: 22, ColumnID: 1, Title: "other card", PRURLs: []string{}}
 	return r
diff --git a/backend/internal/kanban/testdata/routes.golden.txt b/backend/internal/kanban/testdata/routes.golden.txt
index 654c3374..cf04ca6d 100644
--- a/backend/internal/kanban/testdata/routes.golden.txt
+++ b/backend/internal/kanban/testdata/routes.golden.txt
@@ -13,2 +13,3 @@ DELETE /api/projects/{id}/ai-chat	handler.clearProjectAIChat
 DELETE /api/projects/{id}/ai-conversations/{cid}	handler.deleteProjectAIConversation
+DELETE /api/projects/{id}/members/{userId}	handler.removeProjectMember
 DELETE /api/recurring-rules/{id}	handler.deleteRecurringRule
@@ -53,2 +54,3 @@ GET /api/projects/{id}/ai-conversations	handler.listProjectAIConversations
 GET /api/projects/{id}/ai-conversations/{cid}	handler.getProjectAIConversation
+GET /api/projects/{id}/members	handler.listProjectMembers
 GET /api/public-config	handler.publicConfig
@@ -116,2 +118,3 @@ POST /api/projects/{id}/ai-chat	handler.postProjectAIChat
 POST /api/projects/{id}/ai-chat-images	handler.createProjectAIChatImage
+POST /api/projects/{id}/members	handler.addProjectMember
 POST /api/recurring-rules	handler.createRecurringRule
diff --git a/backend/internal/kanban/todo_count_test.go b/backend/internal/kanban/todo_count_test.go
index 5a6d9927..25f51d70 100644
--- a/backend/internal/kanban/todo_count_test.go
+++ b/backend/internal/kanban/todo_count_test.go
@@ -53,3 +53,9 @@ func TestTodoCount(t *testing.T) {
 	m.users[0].Role = RoleMember
+	if _, err := m.CreateProject(t.Context(), "second"); err != nil {
+		t.Fatal(err)
+	}
 	check(4, 1, 1)
+	m.members = map[int64][]int64{uid: {1}}
+	check(1, 1, 0) // only project 1, whose Review item 11 is in the second Review column
+	m.members = nil
 	m.columns = m.columns[1:]
@@ -98,2 +104,3 @@ func TestTodoCountMySQL(t *testing.T) {
 	}
+	member = joinProjects(t, r, member, project.ID)
 	card, err := r.CreateItem(ctx, ItemInput{ProjectID: &project.ID, Title: "private", ColumnID: 1})
diff --git a/backend/internal/kanban/trash_list_test.go b/backend/internal/kanban/trash_list_test.go
index 08510af1..9d6a52c4 100644
--- a/backend/internal/kanban/trash_list_test.go
+++ b/backend/internal/kanban/trash_list_test.go
@@ -15,9 +15,10 @@ func TestFilterTrashForViewer(t *testing.T) {
 	creator := int64(5)
-	member := &User{ID: 7, Role: RoleMember}
-	creatorUser := &User{ID: 5, Role: RoleMember}
-	outsider := &User{ID: 8, Role: RoleMember}
-	editor := &User{ID: 9, Role: RoleMember}
-	disabled := &User{ID: 7, Role: RoleMember, Disabled: true}
+	member := &User{ID: 7, Role: RoleMember, memberOf: someProjects([]int64{1})}
+	creatorUser := &User{ID: 5, Role: RoleMember, memberOf: someProjects([]int64{1})}
+	outsider := &User{ID: 8, Role: RoleMember, memberOf: someProjects([]int64{1})}
+	editor := &User{ID: 9, Role: RoleMember, memberOf: someProjects([]int64{1})}
+	disabled := &User{ID: 7, Role: RoleMember, memberOf: someProjects([]int64{1}), Disabled: true}
 	admin := &User{ID: 1, Role: RoleAdmin}
 	entry := func(id int64, state ItemACLState) TrashEntry {
+		state.ProjectID = 1
 		return TrashEntry{TrashItem: TrashItem{ID: id}, ACL: state}
@@ -38,3 +39,3 @@ func TestFilterTrashForViewer(t *testing.T) {
 	}{
-		{"anonymous sees only public", nil, []int64{1}},
+		{"anonymous is in no project and sees none", nil, []int64{}},
 		{"a listed member", member, []int64{1, 2, 3, 4, 7}},
@@ -43,3 +44,4 @@ func TestFilterTrashForViewer(t *testing.T) {
 		{"an editor on the edit allowlist", editor, []int64{1, 2, 4, 5, 7}},
-		{"a disabled user sees only public", disabled, []int64{1}},
+		{"a disabled user sees none", disabled, []int64{}},
+		{"someone outside the project sees none, public included", &User{ID: 7, Role: RoleMember, memberOf: someProjects([]int64{2})}, []int64{}},
 		{"an admin sees all valid ones", admin, []int64{1, 2, 3, 4, 5, 7}},
diff --git a/backend/internal/kanban/trash_test.go b/backend/internal/kanban/trash_test.go
index 5353972d..fd1423ae 100644
--- a/backend/internal/kanban/trash_test.go
+++ b/backend/internal/kanban/trash_test.go
@@ -308,3 +308,3 @@ func TestMySQLListTrashCarriesTheAccessPolicyOfEachRow(t *testing.T) {
 	}
-	if visible := filterTrashForViewer(listed, &User{ID: author.ID, Role: RoleMember}); len(visible) != 3 {
+	if visible := filterTrashForViewer(listed, &User{ID: author.ID, Role: RoleMember, memberOf: someProjects([]int64{a.ProjectID})}); len(visible) != 3 {
 		t.Fatalf("the author sees %d rows; want 3", len(visible))
diff --git a/backend/internal/kanban/user_active_project_test.go b/backend/internal/kanban/user_active_project_test.go
index b59356e2..4619a151 100644
--- a/backend/internal/kanban/user_active_project_test.go
+++ b/backend/internal/kanban/user_active_project_test.go
@@ -25,3 +25,4 @@ func TestActiveProjectBelongsToTheUserMySQL(t *testing.T) {
 	for i, name := range []string{"first", "second"} {
-		s, err := r.CreateSession(t.Context(), apiKeyTestUser(t, r, name, RoleMember).ID, time.Now().UTC())
+		u := joinProjects(t, r, apiKeyTestUser(t, r, name, RoleMember), 1)
+		s, err := r.CreateSession(t.Context(), u.ID, time.Now().UTC())
 		if err != nil {
@@ -108,3 +109,2 @@ func TestActiveProjectFallsBackToTheSharedValueMySQL(t *testing.T) {
 	r := MySQLRepository{DB: db}
-	ctx := withUser(t.Context(), apiKeyTestUser(t, r, "user", RoleMember))
 	create := func(name string) int64 {
@@ -117,2 +117,4 @@ func TestActiveProjectFallsBackToTheSharedValueMySQL(t *testing.T) {
 	}
+	shared, own := create("shared"), create("own")
+	ctx := withUser(t.Context(), joinProjects(t, r, apiKeyTestUser(t, r, "user", RoleMember), 1, shared, own))
 	want := func(when string, id int64) {
@@ -123,3 +125,2 @@ func TestActiveProjectFallsBackToTheSharedValueMySQL(t *testing.T) {
 	}
-	shared, own := create("shared"), create("own")
 	if _, _, err := r.PatchBoardSettings(context.Background(), BoardSettingsPatch{ActiveProjectID: &shared}); err != nil {
@@ -164,4 +165,3 @@ func TestSwitchWithRepackLocksProjectsInOrderMySQL(t *testing.T) {
 	r := MySQLRepository{DB: db}
-	ctx := withUser(t.Context(), apiKeyTestUser(t, r, "switcher", RoleMember))
-	chosen, err := r.CreateProject(ctx, "chosen")
+	chosen, err := r.CreateProject(t.Context(), "chosen")
 	if err != nil {
@@ -169,2 +169,3 @@ func TestSwitchWithRepackLocksProjectsInOrderMySQL(t *testing.T) {
 	}
+	ctx := withUser(t.Context(), joinProjects(t, r, apiKeyTestUser(t, r, "switcher", RoleMember), 1, chosen.ID))
 	free, pack := CardLayoutFree, CardLayoutPack
@@ -207,4 +208,3 @@ func TestSwitchingAgainReplacesTheChoiceMySQL(t *testing.T) {
 	r := MySQLRepository{DB: mysqlTestDB(t, "")}
-	ctx := withUser(t.Context(), apiKeyTestUser(t, r, "switcher", RoleMember))
-	second, err := r.CreateProject(ctx, "second")
+	second, err := r.CreateProject(t.Context(), "second")
 	if err != nil {
@@ -212,2 +212,3 @@ func TestSwitchingAgainReplacesTheChoiceMySQL(t *testing.T) {
 	}
+	ctx := withUser(t.Context(), joinProjects(t, r, apiKeyTestUser(t, r, "switcher", RoleMember), 1, second.ID))
 	for _, id := range []int64{second.ID, 1, second.ID} {
diff --git a/backend/internal/kanban/users_migrate_test.go b/backend/internal/kanban/users_migrate_test.go
index 7b68037e..bccb4921 100644
--- a/backend/internal/kanban/users_migrate_test.go
+++ b/backend/internal/kanban/users_migrate_test.go
@@ -114,2 +114,5 @@ func TestEnsureSessionIDsHashedClearsOnceMySQL(t *testing.T) {
 	}
+	if err := r.InitializeProjectMembers(ctx); err != nil { // read with every session
+		t.Fatal(err)
+	}
 	mustExec(t, db, `INSERT INTO users (login_name, display_name, password_hash, role, disabled) VALUES ('u','u','x','admin',0)`)
@@ -161,2 +164,5 @@ func TestPurgeExpiredSessionsMySQL(t *testing.T) {
 	}
+	if err := r.InitializeProjectMembers(ctx); err != nil { // read with every session
+		t.Fatal(err)
+	}
 	mustExec(t, db, `INSERT INTO users (login_name, display_name, password_hash, role, disabled) VALUES ('u','u','x','admin',0)`)
diff --git a/backend/internal/kanban/project_outsider_integration_test.go b/backend/internal/kanban/project_outsider_integration_test.go
new file mode 100644
index 00000000..7c7dc5cf
--- /dev/null
+++ b/backend/internal/kanban/project_outsider_integration_test.go
@@ -0,0 +1,186 @@
+package kanban
+
+import (
+	"database/sql"
+	"fmt"
+	"maps"
+	"slices"
+	"strings"
+	"testing"
+	"time"
+)
+
+// outsiderMySQLFixture stores the records of outsiderFixture for owner in MySQL. It returns the
+// number of outsiderItem.
+func outsiderMySQLFixture(t *testing.T, r MySQLRepository, admin, owner User) int64 {
+	t.Helper()
+	ctx := withUser(t.Context(), admin)
+	secret := apiKeyTestUser(t, r, outsiderSecret, RoleMember)
+	mustExec(t, r.DB, `ALTER TABLE projects AUTO_INCREMENT=2`)
+	for id := int64(2); id <= 4; id++ {
+		p, err := r.CreateProject(withUser(t.Context(), secret), outsiderSecret)
+		if err != nil || p.ID != id {
+			t.Fatalf("project = %+v, %v, want id %d", p, err, id)
+		}
+	}
+	mustExec(t, r.DB, fmt.Sprintf(`ALTER TABLE items AUTO_INCREMENT=%d`, outsiderItem))
+	project, number := int64(2), int64(0)
+	for id := int64(outsiderItem); id <= outsiderArchived; id++ {
+		it, err := r.CreateItem(ctx, ItemInput{ColumnID: 1, ProjectID: &project, Title: outsiderSecret, Description: outsiderSecret, PRURLs: []string{outsiderPRURL}})
+		if err != nil || it.ID != id {
+			t.Fatalf("item = %+v, %v, want id %d", it, err, id)
+		}
+		if id == outsiderItem {
+			number = it.Number
+		}
+	}
+	for _, q := range []struct {
+		query string
+		args  []any
+	}{
+		{`UPDATE items SET view_access='public'`, nil},
+		{`UPDATE items SET deleted_at=NOW(6) WHERE id=?`, []any{outsiderTrash}},
+		{`UPDATE items SET done_at=NOW(6), archived_at=NOW(6), column_id=3 WHERE id=?`, []any{outsiderArchived}},
+		{`INSERT INTO item_comments(id, item_id, body) VALUES(11, 11, ?)`, []any{outsiderSecret}},
+		{`INSERT INTO item_ai_messages(id, item_id, role, body) VALUES(11, 11, 'user', ?)`, []any{outsiderSecret}},
+		{`INSERT INTO item_attachments(id, item_id, field, object_key, content_type, byte_size, original_name) VALUES(11, 11, 'description', 'k', 'image/png', 1, ?)`, []any{outsiderSecret}},
+		{`INSERT INTO project_ai_conversations(id, project_id, user_id, title) VALUES(11, 2, ?, ?)`, []any{owner.ID, outsiderSecret}},
+		{`INSERT INTO project_ai_messages(id, project_id, user_id, conversation_id, role, body) VALUES(11, 2, ?, 11, 'assistant', ?)`, []any{owner.ID, outsiderSecret}},
+		{`INSERT INTO project_ai_proposals(id, message_id, project_id, user_id, kind, title) VALUES(11, 11, 2, ?, 'item_create', ?)`, []any{owner.ID, outsiderSecret}},
+		{`INSERT INTO project_ai_chat_images(id, project_id, user_id, content_type, bytes) VALUES(11, 2, ?, 'image/png', 'x')`, []any{owner.ID}},
+		{`INSERT INTO roadmap_nodes(id, project_id, title, description) VALUES(11, 2, ?, '')`, []any{outsiderSecret}},
+		{`INSERT INTO coverage_records(id, project_id, percent, branch, note, created_by_user_id) VALUES(11, 2, 1, 'main', ?, 1)`, []any{outsiderSecret}},
+		{`INSERT INTO code_line_records(id, project_id, product_lines, test_lines, branch, note, created_by_user_id) VALUES(11, 2, 1, 1, 'main', ?, 1)`, []any{outsiderSecret}},
+		{`INSERT INTO perf_records(id, project_id, label, samples_json, created_by_user_id) VALUES(11, 2, ?, '[]', 1)`, []any{outsiderSecret}},
+		{`INSERT INTO recurring_rules(id, project_id, name, title, description, cron, timezone, column_id) VALUES(11, 2, ?, 't', '', '0 9 * * 1', 'UTC', 1)`, []any{outsiderSecret}},
+		{`INSERT INTO sprint_weekly_rules(id, project_id, name, goal) VALUES(11, 2, ?, '')`, []any{outsiderSecret}},
+		{`INSERT INTO sprints(id, project_id, name, goal, start_date, end_date, status) VALUES(11, 2, ?, '', '2027-01-04', '2027-01-10', 'planned')`, []any{outsiderSecret}},
+		{`INSERT INTO sprints(id, project_id, name, goal, start_date, end_date, status) VALUES(12, 4, ?, '', '2027-01-04', '2027-01-10', 'active')`, []any{outsiderSecret}},
+	} {
+		if _, err := r.DB.Exec(q.query, q.args...); err != nil {
+			t.Fatalf("%s: %v", q.query, err)
+		}
+	}
+	if _, err := r.ListItemTemplatesEnsuringSeeds(ctx, 2); err != nil {
+		t.Fatal(err)
+	}
+	return number
+}
+
+// tableChecksums has a checksum of every table except those a refused request may write to.
+func tableChecksums(t *testing.T, db *sql.DB) map[string]int64 {
+	t.Helper()
+	rows, err := db.Query(`SELECT table_name FROM information_schema.tables WHERE table_schema=DATABASE() AND table_name NOT IN ('sessions', 'security_audit_events')`)
+	if err != nil {
+		t.Fatal(err)
+	}
+	defer rows.Close()
+	var names []string
+	for rows.Next() {
+		var name string
+		if err := rows.Scan(&name); err != nil {
+			t.Fatal(err)
+		}
+		names = append(names, name)
+	}
+	if err := rows.Err(); err != nil {
+		t.Fatal(err)
+	}
+	sums := map[string]int64{}
+	for _, name := range names {
+		var table string
+		var sum sql.NullInt64
+		if err := db.QueryRow("CHECKSUM TABLE `"+name+"`").Scan(&table, &sum); err != nil {
+			t.Fatal(err)
+		}
+		sums[name] = sum.Int64
+	}
+	return sums
+}
+
+// The checks that live in the SQL of the repository, which the memory repository only mirrors.
+func TestOutsiderCannotUseAnyProjectRouteMySQL(t *testing.T) {
+	db := mysqlTestDB(t, "")
+	r := MySQLRepository{DB: db}
+	mustInit(t, r)
+	admin, err := r.GetUserByLoginName(t.Context(), "admin")
+	if err != nil {
+		t.Fatal(err)
+	}
+	outsider := apiKeyTestUser(t, r, "mem", RoleMember)
+	if _, err := r.AddProjectMember(t.Context(), 1, outsider.ID); err != nil {
+		t.Fatal(err)
+	}
+	number := outsiderMySQLFixture(t, r, admin, outsider)
+	session, err := r.CreateSession(t.Context(), outsider.ID, time.Now().UTC())
+	if err != nil {
+		t.Fatal(err)
+	}
+	adminSession, err := r.CreateSession(t.Context(), admin.ID, time.Now().UTC())
+	if err != nil {
+		t.Fatal(err)
+	}
+	h := NewHandler(r, outsiderOptions(NewMemoryBlobStorage())...)
+
+	notForAdmin := []string{
+		"GET /api/items/by-number/{number}/attachments/{id}/content", // no bytes are stored here
+		// These belong to the outsider.
+		"GET /api/projects/{id}/ai-chat-images/{iid}/content",
+		"GET /api/projects/{id}/ai-conversations/{cid}",
+	}
+	before := tableChecksums(t, db)
+	for _, pattern := range routeAccessTable[routeProject] {
+		c, ok := outsiderCases[pattern]
+		if !ok {
+			continue
+		}
+		t.Run(pattern, func(t *testing.T) {
+			if strings.HasPrefix(pattern, "GET ") && !slices.Contains(notForAdmin, pattern) {
+				if res := c.send(t, h, pattern, adminSession.ID, outsiderTargets(number)); res.Code != 200 {
+					t.Fatalf("as an admin = %d %s: the request proves nothing", res.Code, res.Body)
+				}
+			}
+			got := c.send(t, h, pattern, session.ID, outsiderTargets(number))
+			missing := c.send(t, h, pattern, session.ID, noTargets)
+			if got.Code != missing.Code || got.Body.String() != missing.Body.String() {
+				t.Errorf("= %d %s, want the answer for an unknown id: %d %s", got.Code, got.Body, missing.Code, missing.Body)
+			}
+			if after := tableChecksums(t, db); !maps.Equal(after, before) {
+				t.Errorf("changed the data: %v, want %v", after, before)
+				before = after
+			}
+		})
+	}
+	for _, tc := range outsiderLists() {
+		t.Run(tc.method+" "+tc.path, func(t *testing.T) { tc.check(t, h, session.ID) })
+	}
+}
+
+// The layout is shared by everyone, so switching it also renumbers what the caller cannot see.
+func TestPackingRenumbersEveryProjectMySQL(t *testing.T) {
+	r := MySQLRepository{DB: mysqlTestDB(t, "")}
+	p, err := r.CreateProject(t.Context(), "other")
+	if err != nil {
+		t.Fatal(err)
+	}
+	var ids []int64
+	for range 2 {
+		it, err := r.CreateItem(t.Context(), ItemInput{ColumnID: 1, ProjectID: &p.ID, Title: "x"})
+		if err != nil {
+			t.Fatal(err)
+		}
+		ids = append(ids, it.ID)
+	}
+	mustExec(t, r.DB, fmt.Sprintf(`UPDATE items SET offset_y=IF(id=%d, 300, 50) WHERE id IN (%d, %d)`, ids[0], ids[0], ids[1]))
+	ctx := withProjectAccess(t.Context(), someProjects(nil))
+	for _, layout := range []string{CardLayoutFree, CardLayoutPack} {
+		if _, _, err := r.UpdateBoardSettings(ctx, BoardSettings{CardLayout: layout}); err != nil {
+			t.Fatal(err)
+		}
+	}
+	for i, want := range []int{1, 0} {
+		if it, err := r.GetItem(t.Context(), ids[i]); err != nil || it.Position != want {
+			t.Errorf("item %d is at %d, %v, want %d", i+1, it.Position, err, want)
+		}
+	}
+}
diff --git a/backend/internal/kanban/project_outsider_routes_test.go b/backend/internal/kanban/project_outsider_routes_test.go
new file mode 100644
index 00000000..90e6d1bd
--- /dev/null
+++ b/backend/internal/kanban/project_outsider_routes_test.go
@@ -0,0 +1,400 @@
+package kanban
+
+import (
+	"context"
+	"fmt"
+	"io"
+	"net/http"
+	"net/http/httptest"
+	"reflect"
+	"strings"
+	"testing"
+	"time"
+)
+
+const outsiderSecret = "outsider-secret"
+
+// outsiderCase is one request to a routeProject route. In path and body, {P} is the project, {X} the
+// id of a record in it and {N} the number of its item.
+type outsiderCase struct {
+	path, body string
+	upload     bool // send body as an image file
+}
+
+// outsiderCases has a request for every routeProject route that names a project or something in one.
+// Each succeeds for an admin, so a refusal is about the caller and not about the request.
+var outsiderCases = map[string]outsiderCase{
+	"DELETE /api/code-line-records/{id}":                                 {path: "/api/code-line-records/{X}?projectId={P}"},
+	"DELETE /api/coverage-records/{id}":                                  {path: "/api/coverage-records/{X}?projectId={P}"},
+	"DELETE /api/items/by-number/{number}/ai-chat":                       {path: "/api/items/by-number/{N}/ai-chat?projectId={P}"},
+	"DELETE /api/items/by-number/{number}/attachments/{id}":              {path: "/api/items/by-number/{N}/attachments/{X}?projectId={P}"},
+	"DELETE /api/items/by-number/{number}/comments/{id}":                 {path: "/api/items/by-number/{N}/comments/{X}?projectId={P}"},
+	"DELETE /api/items/{id}":                                             {path: "/api/items/{X}"},
+	"DELETE /api/perf-records/{id}":                                      {path: "/api/perf-records/{X}?projectId={P}"},
+	"DELETE /api/projects/{id}":                                          {path: "/api/projects/{EMPTY}"},
+	"DELETE /api/projects/{id}/ai-chat":                                  {path: "/api/projects/{P}/ai-chat"},
+	"DELETE /api/projects/{id}/ai-conversations/{cid}":                   {path: "/api/projects/{P}/ai-conversations/{X}"},
+	"DELETE /api/projects/{id}/members/{userId}":                         {path: "/api/projects/{P}/members/3"},
+	"DELETE /api/recurring-rules/{id}":                                   {path: "/api/recurring-rules/{X}?projectId={P}"},
+	"DELETE /api/sprints/{id}":                                           {path: "/api/sprints/{X}?projectId={P}"},
+	"DELETE /api/trash/{id}":                                             {path: "/api/trash/{TRASH}?projectId={P}"},
+	"GET /api/archive":                                                   {path: "/api/archive?projectId={P}"},
+	"GET /api/backlog":                                                   {path: "/api/backlog?projectId={P}"},
+	"GET /api/board":                                                     {path: "/api/board?projectId={P}"},
+	"GET /api/code-line-records":                                         {path: "/api/code-line-records?projectId={P}"},
+	"GET /api/coverage-records":                                          {path: "/api/coverage-records?projectId={P}"},
+	"GET /api/coverage-records/{id}":                                     {path: "/api/coverage-records/{X}?projectId={P}"},
+	"GET /api/item-templates":                                            {path: "/api/item-templates?projectId={P}"},
+	"GET /api/item-titles":                                               {path: "/api/item-titles?projectId={P}&numbers={N}"},
+	"GET /api/items/by-number/{number}":                                  {path: "/api/items/by-number/{N}?projectId={P}"},
+	"GET /api/items/by-number/{number}/ai-chat":                          {path: "/api/items/by-number/{N}/ai-chat?projectId={P}"},
+	"GET /api/items/by-number/{number}/attachments":                      {path: "/api/items/by-number/{N}/attachments?projectId={P}"},
+	"GET /api/items/by-number/{number}/attachments/{id}/content":         {path: "/api/items/by-number/{N}/attachments/{X}/content?projectId={P}"},
+	"GET /api/items/by-number/{number}/command-templates":                {path: "/api/items/by-number/{N}/command-templates?projectId={P}"},
+	"GET /api/items/by-number/{number}/comments":                         {path: "/api/items/by-number/{N}/comments?projectId={P}"},
+	"GET /api/items/by-number/{number}/history":                          {path: "/api/items/by-number/{N}/history?projectId={P}"},
+	"GET /api/items/{id}":                                                {path: "/api/items/{X}"},
+	"GET /api/perf-records":                                              {path: "/api/perf-records?projectId={P}"},
+	"GET /api/perf-records/{id}":                                         {path: "/api/perf-records/{X}?projectId={P}"},
+	"GET /api/projects/{id}/ai-chat":                                     {path: "/api/projects/{P}/ai-chat"},
+	"GET /api/projects/{id}/members":                                     {path: "/api/projects/{P}/members"},
+	"GET /api/projects/{id}/ai-chat-images/{iid}/content":                {path: "/api/projects/{P}/ai-chat-images/{X}/content"},
+	"GET /api/projects/{id}/ai-conversations":                            {path: "/api/projects/{P}/ai-conversations"},
+	"GET /api/projects/{id}/ai-conversations/{cid}":                      {path: "/api/projects/{P}/ai-conversations/{X}"},
+	"GET /api/recurring-rules":                                           {path: "/api/recurring-rules?projectId={P}"},
+	"GET /api/roadmap-embed":                                             {path: "/api/roadmap-embed?projectId={P}"},
+	"GET /api/roadmap-export":                                            {path: "/api/roadmap-export?projectId={P}"},
+	"GET /api/sprint-weekly-rules":                                       {path: "/api/sprint-weekly-rules?projectId={P}"},
+	"GET /api/sprints":                                                   {path: "/api/sprints?projectId={P}"},
+	"GET /api/sprints/{id}":                                              {path: "/api/sprints/{X}?projectId={P}"},
+	"GET /api/trash":                                                     {path: "/api/trash?projectId={P}"},
+	"PATCH /api/board/settings":                                          {path: "/api/board/settings", body: `{"activeProjectId":{P}}`},
+	"PATCH /api/items/by-number/{number}/assignee":                       {path: "/api/items/by-number/{N}/assignee?projectId={P}", body: `{"assignee":"x"}`},
+	"PATCH /api/items/by-number/{number}/comments/{id}":                  {path: "/api/items/by-number/{N}/comments/{X}?projectId={P}", body: `{"body":"x"}`},
+	"PATCH /api/items/by-number/{number}/status":                         {path: "/api/items/by-number/{N}/status?projectId={P}", body: `{"status":"Doing"}`},
+	"PATCH /api/items/{id}":                                              {path: "/api/items/{X}", body: `{"title":"x"}`},
+	"PATCH /api/items/{id}/acl":                                          {path: "/api/items/{X}/acl", body: `{"viewAccess":"restricted","editAccess":"restricted","viewUserIds":[],"editUserIds":[]}`},
+	"PATCH /api/projects/{id}":                                           {path: "/api/projects/{P}", body: `{"name":"x"}`},
+	"PATCH /api/projects/{id}/ai-proposals/{pid}":                        {path: "/api/projects/{P}/ai-proposals/{X}", body: `{"state":"dismissed"}`},
+	"PATCH /api/recurring-rules/{id}":                                    {path: "/api/recurring-rules/{X}?projectId={P}", body: `{"name":"x"}`},
+	"PATCH /api/sprint-weekly-rules/{id}":                                {path: "/api/sprint-weekly-rules/{X}?projectId={P}", body: `{"enabled":false}`},
+	"PATCH /api/sprints/{id}":                                            {path: "/api/sprints/{X}?projectId={P}", body: `{"name":"x"}`},
+	"POST /api/code-line-records":                                        {path: "/api/code-line-records?projectId={P}", body: `{"productLines":1,"testLines":1,"branch":"main"}`},
+	"POST /api/coverage-records":                                         {path: "/api/coverage-records?projectId={P}", body: `{"percent":1,"branch":"main"}`},
+	"POST /api/item-search":                                              {path: "/api/item-search", body: `{"projectId":{P},"query":"x"}`},
+	"POST /api/items":                                                    {path: "/api/items", body: `{"title":"x","columnId":1,"projectId":{P}}`},
+	"POST /api/items/by-number/{number}/ai-chat":                         {path: "/api/items/by-number/{N}/ai-chat?projectId={P}", body: `{"message":"x"}`},
+	"POST /api/items/by-number/{number}/attachments":                     {path: "/api/items/by-number/{N}/attachments?projectId={P}", upload: true},
+	"POST /api/items/by-number/{number}/attachments/from-ai-chat-images": {path: "/api/items/by-number/{N}/attachments/from-ai-chat-images?projectId={P}", body: `{"imageIds":[1]}`},
+	"POST /api/items/by-number/{number}/comments":                        {path: "/api/items/by-number/{N}/comments?projectId={P}", body: `{"body":"x"}`},
+	"POST /api/items/{id}/restore":                                       {path: "/api/items/{TRASH}/restore?projectId={P}"},
+	"POST /api/items/{id}/unarchive":                                     {path: "/api/items/{ARCHIVED}/unarchive?projectId={P}"},
+	"POST /api/perf-records":                                             {path: "/api/perf-records?projectId={P}", body: `{"label":"x","samples":[{"path":"/","method":"GET","medianMs":1}]}`},
+	"POST /api/projects/{id}/ai-chat":                                    {path: "/api/projects/{P}/ai-chat", body: `{"message":"x"}`},
+	"POST /api/projects/{id}/members":                                    {path: "/api/projects/{P}/members", body: `{"loginName":"mem"}`},
+	"POST /api/projects/{id}/ai-chat-images":                             {path: "/api/projects/{P}/ai-chat-images", upload: true},
+	"POST /api/recurring-rules":                                          {path: "/api/recurring-rules", body: `{"projectId":{P},"name":"n","title":"t","cron":"0 9 * * 1","columnId":1}`},
+	"POST /api/sprints":                                                  {path: "/api/sprints", body: `{"projectId":{P},"name":"x","startDate":"2027-01-04","endDate":"2027-01-10"}`},
+	"POST /api/sprints/{id}/activate":                                    {path: "/api/sprints/{X}/activate?projectId={P}"},
+	"POST /api/sprints/{id}/complete":                                    {path: "/api/sprints/{ACTIVE}/complete?projectId={BUSY}"},
+	"POST /api/users/me/api-keys/projects/{projectId}":                   {path: "/api/users/me/api-keys/projects/{P}", body: `{"name":"x"}`},
+	"PUT /api/backlog/order":                                             {path: "/api/backlog/order", body: `{"itemIds":[{X},{ARCHIVED}]}`},
+	"PUT /api/items/by-number/{number}/command-templates":                {path: "/api/items/by-number/{N}/command-templates?projectId={P}", body: `{"templateIds":[]}`},
+	"PUT /api/items/order":                                               {path: "/api/items/order", body: `{"columns":[{"columnId":1,"itemIds":[{X}]}]}`},
+	"PUT /api/projects/order":                                            {path: "/api/projects/order", body: `{"projectIds":[1,{P},3,4]}`},
+	"PUT /api/sprints/{id}/items":                                        {path: "/api/sprints/{X}/items?projectId={P}", body: `{"itemIds":[{X}]}`},
+}
+
+// outsiderUntargeted are the routeProject routes that take no project: the caller sees what the
+// caller may see. The value says which test checks that.
+var outsiderUntargeted = map[string]string{
+	"GET /api/projects":                   "TestOutsiderListsLeakNothing",
+	"GET /api/todo-count":                 "TestTodoCount",
+	"GET /api/weekly-reports/suggestions": "TestOutsiderListsLeakNothing",
+	"POST /api/items/refined":             "TestOutsiderListsLeakNothing",
+	"POST /api/pr-titles":                 "TestOutsiderListsLeakNothing",
+	"POST /api/projects":                  "TestCreateProjectRecordsCreatorMySQL",
+}
+
+const (
+	outsiderItem     = 11
+	outsiderTrash    = 12
+	outsiderArchived = 13
+
+	outsiderActiveSprint = 12
+
+	outsiderPRURL = "https://github.com/o/r/pull/77"
+)
+
+// outsiderFixture has project 2 with one record of every kind, all with id outsiderItem where the id
+// is ours to choose. User 2 is a member of project 1 only; user 3 is the only member of
+// the others: 2, 3 (empty) and 4 (has the running sprint).
+// It returns the session of caller: 1, the admin, or 2.
+func outsiderFixture(t *testing.T, caller int64) (*memoryRepo, http.Handler, string) {
+	t.Helper()
+	m := fresh()
+	outsider := memberSession(t, m)
+	ctx := withUser(t.Context(), m.users[0])
+	now := time.Now().UTC()
+	m.users = append(m.users, User{ID: 3, LoginName: outsiderSecret, DisplayName: outsiderSecret, Role: RoleMember, PasswordChangedAt: now})
+	for id := int64(2); id <= 4; id++ {
+		m.projects = append(m.projects, Project{ID: id, Name: outsiderSecret, Position: int(id), RoadmapView: RoadmapViewMembers, RoadmapEdit: RoadmapEditMembers})
+	}
+	m.nextProject = 5
+	m.members = map[int64][]int64{1: {1}, 2: {1}, 3: {2, 3, 4}}
+	m.userActive[1] = 2
+
+	item := func(id int64, change func(*Item)) {
+		it := Item{ID: id, Number: id, ColumnID: 1, ProjectID: 2, Title: outsiderSecret, Description: outsiderSecret,
+			ViewAccess: ViewAccessPublic, EditAccess: EditAccessOpen, CreatedAt: now, UpdatedAt: now, PRURLs: []string{outsiderPRURL}}
+		if change != nil {
+			change(&it)
+		}
+		m.cards[id] = it
+	}
+	item(outsiderItem, nil)
+	item(outsiderTrash, func(it *Item) { it.DeletedAt = &now })
+	item(outsiderArchived, func(it *Item) { it.ArchivedAt, it.DoneAt, it.ColumnID = &now, &now, 3 })
+	m.next = 14
+
+	must := func(err error) {
+		t.Helper()
+		if err != nil {
+			t.Fatal(err)
+		}
+	}
+	m.nextCommentID = outsiderItem
+	_, err := m.CreateComment(ctx, outsiderItem, "x", outsiderSecret, 1)
+	must(err)
+	must(m.AppendAITurn(ctx, outsiderItem, outsiderSecret, outsiderSecret, 1, 1))
+	blobs := NewMemoryBlobStorage()
+	seedOutsiderRecords(t, m, ctx, caller, blobs)
+	session := HandlerTestSessionID
+	if caller == 2 {
+		session = outsider
+	}
+	return m, NewHandler(m, outsiderOptions(blobs)...), session
+}
+
+// outsiderState is everything stored except sessions and the audit log, which a refused request may touch.
+func outsiderState(m *memoryRepo) map[string]string {
+	state := map[string]string{}
+	v := reflect.ValueOf(m).Elem()
+	for i := range v.NumField() {
+		name := v.Type().Field(i).Name
+		if k := v.Field(i).Kind(); (k == reflect.Map || k == reflect.Slice) && name != "sessions" && name != "securityAuditEvents" {
+			state[name] = fmt.Sprintf("%+v", v.Field(i))
+		}
+	}
+	return state
+}
+
+// outsiderTargets fills in the records of the fixture; itemNumber is the number of outsiderItem.
+func outsiderTargets(itemNumber int64) *strings.Replacer {
+	return strings.NewReplacer("{P}", "2", "{EMPTY}", "3", "{BUSY}", "4", "{X}", fmt.Sprint(outsiderItem), "{N}", fmt.Sprint(itemNumber),
+		"{TRASH}", fmt.Sprint(outsiderTrash), "{ARCHIVED}", fmt.Sprint(outsiderArchived), "{ACTIVE}", fmt.Sprint(outsiderActiveSprint))
+}
+
+// noTargets fills in ids that nothing has.
+var noTargets = strings.NewReplacer("{P}", "9999", "{EMPTY}", "9999", "{BUSY}", "9999", "{X}", "9999", "{N}", "9999",
+	"{TRASH}", "9999", "{ARCHIVED}", "9998", "{ACTIVE}", "9999")
+
+func (c outsiderCase) send(t *testing.T, h http.Handler, pattern, session string, fill *strings.Replacer) *httptest.ResponseRecorder {
+	t.Helper()
+	method, _, _ := strings.Cut(pattern, " ")
+	if c.upload {
+		w := httptest.NewRecorder()
+		h.ServeHTTP(w, multipartImageRequest(t, method, fill.Replace(c.path), "a.png", "image/png", pngBytes(), session))
+		return w
+	}
+	return requestWithCookie(h, method, fill.Replace(c.path), fill.Replace(c.body), session)
+}
+
+// ifNoneMatchAny makes every request match whatever ETag the answer has.
+func ifNoneMatchAny(h http.Handler) http.Handler {
+	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
+		r.Header.Set("If-None-Match", "*")
+		h.ServeHTTP(w, r)
+	})
+}
+
+// loginSpy records which projects the login handler may use.
+type loginSpy struct {
+	*memoryRepo
+	access projectAccess
+}
+
+func (s *loginSpy) GetUserByLoginName(ctx context.Context, name string) (User, error) {
+	s.access = projectAccessFrom(ctx)
+	return s.memoryRepo.GetUserByLoginName(ctx, name)
+}
+
+// A route that is reached without signing in may use no project.
+func TestRequestsWithoutAUserUseNoProject(t *testing.T) {
+	t.Parallel()
+	spy := &loginSpy{memoryRepo: fresh(), access: allProjects()}
+	requestWithCookie(NewHandler(spy), "POST", "/api/auth/login", `{"loginName":"nobody","password":"x"}`, "")
+	if spy.access.allows(1) {
+		t.Error("the login request may use project 1")
+	}
+}
+
+// Someone outside a project gets the same answer for it as for a project that does not exist, and
+// changes nothing.
+func TestOutsiderCannotUseAnyProjectRoute(t *testing.T) {
+	t.Parallel()
+	for _, pattern := range routeAccessTable[routeProject] {
+		c, ok := outsiderCases[pattern]
+		if !ok {
+			if outsiderUntargeted[pattern] == "" {
+				t.Errorf("%s has no request in outsiderCases", pattern)
+			}
+			continue
+		}
+		t.Run(pattern, func(t *testing.T) {
+			t.Parallel()
+			_, h, admin := outsiderFixture(t, 1)
+			if res := c.send(t, h, pattern, admin, outsiderTargets(outsiderItem)); res.Code >= 300 {
+				t.Fatalf("as an admin = %d %s: the request proves nothing", res.Code, res.Body)
+			}
+
+			m, h, outsider := outsiderFixture(t, 2)
+			before := outsiderState(m)
+			got := c.send(t, h, pattern, outsider, outsiderTargets(outsiderItem))
+			for name, after := range outsiderState(m) {
+				if after != before[name] {
+					t.Errorf("changed %s:\n%s\nwant\n%s", name, after, before[name])
+				}
+			}
+			missing := c.send(t, h, pattern, outsider, noTargets)
+			if got.Code != missing.Code || got.Body.String() != missing.Body.String() {
+				t.Errorf("= %d %s, want the answer for an unknown id: %d %s", got.Code, got.Body, missing.Code, missing.Body)
+			}
+			if again := c.send(t, ifNoneMatchAny(h), pattern, outsider, outsiderTargets(outsiderItem)); again.Code == http.StatusNotModified {
+				t.Error("= 304 for someone who kept the ETag")
+			}
+		})
+	}
+}
+
+// The sprint is the caller's own; only the item is not.
+func TestSprintTakesNoItemOfAnotherProject(t *testing.T) {
+	m, h, outsider := outsiderFixture(t, 2)
+	sprint, err := m.CreateSprint(t.Context(), SprintCreateInput{ProjectID: 1, Name: "mine", StartDate: "2027-02-01", EndDate: "2027-02-07"})
+	if err != nil {
+		t.Fatal(err)
+	}
+	put := func(item int64) *httptest.ResponseRecorder {
+		return requestWithCookie(h, "PUT", fmt.Sprintf("/api/sprints/%d/items?projectId=1", sprint.ID), fmt.Sprintf(`{"itemIds":[%d]}`, item), outsider)
+	}
+	got, missing := put(outsiderItem), put(9999)
+	if got.Code != 404 || got.Body.String() != missing.Body.String() {
+		t.Errorf("= %d %s, want the answer for an unknown id: %d %s", got.Code, got.Body, missing.Code, missing.Body)
+	}
+}
+
+func TestRefinedItemWithoutAProjectDoesNotCallTheAI(t *testing.T) {
+	m := fresh()
+	session := memberSession(t, m)
+	m.members = map[int64][]int64{}
+	f := &fakeFormatter{fn: ok("題名", "説明")}
+	w := requestWithCookie(newRefined(m, f), "POST", "/api/items/refined", `{"title":"x"}`, session)
+	if w.Code != 400 || f.callCount() != 0 {
+		t.Errorf("= %d %s after %d AI calls, want 400 without one", w.Code, w.Body, f.callCount())
+	}
+}
+
+// thisSunday is the start of the current week as the weekly report counts it.
+func thisSunday() string {
+	now := time.Now().UTC()
+	return now.AddDate(0, 0, -int(now.Weekday())).Format("2006-01-02")
+}
+
+type outsiderList struct{ method, path, body string }
+
+// outsiderLists are requests that name no project, or only one the outsider uses, and must not show the others.
+func outsiderLists() []outsiderList {
+	return []outsiderList{
+		{"GET", "/api/projects", ""},
+		{"GET", "/api/board", ""},
+		{"GET", "/api/board/meta", ""},
+		{"GET", "/api/backlog", ""},
+		{"GET", "/api/users", ""},
+		{"GET", "/api/weekly-reports/suggestions?weekStart=" + thisSunday(), ""},
+		{"PATCH", "/api/board/settings", `{"cardLayout":"free"}`},
+		{"PATCH", "/api/board/settings", `{"cardLayout":"pack"}`}, // answers with the items it moved
+		{"POST", "/api/items/refined", `{"title":"下書きタイトルです"}`},
+		{"POST", "/api/pr-titles", `{"urls":["` + outsiderPRURL + `"]}`},
+	}
+}
+
+func (l outsiderList) check(t *testing.T, h http.Handler, session string) {
+	t.Helper()
+	if res := requestWithCookie(h, l.method, l.path, l.body, session); res.Code >= 300 || strings.Contains(res.Body.String(), outsiderSecret) {
+		t.Errorf("= %d %s, want success without %q", res.Code, res.Body, outsiderSecret)
+	}
+}
+
+func TestOutsiderListsLeakNothing(t *testing.T) {
+	t.Parallel()
+	_, h, outsider := outsiderFixture(t, 2)
+	for _, tc := range outsiderLists() {
+		t.Run(tc.method+" "+tc.path, func(t *testing.T) { tc.check(t, h, outsider) })
+	}
+}
+
+// seedOutsiderRecords adds the records that hang on project 2 and not on an item. The conversation
+// belongs to owner, who may have been a member once.
+func seedOutsiderRecords(t *testing.T, m *memoryRepo, ctx context.Context, owner int64, blobs BlobStorage) {
+	t.Helper()
+	must := func(err error) {
+		t.Helper()
+		if err != nil {
+			t.Fatal(err)
+		}
+	}
+	const id = outsiderItem
+	m.nextAttachmentID, m.nextProjectAIConversationID, m.nextProjectAIProposalID, m.nextProjectAIChatImageID = id, id-1, id-1, id-1
+	_, err := m.CreateAttachment(ctx, blobs, id, "description", nil, outsiderSecret, "image/png", 0, strings.NewReader(string(pngBytes())), nil)
+	must(err)
+	_, err = m.CreateProjectAIChatImage(ctx, 2, owner, "image/png", pngBytes())
+	must(err)
+	_, err = m.AppendProjectAITurn(ctx, 2, owner, nil, ProjectAITurn{
+		Title: outsiderSecret, UserBody: outsiderSecret, AssistantBody: outsiderSecret,
+		Proposals: []ProjectAIProposalDraft{{Kind: ProposalKindItemCreate, Title: new(outsiderSecret)}},
+	})
+	must(err)
+	_, err = m.CreateItemTemplate(ctx, 2, ItemTemplateInput{Name: outsiderSecret})
+	must(err)
+	_, err = m.CreateRoadmapNode(ctx, 2, RoadmapNodeInput{Title: outsiderSecret})
+	must(err)
+
+	now, end := time.Now().UTC(), "2027-01-10"
+	m.ensureCoverage()
+	m.ensurePerf()
+	m.ensureRecurring()
+	m.ensureSprints()
+	m.coverageRecords[id] = CoverageRecord{ID: id, ProjectID: 2, Note: outsiderSecret, CreatedByUserID: 1, CreatedAt: now}
+	m.perfRecords[id] = PerfRecord{ID: id, ProjectID: 2, Label: outsiderSecret, CreatedByUserID: 1, CreatedAt: now}
+	m.codeLineRecords = map[int64]CodeLineRecord{id: {ID: id, ProjectID: 2, Note: outsiderSecret, CreatedByUserID: 1, CreatedAt: now}}
+	m.recurringRules[id] = RecurringRule{ID: id, ProjectID: 2, Name: outsiderSecret, Title: "t", Cron: "0 9 * * 1", Timezone: "UTC", ColumnID: 1, IntervalWeeks: 1, CreatedAt: now}
+	m.sprints[id] = Sprint{ID: id, ProjectID: 2, Name: outsiderSecret, StartDate: "2027-01-04", EndDate: &end, Status: SprintStatusPlanned, CreatedAt: now, UpdatedAt: now}
+	active := m.sprints[id]
+	active.ID, active.ProjectID, active.Status = outsiderActiveSprint, 4, SprintStatusActive
+	m.sprints[active.ID] = active
+	m.sprintWeeklyRules = map[int64]SprintWeeklyRule{id: {ID: id, ProjectID: 2, Name: outsiderSecret, Enabled: true}}
+}
+
+func outsiderOptions(blobs BlobStorage) []Option {
+	chat := &fakeProjectChatter{fn: func(context.Context, string, []ChatTurn, ToolRunner) (string, int64, int64, error) {
+		return "a", 1, 1, nil
+	}}
+	titles := roundTripFunc(func(*http.Request) (*http.Response, error) {
+		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"title":"` + outsiderSecret + `"}`))}, nil
+	})
+	return []Option{
+		WithBlobStorage(blobs), WithAIChat(chat),
+		WithItemFormatter(&fakeFormatter{fn: ok("t", "d")}),
+		WithPRTitleResolver(NewPRTitleResolver(titles)),
+	}
+}
````

- [ ] **Step 2: 失敗を確かめる**

Run: `cd backend && KANBAN_TEST_DSN=<テスト用 DB> go test ./internal/kanban/ -run 'Outsider|ProjectMembers|Etag|ETag'`
Expected: `projectAccess` などが無くてビルドに失敗する。

- [ ] **Step 3: 実装する**

````diff
diff --git a/backend/internal/kanban/ai_project_chat_image_handler.go b/backend/internal/kanban/ai_project_chat_image_handler.go
index aaf7cb0a..c0340c17 100644
--- a/backend/internal/kanban/ai_project_chat_image_handler.go
+++ b/backend/internal/kanban/ai_project_chat_image_handler.go
@@ -170,3 +170,4 @@ func projectAIChatImageETag(meta ProjectAIChatImageMeta) string {
 func (h handler) purgeExpiredPendingAIChatImages(w http.ResponseWriter, r *http.Request) {
-	if !h.requireJobRunnerAuth(w, r) {
+	ctx, ok := h.requireJobRunnerAuth(w, r)
+	if !ok {
 		return
@@ -174,3 +175,3 @@ func (h handler) purgeExpiredPendingAIChatImages(w http.ResponseWriter, r *http.
 	cutoff := h.now().UTC().Add(-projectAIChatImagePendingTTL)
-	n, err := h.repo.PurgeExpiredPendingProjectAIChatImages(r.Context(), cutoff)
+	n, err := h.repo.PurgeExpiredPendingProjectAIChatImages(ctx, cutoff)
 	if err != nil {
diff --git a/backend/internal/kanban/ai_project_search.go b/backend/internal/kanban/ai_project_search.go
index 2f11838b..291e94f0 100644
--- a/backend/internal/kanban/ai_project_search.go
+++ b/backend/internal/kanban/ai_project_search.go
@@ -45,6 +45,7 @@ type ItemSearch struct {
 // ItemSearchViewer is the logged-in, enabled user a search is for (the project chat has no
-// anonymous callers). The zero value is a member who created nothing and is on no allowlist.
+// anonymous callers). The zero value may view nothing.
 type ItemSearchViewer struct {
-	UserID int64
-	Admin  bool
+	UserID   int64
+	Admin    bool
+	Projects projectAccess
 }
@@ -56,3 +57,3 @@ func itemSearchViewer(user *User) ItemSearchViewer {
 	}
-	return ItemSearchViewer{UserID: user.ID, Admin: user.Role == RoleAdmin}
+	return ItemSearchViewer{UserID: user.ID, Admin: user.Role == RoleAdmin, Projects: user.projects()}
 }
@@ -64,2 +65,3 @@ func itemSearchViewer(user *User) ItemSearchViewer {
 //   - any other stored value: nobody.
+//   - whatever the value: only items of the projects the viewer may use.
 //
@@ -72,8 +74,16 @@ func itemSearchViewSQL(v ItemSearchViewer) (string, []any) {
 	)
+	project, args := "", []any(nil)
+	if !v.Projects.all {
+		ids := v.Projects.sortedIDs()
+		if len(ids) == 0 {
+			return "FALSE", nil
+		}
+		project, args = "c.project_id IN ("+placeholders(len(ids))+") AND ", int64Args(ids)
+	}
 	if v.Admin {
-		return "(" + everyone + " OR " + restricted + ")", nil
+		return "(" + project + "(" + everyone + " OR " + restricted + "))", args
 	}
-	return "(" + everyone + " OR (" + restricted + " AND (c.created_by_user_id=?" +
+	return "(" + project + "(" + everyone + " OR (" + restricted + " AND (c.created_by_user_id=?" +
 		" OR EXISTS (SELECT 1 FROM item_acl_entries e WHERE e.item_id=c.id AND e.user_id=?" +
-		" AND e.capability COLLATE utf8mb4_0900_bin IN ('" + ACLCapabilityView + "','" + ACLCapabilityEdit + "')))))", []any{v.UserID, v.UserID}
+		" AND e.capability COLLATE utf8mb4_0900_bin IN ('" + ACLCapabilityView + "','" + ACLCapabilityEdit + "'))))))", append(args, v.UserID, v.UserID)
 }
diff --git a/backend/internal/kanban/api_key.go b/backend/internal/kanban/api_key.go
index 1e270a95..d5cdd79e 100644
--- a/backend/internal/kanban/api_key.go
+++ b/backend/internal/kanban/api_key.go
@@ -121,2 +121,5 @@ func (r MySQLRepository) CreateProjectAPIKey(ctx context.Context, userID, projec
 	}
+	if !projectAccessFrom(ctx).allows(projectID) {
+		return APIKeyCreated{}, ErrNotFound
+	}
 	return r.createAPIKey(ctx, userID, projectID, name)
@@ -235,2 +238,8 @@ SELECT `+userSelectColsAliased("u")+`,
 	}
+	if u, err = r.withMemberProjects(ctx, u); err != nil {
+		return User{}, APIKey{}, err
+	}
+	if k.ProjectID != 0 && !u.canAccessProject(k.ProjectID) {
+		return User{}, APIKey{}, ErrUnauthorized
+	}
 	return u, k, nil
diff --git a/backend/internal/kanban/archive.go b/backend/internal/kanban/archive.go
index 75d02367..4fa2b22c 100644
--- a/backend/internal/kanban/archive.go
+++ b/backend/internal/kanban/archive.go
@@ -46,7 +46,7 @@ func (r MySQLRepository) ListArchivedItems(ctx context.Context, projectID int64,
 	}
-	var exists int
-	if err := r.DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM projects WHERE id=?", projectID).Scan(&exists); err != nil {
+	exists, err := r.ProjectExists(ctx, projectID)
+	if err != nil {
 		return nil, 0, err
 	}
-	if exists == 0 {
+	if !exists {
 		return nil, 0, ErrProject
diff --git a/backend/internal/kanban/archive_handler.go b/backend/internal/kanban/archive_handler.go
index 949f6a95..76aa7437 100644
--- a/backend/internal/kanban/archive_handler.go
+++ b/backend/internal/kanban/archive_handler.go
@@ -83,2 +83,6 @@ func (h handler) listArchivedItems(w http.ResponseWriter, r *http.Request) {
 	}
+	if projectID == 0 { // the viewer may use no project
+		reply(w, http.StatusOK, map[string]any{"items": []Item{}, "nextBefore": 0})
+		return
+	}
 	items, nextBefore, err := repo.ListArchivedItems(r.Context(), projectID, limit, before)
@@ -140,3 +144,4 @@ func (h handler) restoreArchivedItem(w http.ResponseWriter, r *http.Request) {
 func (h handler) autoArchive(w http.ResponseWriter, r *http.Request) {
-	if !h.requireJobRunnerAuth(w, r) {
+	ctx, authorized := h.requireJobRunnerAuth(w, r)
+	if !authorized {
 		return
@@ -147,3 +152,3 @@ func (h handler) autoArchive(w http.ResponseWriter, r *http.Request) {
 	}
-	count, err := repo.ArchiveDoneItems(r.Context())
+	count, err := repo.ArchiveDoneItems(ctx)
 	if err != nil {
diff --git a/backend/internal/kanban/auth_middleware.go b/backend/internal/kanban/auth_middleware.go
index a5cc7d6f..f58fc311 100644
--- a/backend/internal/kanban/auth_middleware.go
+++ b/backend/internal/kanban/auth_middleware.go
@@ -19,4 +19,5 @@ func CurrentUser(ctx context.Context) (User, bool) {
 
+// withUser makes u the caller of ctx, limited to the projects of u.
 func withUser(ctx context.Context, u User) context.Context {
-	return context.WithValue(ctx, currentUserKey, u)
+	return withProjectAccess(context.WithValue(ctx, currentUserKey, u), u.projects())
 }
diff --git a/backend/internal/kanban/backlog.go b/backend/internal/kanban/backlog.go
index b816d996..e5dd463e 100644
--- a/backend/internal/kanban/backlog.go
+++ b/backend/internal/kanban/backlog.go
@@ -63,3 +63,3 @@ func (r MySQLRepository) BacklogOrder(ctx context.Context) ([]Item, error) {
 	for rows.Next() {
-		var it Item
+		it := Item{ProjectID: active}
 		var creator sql.NullInt64
diff --git a/backend/internal/kanban/card_position.go b/backend/internal/kanban/card_position.go
index e9ad2e42..ee63832f 100644
--- a/backend/internal/kanban/card_position.go
+++ b/backend/internal/kanban/card_position.go
@@ -137,3 +137,4 @@ func reassignPositionsByOffsetY(ctx context.Context, tx *sql.Tx) error {
 	}
-	projects, err := listProjects(ctx, tx)
+	// The layout is shared, so also the projects the caller cannot see.
+	projects, err := listAllProjects(ctx, tx)
 	if err != nil {
diff --git a/backend/internal/kanban/etag_memo.go b/backend/internal/kanban/etag_memo.go
index c27e6a7a..582f8143 100644
--- a/backend/internal/kanban/etag_memo.go
+++ b/backend/internal/kanban/etag_memo.go
@@ -16,3 +16,3 @@ const (
 
-// memoKey identifies one answer: the same viewer asking the same URL.
+// memoKey identifies one answer: the same viewer, with the same projects, asking the same URL.
 // The raw query is used as is, so a parameter that starts to change the answer later
@@ -21,2 +21,3 @@ type memoKey struct {
 	viewerID int64
+	projects string // projectAccess.key
 	path     string
diff --git a/backend/internal/kanban/etag_revision_reply.go b/backend/internal/kanban/etag_revision_reply.go
index 35486c64..2f74e786 100644
--- a/backend/internal/kanban/etag_revision_reply.go
+++ b/backend/internal/kanban/etag_revision_reply.go
@@ -30,3 +30,4 @@ func (t *revisionTicket) remember(etag string) {
 // only holds answers this viewer was allowed to see, and any change to access (ACL,
-// deletion, user role or state) is a write that moves the revision.
+// deletion, user role or state) is a write that moves the revision. Project membership is read
+// before the revision, so it is part of the key.
 func (h handler) tryRevisionNotModified(w http.ResponseWriter, r *http.Request) (ticket *revisionTicket, done bool) {
@@ -45,3 +46,3 @@ func (h handler) tryRevisionNotModified(w http.ResponseWriter, r *http.Request)
 	}
-	key := memoKey{viewerID: user.ID, path: r.URL.Path, rawQuery: r.URL.RawQuery}
+	key := memoKey{viewerID: user.ID, projects: user.projects().key(), path: r.URL.Path, rawQuery: r.URL.RawQuery}
 	if etag, hit := h.etagMemo.matches(key, rev, r.Header.Get("If-None-Match")); hit {
diff --git a/backend/internal/kanban/handler.go b/backend/internal/kanban/handler.go
index 15e358d7..197aca15 100644
--- a/backend/internal/kanban/handler.go
+++ b/backend/internal/kanban/handler.go
@@ -26,3 +26,5 @@ type handler struct {
 	rateLimiter         AIRateLimiter
-	loginAttempts       LoginAttemptLimiter
+	// memberAdds limits how often a user may add a project member: each try tells whether a login name exists.
+	memberAdds    *slidingLimiter
+	loginAttempts LoginAttemptLimiter
 	// apiKeyAttempts limits API-key failures (same thresholds, separate counters).
@@ -256,2 +258,3 @@ func NewHandler(repo Repository, opts ...Option) http.Handler {
 		loginAttempts: NewMemoryLoginAttemptLimiter(),
+		memberAdds:    newSlidingLimiter(memberAddsPerHour, time.Hour),
 
@@ -279,3 +282,3 @@ func NewHandler(repo Repository, opts ...Option) http.Handler {
 		w.Header().Set("Cache-Control", "no-store")
-		secured.ServeHTTP(w, r)
+		secured.ServeHTTP(w, r.WithContext(withProjectAccess(r.Context(), projectAccess{})))
 	})
@@ -312,2 +315,3 @@ func registerAllRoutes(mux routeRegistrar, h handler) {
 	registerProjectRoutes(mux, h)
+	registerProjectMemberRoutes(mux, h)
 	registerSprintRoutes(mux, h)
@@ -813,3 +817,3 @@ func (h handler) createItem(w http.ResponseWriter, r *http.Request) {
 	}
-	var valid bool
+	var valid, ok bool
 	in.PRURLs, valid = normalizePRURLs(in.PRURLs)
@@ -849,3 +853,3 @@ func (h handler) createItem(w http.ResponseWriter, r *http.Request) {
 	}
-	if !h.requireEditOnRelatedPeerDiff(w, r, nil, in.RelatedItems) {
+	if in.RelatedItems, ok = h.relatedItemsToSave(w, r, nil, in.RelatedItems); !ok {
 		return
@@ -900,4 +904,8 @@ func (h handler) updateItem(w http.ResponseWriter, r *http.Request) {
 	// The peer check needs the store, so it runs here, before any message about a later field.
-	if p.RelatedItems != nil && !h.requireEditOnRelatedPeerDiff(w, r, existing.RelatedItems, *p.RelatedItems) {
-		return
+	if p.RelatedItems != nil {
+		related, ok := h.relatedItemsToSave(w, r, existing.RelatedItems, *p.RelatedItems)
+		if !ok {
+			return
+		}
+		p.RelatedItems = &related
 	}
diff --git a/backend/internal/kanban/item_acl.go b/backend/internal/kanban/item_acl.go
index 6c7a4df1..45cc3c0e 100644
--- a/backend/internal/kanban/item_acl.go
+++ b/backend/internal/kanban/item_acl.go
@@ -28,2 +28,3 @@ type ItemACL struct {
 type ItemACLState struct {
+	ProjectID         int64 // 0 (not read) refuses everyone
 	ViewAccess        string
@@ -88,5 +89,11 @@ func isCreator(state ItemACLState, userID int64) bool {
 
+// inProject reports whether user may use the project of the item. Every rule below starts with it:
+// item access, "public" included, only narrows what the members of the project may do.
+func inProject(state ItemACLState, user *User) bool {
+	return user != nil && !user.Disabled && user.canAccessProject(state.ProjectID)
+}
+
 // CanManage: admin or creator. Anonymous never.
 func CanManage(state ItemACLState, user *User) bool {
-	if user == nil || user.Disabled {
+	if !inProject(state, user) {
 		return false
@@ -101,2 +108,5 @@ func CanManage(state ItemACLState, user *User) bool {
 func CanView(state ItemACLState, user *User) bool {
+	if !inProject(state, user) {
+		return false
+	}
 	view := NormalizeViewAccess(state.ViewAccess)
@@ -106,10 +116,5 @@ func CanView(state ItemACLState, user *User) bool {
 	switch view {
-	case ViewAccessPublic:
+	case ViewAccessPublic, ViewAccessOpen:
 		return true
-	case ViewAccessOpen:
-		return user != nil && !user.Disabled
 	case ViewAccessRestricted:
-		if user == nil || user.Disabled {
-			return false
-		}
 		if user.Role == RoleAdmin || isCreator(state, user.ID) {
@@ -125,5 +130,2 @@ func CanView(state ItemACLState, user *User) bool {
 func CanEdit(state ItemACLState, user *User) bool {
-	if user == nil || user.Disabled {
-		return false
-	}
 	edit := NormalizeEditAccess(state.EditAccess)
@@ -150,2 +152,3 @@ func aclStateFromItem(it Item) ItemACLState {
 	st := ItemACLState{
+		ProjectID:       it.ProjectID,
 		ViewAccess:      it.ViewAccess,
diff --git a/backend/internal/kanban/item_acl_handler.go b/backend/internal/kanban/item_acl_handler.go
index 821a00ae..b59a0378 100644
--- a/backend/internal/kanban/item_acl_handler.go
+++ b/backend/internal/kanban/item_acl_handler.go
@@ -4,3 +4,3 @@ import (
 	"context"
-	"errors"
+	"maps"
 	"net/http"
@@ -77,2 +77,11 @@ func applyViewerACLFlags(item *Item, st ItemACLState, user *User) {
 
+// hiddenByProject answers 404, as for an unknown id, when user may not use the project of item.
+func hiddenByProject(w http.ResponseWriter, item Item, user *User) bool {
+	if user == nil || user.canAccessProject(item.ProjectID) {
+		return false
+	}
+	fail(w, ErrNotFound)
+	return true
+}
+
 func (h handler) requireView(w http.ResponseWriter, r *http.Request, item Item) (ItemACLState, *User, bool) {
@@ -82,5 +91,5 @@ func (h handler) requireView(w http.ResponseWriter, r *http.Request, item Item)
 	}
-	var userPtr *User
-	if u, ok := CurrentUser(r.Context()); ok {
-		userPtr = &u
+	userPtr := requestUserPtr(r)
+	if hiddenByProject(w, item, userPtr) {
+		return ItemACLState{}, userPtr, false
 	}
@@ -144,2 +153,6 @@ func (h handler) requireActiveEdit(w http.ResponseWriter, r *http.Request, item
 func (h handler) requireManage(w http.ResponseWriter, r *http.Request, item Item) (*User, bool) {
+	user, ok := requireUser(w, r)
+	if !ok || hiddenByProject(w, item, &user) {
+		return nil, false
+	}
 	st, err := h.loadItemACLState(r.Context(), item)
@@ -149,6 +162,2 @@ func (h handler) requireManage(w http.ResponseWriter, r *http.Request, item Item
 	}
-	user, ok := requireUser(w, r)
-	if !ok {
-		return nil, false
-	}
 	if !CanManage(st, &user) {
@@ -218,3 +227,10 @@ func collectRelatedPeerKeys(items []Item) []RelatedPeerKey {
 
+// loadRelatedPeersForView loads the living peers with what CanView takes.
 func (h handler) loadRelatedPeersForView(ctx context.Context, keys []RelatedPeerKey) (map[RelatedPeerKey]Item, error) {
+	peers, err := h.loadRelatedPeersWithTrash(ctx, keys)
+	maps.DeleteFunc(peers, func(_ RelatedPeerKey, peer Item) bool { return peer.DeletedAt != nil })
+	return peers, err
+}
+
+func (h handler) loadRelatedPeersWithTrash(ctx context.Context, keys []RelatedPeerKey) (map[RelatedPeerKey]Item, error) {
 	peers, err := h.repo.ListRelatedPeersForView(ctx, keys)
@@ -269,2 +285,6 @@ func visibleRelatedItems(rels []RelatedItem, peers map[RelatedPeerKey]Item, user
 func (h handler) filterRelatedItemsForViewerBatch(ctx context.Context, items []Item, user *User) error {
+	return filterRelatedItemsByPeers(ctx, items, user, h.loadRelatedPeersForView)
+}
+
+func filterRelatedItemsByPeers(ctx context.Context, items []Item, user *User, load func(context.Context, []RelatedPeerKey) (map[RelatedPeerKey]Item, error)) error {
 	keys := collectRelatedPeerKeys(items)
@@ -273,3 +293,3 @@ func (h handler) filterRelatedItemsForViewerBatch(ctx context.Context, items []I
 	}
-	peers, err := h.loadRelatedPeersForView(ctx, keys)
+	peers, err := load(ctx, keys)
 	if err != nil {
@@ -286,37 +306,2 @@ func (h handler) filterRelatedItemsForViewerBatch(ctx context.Context, items []I
 
-// requireEditOnRelatedPeerDiff rejects the request when any added or removed
-// item-kind peer is not editable. Always uses msgEditForbidden (not requireEdit).
-func (h handler) requireEditOnRelatedPeerDiff(w http.ResponseWriter, r *http.Request, before, after []RelatedItem) bool {
-	pid := scopedProjectID(r.Context())
-	if !relatedWithinScope(pid, before) || !relatedWithinScope(pid, after) {
-		reply(w, 403, map[string]string{"message": msgEditForbidden})
-		return false
-	}
-	userPtr := requestUserPtr(r)
-	if userPtr == nil {
-		reply(w, 401, map[string]string{"message": msgLoginRequired})
-		return false
-	}
-	for _, rel := range relatedItemPeersDiff(before, after) {
-		peer, err := h.repo.GetItemByNumber(r.Context(), rel.Number, rel.ProjectID)
-		if err != nil {
-			if errors.Is(err, ErrNotFound) {
-				continue
-			}
-			fail(w, err)
-			return false
-		}
-		st, err := h.loadItemACLState(r.Context(), peer)
-		if err != nil {
-			fail(w, err)
-			return false
-		}
-		if !CanEdit(st, userPtr) {
-			reply(w, 403, map[string]string{"message": msgEditForbidden})
-			return false
-		}
-	}
-	return true
-}
-
 type itemACLPatch struct {
@@ -353,3 +338,8 @@ func (h handler) patchItemACL(w http.ResponseWriter, r *http.Request) {
 	all := append(append([]int64{}, in.ViewUserIDs...), in.EditUserIDs...)
-	if err := ensureUsersExist(r.Context(), h.repo, dedupeIDs(all)); err != nil {
+	allowed, err := h.aclCandidates(r.Context(), item, manager)
+	if err != nil {
+		fail(w, err)
+		return
+	}
+	if slices.ContainsFunc(all, func(id int64) bool { _, ok := allowed[id]; return !ok }) {
 		reply(w, 400, map[string]string{"message": msgACLInvalid})
@@ -381,2 +371,23 @@ func (h handler) patchItemACL(w http.ResponseWriter, r *http.Request) {
 
+// aclCandidates are the users manager may name in the access lists of item: those manager can see,
+// and those already on the lists, whom manager may no longer see but must be able to leave there.
+func (h handler) aclCandidates(ctx context.Context, item Item, manager *User) (map[int64]struct{}, error) {
+	users, err := h.visibleUsers(ctx, *manager)
+	if err != nil {
+		return nil, err
+	}
+	entries, err := h.repo.ListACLEntriesForItems(ctx, []int64{item.ID})
+	if err != nil {
+		return nil, err
+	}
+	ids := make(map[int64]struct{}, len(users))
+	for _, u := range users {
+		ids[u.ID] = struct{}{}
+	}
+	for _, id := range slices.Concat(entries[item.ID].ViewUserIDs, entries[item.ID].EditUserIDs) {
+		ids[id] = struct{}{}
+	}
+	return ids, nil
+}
+
 // mergeHiddenIntoOrder keeps !CanView cards in their old slots while applying the visible reorder.
diff --git a/backend/internal/kanban/item_acl_store.go b/backend/internal/kanban/item_acl_store.go
index 39fa7724..db0b3a57 100644
--- a/backend/internal/kanban/item_acl_store.go
+++ b/backend/internal/kanban/item_acl_store.go
@@ -5,3 +5,2 @@ import (
 	"database/sql"
-	"fmt"
 	"maps"
@@ -115,3 +114,3 @@ func (r MySQLRepository) ListItemACLByIDs(ctx context.Context, ids []int64) (map
 		chunk := ids[start:end]
-		q := `SELECT id, view_access, edit_access, created_by_user_id
+		q := `SELECT id, project_id, view_access, edit_access, created_by_user_id
 FROM items WHERE deleted_at IS NULL AND id IN (` + placeholders(len(chunk)) + `)`
@@ -124,3 +123,3 @@ FROM items WHERE deleted_at IS NULL AND id IN (` + placeholders(len(chunk)) + `)
 			var created sql.NullInt64
-			if err := rows.Scan(&it.ID, &it.ViewAccess, &it.EditAccess, &created); err != nil {
+			if err := rows.Scan(&it.ID, &it.ProjectID, &it.ViewAccess, &it.EditAccess, &created); err != nil {
 				rows.Close()
@@ -165,5 +164,5 @@ func (r MySQLRepository) ListRelatedPeersForView(ctx context.Context, keys []Rel
 		}
-		q := `SELECT c.id, n.item_number, n.project_id, c.view_access, c.edit_access, c.created_by_user_id, c.title
+		q := `SELECT c.id, n.item_number, n.project_id, c.view_access, c.edit_access, c.created_by_user_id, c.title, c.deleted_at
 FROM items c JOIN item_numbers n ON n.item_id=c.id
-WHERE c.deleted_at IS NULL AND (n.project_id, n.item_number) IN (` + strings.Join(placeholders, ",") + `)`
+WHERE (n.project_id, n.item_number) IN (` + strings.Join(placeholders, ",") + `)`
 		rows, err := r.DB.QueryContext(ctx, q, args...)
@@ -175,3 +174,3 @@ WHERE c.deleted_at IS NULL AND (n.project_id, n.item_number) IN (` + strings.Joi
 			var created sql.NullInt64
-			if err := rows.Scan(&it.ID, &it.Number, &it.ProjectID, &it.ViewAccess, &it.EditAccess, &created, &it.Title); err != nil {
+			if err := rows.Scan(&it.ID, &it.Number, &it.ProjectID, &it.ViewAccess, &it.EditAccess, &created, &it.Title, &it.DeletedAt); err != nil {
 				rows.Close()
@@ -313,10 +312 @@ func filterVisibleItems(items []Item, user *User) []Item {
 }
-
-func ensureUsersExist(ctx context.Context, r Repository, ids []int64) error {
-	for _, id := range ids {
-		if _, err := r.GetUser(ctx, id); err != nil {
-			return fmt.Errorf("%w: user %d", ErrInvalidACL, id)
-		}
-	}
-	return nil
-}
diff --git a/backend/internal/kanban/model.go b/backend/internal/kanban/model.go
index 12874ca2..73d5d667 100644
--- a/backend/internal/kanban/model.go
+++ b/backend/internal/kanban/model.go
@@ -54,10 +54,14 @@ type Column struct {
 type Project struct {
-	ID             int64     `json:"id"`
-	Name           string    `json:"name"`
-	Position       int       `json:"position"`
-	RoadmapView    string    `json:"roadmapView"`
-	RoadmapEdit    string    `json:"roadmapEdit"`
-	RepositoryURL  *string   `json:"repositoryUrl"` // nil → JSON null（omitempty 禁止）
-	CreatedAt      time.Time `json:"createdAt"`
-	UpdatedAt      time.Time `json:"updatedAt"`
+	ID            int64     `json:"id"`
+	Name          string    `json:"name"`
+	Position      int       `json:"position"`
+	RoadmapView   string    `json:"roadmapView"`
+	RoadmapEdit   string    `json:"roadmapEdit"`
+	RepositoryURL *string   `json:"repositoryUrl"` // nil → JSON null（omitempty 禁止）
+	CreatedAt     time.Time `json:"createdAt"`
+	UpdatedAt     time.Time `json:"updatedAt"`
+	// CanManage is filled for the caller by projectFor: who may change the members and delete it.
+	CanManage bool `json:"canManage"`
+	// CreatedByUserID is nil for a project from before creators were recorded.
+	CreatedByUserID *int64 `json:"-"`
 }
@@ -208,5 +212,6 @@ type SprintItem struct {
 	ColumnID int64  `json:"columnId"`
-	// What deciding who may see the member takes. Read together with the member (sprintMemberColumns)
-	// and never serialised; build a SprintItem anywhere else and these are empty, which reads as
-	// "no restriction" — so do not.
+	// What deciding who may see the member takes, never serialised. Use only a SprintItem read with
+	// sprintMemberColumns: without ProjectID nobody may see it, and without the others it reads as
+	// "no restriction".
+	ProjectID       int64  `json:"-"`
 	ViewAccess      string `json:"-"`
@@ -271,2 +276,13 @@ type Repository interface {
 	DeleteProject(context.Context, int64) error
+	// ListProjectMembers lists the members by id. The caller must have checked access to the project.
+	ListProjectMembers(ctx context.Context, projectID int64) ([]User, error)
+	// AddProjectMember: ErrNotFound when the project or the user is gone. added is false when the
+	// user already was a member.
+	// The caller must have checked that the actor may manage the project.
+	AddProjectMember(ctx context.Context, projectID, userID int64) (added bool, err error)
+	// RemoveProjectMember: ErrNotFound when userID is not a member. The caller must have checked that
+	// the actor may manage the project or is the member leaving it.
+	RemoveProjectMember(ctx context.Context, projectID, userID int64) error
+	// ListCoMembers lists the users who share a project with userID, without userID, by id.
+	ListCoMembers(ctx context.Context, userID int64) ([]User, error)
 	ReorderProjects(context.Context, []int64) ([]Project, error)
@@ -464,3 +480,3 @@ type Repository interface {
 	// (project, number).
-	// Missing and deleted peers are absent. Chunked; does not load description or nested relations.
+	// Missing peers are absent, trashed ones have DeletedAt. Chunked; does not load description or nested relations.
 	ListRelatedPeersForView(context.Context, []RelatedPeerKey) (map[RelatedPeerKey]Item, error)
diff --git a/backend/internal/kanban/project.go b/backend/internal/kanban/project.go
index 71eeaab7..64476dd1 100644
--- a/backend/internal/kanban/project.go
+++ b/backend/internal/kanban/project.go
@@ -104,3 +104,3 @@ type settingsQuery interface {
 
-const projectSelectCols = `id, name, position, roadmap_view, roadmap_edit, repository_url, created_at, updated_at`
+const projectSelectCols = `id, name, position, roadmap_view, roadmap_edit, repository_url, created_at, updated_at, created_by_user_id`
 const projectPatchSelectCols = `id, name, position, roadmap_view, roadmap_edit, draw_my_map_embed_url, repository_url, created_at, updated_at`
@@ -111,5 +111,7 @@ func scanProjectRow(scan func(dest ...any) error) (Project, error) {
 	var repo sql.NullString
-	if err := scan(&p.ID, &p.Name, &p.Position, &view, &edit, &repo, &p.CreatedAt, &p.UpdatedAt); err != nil {
+	var creator sql.NullInt64
+	if err := scan(&p.ID, &p.Name, &p.Position, &view, &edit, &repo, &p.CreatedAt, &p.UpdatedAt, &creator); err != nil {
 		return Project{}, err
 	}
+	p.CreatedByUserID = nullInt64Ptr(creator)
 	p.RoadmapView = roadmapViewDefault(view)
@@ -135,4 +137,16 @@ func scanProjectPatchRow(scan func(dest ...any) error) (Project, sql.NullString,
 
+// listProjects returns the projects the caller of ctx may use.
 func listProjects(ctx context.Context, q interface {
 	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
+}) ([]Project, error) {
+	projects, err := listAllProjects(ctx, q)
+	if err != nil {
+		return nil, err
+	}
+	return projectAccessFrom(ctx).filter(projects), nil
+}
+
+// listAllProjects ignores who is asking. Callers must not return the result to the caller of ctx.
+func listAllProjects(ctx context.Context, q interface {
+	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
 }) ([]Project, error) {
@@ -184,2 +198,5 @@ func (r MySQLRepository) GetProject(ctx context.Context, id int64) (Project, err
 func (r MySQLRepository) GetProjectDrawMyMapEmbedURL(ctx context.Context, id int64) (*string, error) {
+	if !projectAccessFrom(ctx).allows(id) {
+		return nil, ErrNotFound
+	}
 	var raw sql.NullString
@@ -193,2 +210,5 @@ func (r MySQLRepository) GetProjectDrawMyMapEmbedURL(ctx context.Context, id int
 func (r MySQLRepository) PatchProject(ctx context.Context, id int64, patch ProjectPatch) (Project, error) {
+	if !projectAccessFrom(ctx).allows(id) {
+		return Project{}, ErrNotFound
+	}
 	if patch.Empty() {
@@ -260,5 +280,5 @@ func (r MySQLRepository) PatchProject(ctx context.Context, id int64, patch Proje
 
-// ProjectExists reports whether a project row exists (single SELECT 1).
+// ProjectExists reports whether the caller of ctx may use a project with this id (single SELECT 1).
 func (r MySQLRepository) ProjectExists(ctx context.Context, id int64) (bool, error) {
-	if id <= 0 {
+	if !projectAccessFrom(ctx).allows(id) {
 		return false, nil
@@ -328,3 +348,4 @@ func (r MySQLRepository) CreateProject(ctx context.Context, name string) (Projec
 	}
-	p, err := loadProject(ctx, tx, id)
+	// The access of ctx was read before this project existed.
+	p, err := loadAnyProject(ctx, tx, id)
 	if err != nil {
@@ -343,2 +364,5 @@ func (r MySQLRepository) UpdateProject(ctx context.Context, id int64, name strin
 func (r MySQLRepository) DeleteProject(ctx context.Context, id int64) error {
+	if !projectAccessFrom(ctx).allows(id) {
+		return ErrNotFound
+	}
 	tx, err := r.DB.BeginTx(ctx, nil)
@@ -420,2 +444,12 @@ func loadProject(ctx context.Context, q interface {
 	QueryRowContext(context.Context, string, ...any) *sql.Row
+}, id int64) (Project, error) {
+	if !projectAccessFrom(ctx).allows(id) {
+		return Project{}, ErrNotFound
+	}
+	return loadAnyProject(ctx, q, id)
+}
+
+// loadAnyProject ignores who is asking.
+func loadAnyProject(ctx context.Context, q interface {
+	QueryRowContext(context.Context, string, ...any) *sql.Row
 }, id int64) (Project, error) {
diff --git a/backend/internal/kanban/project_handler.go b/backend/internal/kanban/project_handler.go
index 9e48f24c..e6a0ba07 100644
--- a/backend/internal/kanban/project_handler.go
+++ b/backend/internal/kanban/project_handler.go
@@ -24,5 +24,16 @@ func (h handler) listProjects(w http.ResponseWriter, r *http.Request) {
 	}
-	reply(w, 200, map[string][]Project{"projects": projects})
+	reply(w, 200, map[string][]Project{"projects": projectsFor(r, projects)})
 }
 
+// projectsFor fills CanManage for the caller of r.
+func projectsFor(r *http.Request, projects []Project) []Project {
+	user, ok := CurrentUser(r.Context())
+	for i := range projects {
+		projects[i].CanManage = ok && user.canManageProject(projects[i])
+	}
+	return projects
+}
+
+func projectFor(r *http.Request, p Project) Project { return projectsFor(r, []Project{p})[0] }
+
 func (h handler) createProject(w http.ResponseWriter, r *http.Request) {
@@ -40,3 +51,3 @@ func (h handler) createProject(w http.ResponseWriter, r *http.Request) {
 	}
-	reply(w, 201, p)
+	reply(w, 201, projectFor(r, p))
 }
@@ -85,3 +96,3 @@ func (h handler) updateProject(w http.ResponseWriter, r *http.Request) {
 	}
-	reply(w, 200, p)
+	reply(w, 200, projectFor(r, p))
 }
@@ -93,2 +104,5 @@ func (h handler) deleteProject(w http.ResponseWriter, r *http.Request) {
 	}
+	if _, _, ok := h.requireProjectManager(w, r, n, "プロジェクトを削除できるのは、作成者と管理者だけです。"); !ok {
+		return
+	}
 	if err := h.repo.DeleteProject(r.Context(), n); err != nil {
@@ -119,3 +133,3 @@ func (h handler) reorderProjects(w http.ResponseWriter, r *http.Request) {
 	}
-	reply(w, 200, map[string][]Project{"projects": projects})
+	reply(w, 200, map[string][]Project{"projects": projectsFor(r, projects)})
 }
diff --git a/backend/internal/kanban/project_members_migrate.go b/backend/internal/kanban/project_members_migrate.go
index 5995d1d0..85759d02 100644
--- a/backend/internal/kanban/project_members_migrate.go
+++ b/backend/internal/kanban/project_members_migrate.go
@@ -25,3 +25,3 @@ const projectMembersMigrateLock = "scrumboard_project_members_migrate"
 // together from both adding the column. The lock belongs to its connection: it is taken and
-// released on conn, while the DDL runs on the pool.
+// released on conn, while the DDL runs on the pool. It also fills project_members the first time.
 func (r MySQLRepository) InitializeProjectMembers(ctx context.Context) error {
@@ -55,3 +55,27 @@ func (r MySQLRepository) InitializeProjectMembers(ctx context.Context) error {
 	}
-	return nil
+	return r.seedProjectMembers(ctx)
+}
+
+const settingKeyProjectMembersSeeded = "project_members_seeded"
+
+// seedProjectMembers makes everyone who exists a member of every project that exists, once: before
+// membership was enforced everyone could use every project. The marker commits together with the
+// rows, so a start that stops halfway does it again, and users who come later are never added.
+func (r MySQLRepository) seedProjectMembers(ctx context.Context) error {
+	tx, err := r.DB.BeginTx(ctx, nil)
+	if err != nil {
+		return fmt.Errorf("seed project_members: %w", err)
+	}
+	defer tx.Rollback()
+	res, err := tx.ExecContext(ctx, `INSERT IGNORE INTO board_settings(setting_key, setting_value) VALUES(?, '1')`, settingKeyProjectMembersSeeded)
+	if err != nil {
+		return fmt.Errorf("mark project_members as seeded: %w", err)
+	}
+	if n, err := res.RowsAffected(); err != nil || n == 0 {
+		return err
+	}
+	if _, err := tx.ExecContext(ctx, `INSERT IGNORE INTO project_members(project_id, user_id) SELECT p.id, u.id FROM projects p CROSS JOIN users u`); err != nil {
+		return fmt.Errorf("seed project_members: %w", err)
+	}
+	return tx.Commit()
 }
diff --git a/backend/internal/kanban/project_order.go b/backend/internal/kanban/project_order.go
index 11805c49..5b3c078b 100644
--- a/backend/internal/kanban/project_order.go
+++ b/backend/internal/kanban/project_order.go
@@ -16,3 +16,6 @@ func (r MySQLRepository) ReorderProjects(ctx context.Context, projectIDs []int64
 	defer tx.Rollback()
-	existing, err := lockProjectRows(ctx, tx)
+	if err := lockProjectRows(ctx, tx); err != nil {
+		return nil, err
+	}
+	existing, err := listAllProjects(ctx, tx)
 	if err != nil {
@@ -20,6 +23,7 @@ func (r MySQLRepository) ReorderProjects(ctx context.Context, projectIDs []int64
 	}
-	if !sameProjectIDSet(existing, projectIDs) {
+	order, ok := mergeProjectOrder(existing, projectIDs, projectAccessFrom(ctx))
+	if !ok {
 		return nil, ErrProjectMismatch
 	}
-	for pos, id := range projectIDs {
+	for pos, id := range order {
 		if _, err := tx.ExecContext(ctx, "UPDATE projects SET position=? WHERE id=?", pos, id); err != nil {
@@ -38,4 +42,5 @@ func (r MySQLRepository) ReorderProjects(ctx context.Context, projectIDs []int64
 
-func lockProjectRows(ctx context.Context, tx *sql.Tx) ([]Project, error) {
-	return queryProjects(ctx, tx, `SELECT `+projectSelectCols+` FROM projects ORDER BY id FOR UPDATE`)
+func lockProjectRows(ctx context.Context, tx *sql.Tx) error {
+	_, err := queryProjects(ctx, tx, `SELECT `+projectSelectCols+` FROM projects ORDER BY id FOR UPDATE`)
+	return err
 }
@@ -47,2 +52,21 @@ func lockProjectRowsForShare(ctx context.Context, tx *sql.Tx) error {
 
+// mergeProjectOrder returns the order of all of existing (given in its current order) after the
+// projects access allows are rearranged as requested. The others keep their places. It reports
+// false unless requested names exactly the projects access allows.
+func mergeProjectOrder(existing []Project, requested []int64, access projectAccess) ([]int64, bool) {
+	if !sameProjectIDSet(access.filter(existing), requested) {
+		return nil, false
+	}
+	order := make([]int64, 0, len(existing))
+	for _, p := range existing {
+		if access.allows(p.ID) {
+			order = append(order, requested[0])
+			requested = requested[1:]
+		} else {
+			order = append(order, p.ID)
+		}
+	}
+	return order, true
+}
+
 func sameProjectIDSet(existing []Project, requested []int64) bool {
diff --git a/backend/internal/kanban/recurring_handler.go b/backend/internal/kanban/recurring_handler.go
index ac6213f9..caeaa21e 100644
--- a/backend/internal/kanban/recurring_handler.go
+++ b/backend/internal/kanban/recurring_handler.go
@@ -344,6 +344,7 @@ func (h handler) deleteRecurringRule(w http.ResponseWriter, r *http.Request) {
 func (h handler) runRecurring(w http.ResponseWriter, r *http.Request) {
-	if !h.requireJobRunnerAuth(w, r) {
+	ctx, ok := h.requireJobRunnerAuth(w, r)
+	if !ok {
 		return
 	}
-	created, skipped, failed, err := h.repo.RunRecurring(r.Context())
+	created, skipped, failed, err := h.repo.RunRecurring(ctx)
 	if err != nil {
diff --git a/backend/internal/kanban/refined_handler.go b/backend/internal/kanban/refined_handler.go
index 56d6692f..e71c1715 100644
--- a/backend/internal/kanban/refined_handler.go
+++ b/backend/internal/kanban/refined_handler.go
@@ -127,6 +127,14 @@ func (h handler) formatItemDraft(w http.ResponseWriter, r *http.Request, create
 	}()
-	// Resolve the column before spending money on the AI call.
+	// Resolve the project and the column before spending money on the AI call.
 	var todo Column
 	if create {
-		var err error
+		project, err := h.repo.ActiveProjectID(r.Context())
+		if err != nil {
+			storageFailed(w, "project")
+			return
+		}
+		if project == 0 {
+			fail(w, ErrProject)
+			return
+		}
 		todo, err = h.repo.GetColumnByName(r.Context(), todoColumnName)
diff --git a/backend/internal/kanban/scheduler_job_auth.go b/backend/internal/kanban/scheduler_job_auth.go
index f4449369..6d9e0b4f 100644
--- a/backend/internal/kanban/scheduler_job_auth.go
+++ b/backend/internal/kanban/scheduler_job_auth.go
@@ -3,2 +3,3 @@ package kanban
 import (
+	"context"
 	"crypto/subtle"
@@ -45,14 +46,16 @@ func (h handler) schedulerTokenOK(r *http.Request) bool {
 // Origin is checked by withOriginGuard; these routes read no body, so decode does not check Content-Type.
-func (h handler) requireJobRunnerAuth(w http.ResponseWriter, r *http.Request) bool {
+// On success it returns the context to work with: a job works on every project.
+func (h handler) requireJobRunnerAuth(w http.ResponseWriter, r *http.Request) (context.Context, bool) {
 	if !requireJSONContentType(w, r) {
-		return false
+		return nil, false
 	}
-	if h.schedulerTokenOK(r) {
-		return true
+	ok := h.schedulerTokenOK(r)
+	if !ok {
+		_, ok = h.jobRunnerAdminFromSession(r)
 	}
-	if _, ok := h.jobRunnerAdminFromSession(r); ok {
-		return true
+	if !ok {
+		reply(w, http.StatusForbidden, map[string]string{"message": msgForbidden})
+		return nil, false
 	}
-	reply(w, http.StatusForbidden, map[string]string{"message": msgForbidden})
-	return false
+	return withProjectAccess(r.Context(), allProjects()), true
 }
diff --git a/backend/internal/kanban/sessions_handler.go b/backend/internal/kanban/sessions_handler.go
index cfa5dcae..74703032 100644
--- a/backend/internal/kanban/sessions_handler.go
+++ b/backend/internal/kanban/sessions_handler.go
@@ -16,6 +16,7 @@ func (h handler) purgeExpiredSessionsBestEffort(ctx context.Context, now time.Ti
 func (h handler) purgeSessions(w http.ResponseWriter, r *http.Request) {
-	if !h.requireJobRunnerAuth(w, r) {
+	ctx, ok := h.requireJobRunnerAuth(w, r)
+	if !ok {
 		return
 	}
-	n, err := h.repo.PurgeExpiredSessions(r.Context(), h.now().UTC())
+	n, err := h.repo.PurgeExpiredSessions(ctx, h.now().UTC())
 	if err != nil {
diff --git a/backend/internal/kanban/sprint.go b/backend/internal/kanban/sprint.go
index 38284071..4bc8cf30 100644
--- a/backend/internal/kanban/sprint.go
+++ b/backend/internal/kanban/sprint.go
@@ -585,3 +585,3 @@ FROM sprints WHERE id=?`, id)
 // row is aliased c, its number n.
-const sprintMemberColumns = "c.id, n.item_number, c.title, c.column_id, c.view_access, c.edit_access, c.created_by_user_id"
+const sprintMemberColumns = "c.id, c.project_id, n.item_number, c.title, c.column_id, c.view_access, c.edit_access, c.created_by_user_id"
 
@@ -591,3 +591,3 @@ func scanSprintItem(rows *sql.Rows) (SprintItem, error) {
 	var createdBy sql.NullInt64
-	if err := rows.Scan(&it.ID, &it.Number, &it.Title, &it.ColumnID, &it.ViewAccess, &it.EditAccess, &createdBy); err != nil {
+	if err := rows.Scan(&it.ID, &it.ProjectID, &it.Number, &it.Title, &it.ColumnID, &it.ViewAccess, &it.EditAccess, &createdBy); err != nil {
 		return SprintItem{}, err
@@ -625,3 +625,3 @@ ORDER BY si.position ASC, c.id ASC`, sprintID, sprintID)
 // sprintACLStubColumns are enough for list ItemCount after ACL (see visibleSprintItemIDs).
-const sprintACLStubColumns = "c.id, c.view_access, c.edit_access, c.created_by_user_id"
+const sprintACLStubColumns = "c.id, c.project_id, c.view_access, c.edit_access, c.created_by_user_id"
 
@@ -651,3 +651,3 @@ ORDER BY si.sprint_id, si.position ASC, c.id ASC`, int64Args(chunk)...)
 			var createdBy sql.NullInt64
-			if err := rows.Scan(&sprintID, &it.ID, &it.ViewAccess, &it.EditAccess, &createdBy); err != nil {
+			if err := rows.Scan(&sprintID, &it.ID, &it.ProjectID, &it.ViewAccess, &it.EditAccess, &createdBy); err != nil {
 				rows.Close()
diff --git a/backend/internal/kanban/sprint_handler.go b/backend/internal/kanban/sprint_handler.go
index 125e660a..d057c6ec 100644
--- a/backend/internal/kanban/sprint_handler.go
+++ b/backend/internal/kanban/sprint_handler.go
@@ -439,3 +439,3 @@ func (h handler) visibleSprintItemIDs(ctx context.Context, items []SprintItem, u
 	}
-	// filterBoardItems looks only at these three columns and the (here empty) related items. If it
+	// filterBoardItems looks only at these four columns and the (here empty) related items. If it
 	// ever looks at more, the member has to carry them too.
@@ -443,3 +443,3 @@ func (h handler) visibleSprintItemIDs(ctx context.Context, items []SprintItem, u
 	for i, it := range items {
-		stubs[i] = Item{ID: it.ID, ViewAccess: it.ViewAccess, EditAccess: it.EditAccess, CreatedByUserID: it.CreatedByUserID}
+		stubs[i] = Item{ID: it.ID, ProjectID: it.ProjectID, ViewAccess: it.ViewAccess, EditAccess: it.EditAccess, CreatedByUserID: it.CreatedByUserID}
 	}
diff --git a/backend/internal/kanban/sprint_handler_helpers.go b/backend/internal/kanban/sprint_handler_helpers.go
index 2943d28e..b75be758 100644
--- a/backend/internal/kanban/sprint_handler_helpers.go
+++ b/backend/internal/kanban/sprint_handler_helpers.go
@@ -154,2 +154,6 @@ func (h handler) prepareReplaceSprintItems(
 		}
+		if !projectAccessFrom(ctx).allows(item.ProjectID) {
+			fail(w, ErrNotFound)
+			return nil, false
+		}
 		if item.ProjectID != existing.ProjectID {
@@ -190,3 +194,3 @@ func (h handler) prepareReplaceSprintItems(
 
-// loadSprintScoped loads a sprint by id. When ?projectId= is present, the sprint must belong to that project (else 404).
+// loadSprintScoped loads a sprint of a project the caller may use, by id. When ?projectId= is present, the sprint must belong to that project (else 404).
 func (h handler) loadSprintScoped(w http.ResponseWriter, r *http.Request, id int64) (Sprint, bool) {
@@ -197,2 +201,6 @@ func (h handler) loadSprintScoped(w http.ResponseWriter, r *http.Request, id int
 	}
+	if !projectAccessFrom(r.Context()).allows(s.ProjectID) {
+		failSprint(w, ErrNotFound)
+		return Sprint{}, false
+	}
 	pid, scoped, err := optionalQueryProjectID(r)
diff --git a/backend/internal/kanban/sprint_weekly_handler.go b/backend/internal/kanban/sprint_weekly_handler.go
index 0703a68c..da504d40 100644
--- a/backend/internal/kanban/sprint_weekly_handler.go
+++ b/backend/internal/kanban/sprint_weekly_handler.go
@@ -90,6 +90,7 @@ func (h handler) patchSprintWeeklyRule(w http.ResponseWriter, r *http.Request) {
 func (h handler) runWeeklySprints(w http.ResponseWriter, r *http.Request) {
-	if !h.requireJobRunnerAuth(w, r) {
+	ctx, ok := h.requireJobRunnerAuth(w, r)
+	if !ok {
 		return
 	}
-	created, err := h.repo.RunWeeklySprints(r.Context())
+	created, err := h.repo.RunWeeklySprints(ctx)
 	if err != nil {
diff --git a/backend/internal/kanban/trash.go b/backend/internal/kanban/trash.go
index d9a9376e..59967b35 100644
--- a/backend/internal/kanban/trash.go
+++ b/backend/internal/kanban/trash.go
@@ -50,2 +50,3 @@ func scanTrashEntries(rows *sql.Rows) ([]TrashEntry, []int64, error) {
 		}
+		e.ACL.ProjectID = e.ProjectID
 		e.ACL.CreatedByUserID = nullInt64Ptr(createdBy)
diff --git a/backend/internal/kanban/trash_handler.go b/backend/internal/kanban/trash_handler.go
index 9a83d164..57c64fed 100644
--- a/backend/internal/kanban/trash_handler.go
+++ b/backend/internal/kanban/trash_handler.go
@@ -97,5 +97,7 @@ func (h handler) hardDeleteTrash(w http.ResponseWriter, r *http.Request) {
 func (h handler) purgeTrash(w http.ResponseWriter, r *http.Request) {
-	if !h.requireJobRunnerAuth(w, r) {
+	ctx, ok := h.requireJobRunnerAuth(w, r)
+	if !ok {
 		return
 	}
+	r = r.WithContext(ctx)
 	keys, keyErr := h.repo.ListAttachmentObjectKeysForExpiredTrash(r.Context(), 0)
diff --git a/backend/internal/kanban/weekly_report_repo.go b/backend/internal/kanban/weekly_report_repo.go
index f99e1fe6..f1362b67 100644
--- a/backend/internal/kanban/weekly_report_repo.go
+++ b/backend/internal/kanban/weekly_report_repo.go
@@ -69,3 +69,3 @@ func (r MySQLRepository) ListWeeklyReportSuggestions(ctx context.Context, user U
 	rows, err := r.DB.QueryContext(ctx, `
-SELECT i.id, n.item_number, i.title, i.column_id, i.assignee, i.view_access, i.edit_access,
+SELECT i.id, n.item_number, i.title, i.column_id, i.assignee, i.project_id, i.view_access, i.edit_access,
        i.created_by_user_id, i.updated_at, i.done_at
@@ -88,3 +88,3 @@ WHERE i.deleted_at IS NULL AND i.archived_at IS NULL
 		if err := rows.Scan(
-			&it.ID, &it.Number, &it.Title, &it.ColumnID, &it.Assignee,
+			&it.ID, &it.Number, &it.Title, &it.ColumnID, &it.Assignee, &it.ProjectID,
 			&it.ViewAccess, &it.EditAccess, &createdBy, &it.UpdatedAt, &doneAt,
@@ -130,7 +130,3 @@ func buildWeeklyReportSuggestions(
 		}
-		state := ItemACLState{
-			ViewAccess:      it.ViewAccess,
-			EditAccess:      it.EditAccess,
-			CreatedByUserID: it.CreatedByUserID,
-		}
+		state := aclStateFromItem(it)
 		if acl, ok := aclMap[it.ID]; ok {
diff --git a/backend/internal/kanban/project_access.go b/backend/internal/kanban/project_access.go
new file mode 100644
index 00000000..f3edd506
--- /dev/null
+++ b/backend/internal/kanban/project_access.go
@@ -0,0 +1,87 @@
+package kanban
+
+import (
+	"context"
+	"fmt"
+	"maps"
+	"slices"
+)
+
+// projectAccess is the set of projects a caller may use. The zero value allows none, so a caller
+// whose projects were never read is refused.
+type projectAccess struct {
+	all bool
+	ids map[int64]struct{}
+}
+
+func allProjects() projectAccess { return projectAccess{all: true} }
+
+func someProjects(ids []int64) projectAccess {
+	a := projectAccess{ids: make(map[int64]struct{}, len(ids))}
+	for _, id := range ids {
+		a.ids[id] = struct{}{}
+	}
+	return a
+}
+
+func (a projectAccess) allows(id int64) bool {
+	if id <= 0 {
+		return false
+	}
+	_, member := a.ids[id]
+	return a.all || member
+}
+
+// filter returns the projects a allows, in the same order, and leaves projects as it is.
+func (a projectAccess) filter(projects []Project) []Project {
+	return slices.DeleteFunc(slices.Clone(projects), func(p Project) bool { return !a.allows(p.ID) })
+}
+
+// sortedIDs lists the projects of a caller that is limited to some. It is empty when all is set.
+func (a projectAccess) sortedIDs() []int64 {
+	return slices.Sorted(maps.Keys(a.ids))
+}
+
+// key is a comparable form of a.
+func (a projectAccess) key() string {
+	if a.all {
+		return "all"
+	}
+	return fmt.Sprint(a.sortedIDs())
+}
+
+// projects are the projects of u: every one for an admin, otherwise those u is a member of.
+func (u User) projects() projectAccess {
+	if u.Role == RoleAdmin {
+		return allProjects()
+	}
+	return u.memberOf
+}
+
+func (u User) canAccessProject(id int64) bool { return u.projects().allows(id) }
+
+func (p Project) createdBy(userID int64) bool {
+	return p.CreatedByUserID != nil && *p.CreatedByUserID == userID
+}
+
+// canManageProject reports whether u may change the members of p and delete it. The creator of p is
+// always a member of it.
+func (u User) canManageProject(p Project) bool {
+	return u.Role == RoleAdmin || p.createdBy(u.ID)
+}
+
+const projectAccessKey ctxKey = 3
+
+func withProjectAccess(ctx context.Context, a projectAccess) context.Context {
+	return context.WithValue(ctx, projectAccessKey, a)
+}
+
+// projectAccessFrom returns the projects the work of ctx may use. NewHandler puts an empty set in
+// every request and authentication widens it, so a route that forgets is refused. Only work that
+// never came through HTTP (migrations at startup, cmd/ tools) has no set; it may use every project.
+func projectAccessFrom(ctx context.Context) projectAccess {
+	if a, ok := ctx.Value(projectAccessKey).(projectAccess); ok {
+		return a
+	}
+	return allProjects()
+}
````

- [ ] **Step 4: 通ることを確かめてコミット**

Run: Step 2 と同じ。Expected: すべて成功。`（Task 2 と合わせてコミットする）`

### Task 2: 参加者の管理の API

**Files:**
- Create: `backend/internal/kanban/project_member_handler.go`
- Create: `backend/internal/kanban/project_member_repo.go`
- Modify: `backend/internal/kanban/security_audit.go`
- Modify: `backend/internal/kanban/ai_rate_limit.go`
- Modify: `backend/internal/kanban/user.go`
- Modify: `backend/internal/kanban/users_handler.go`
- Test: `backend/internal/kanban/project_member_handler_test.go`
- Test: `backend/internal/kanban/project_member_repo_test.go`
- Test: `backend/internal/kanban/users_memory_test.go`

**Interfaces:**
- Consumes: `projectAccessFrom(ctx)`
- Produces: `AddProjectMember`、`RemoveProjectMember`、`ListProjectMembers`、監査 `project.member.add` / `project.member.remove`

- [ ] **Step 1: テストを足す**

````diff
diff --git a/backend/internal/kanban/users_memory_test.go b/backend/internal/kanban/users_memory_test.go
index c3823e95..2681a5b7 100644
--- a/backend/internal/kanban/users_memory_test.go
+++ b/backend/internal/kanban/users_memory_test.go
@@ -262,3 +262,3 @@ func (m *memoryRepo) UserBySessionID(_ context.Context, sessionID string, now ti
 			}
-			return u, nil
+			return m.withMemberProjects(u), nil
 		}
@@ -271,3 +271,3 @@ func (m *memoryRepo) CreateAPIKey(_ context.Context, userID int64, name string)
 }
-func (m *memoryRepo) CreateProjectAPIKey(_ context.Context, userID, projectID int64, name string) (APIKeyCreated, error) {
+func (m *memoryRepo) CreateProjectAPIKey(ctx context.Context, userID, projectID int64, name string) (APIKeyCreated, error) {
 	if projectID <= 0 {
@@ -275,3 +275,3 @@ func (m *memoryRepo) CreateProjectAPIKey(_ context.Context, userID, projectID in
 	}
-	if !m.validProject(projectID) {
+	if !m.usableProject(ctx, projectID) {
 		return APIKeyCreated{}, ErrNotFound
@@ -352,2 +352,6 @@ func (m *memoryRepo) UserByAPIKeyHash(_ context.Context, keyHash string) (User,
 			if u.ID == k.UserID {
+				u = m.withMemberProjects(u)
+				if k.ProjectID != 0 && !u.canAccessProject(k.ProjectID) {
+					return User{}, APIKey{}, ErrUnauthorized
+				}
 				return u, k, nil
@@ -381,5 +385,2 @@ func (m *memoryRepo) ListRelatedPeersForView(_ context.Context, keys []RelatedPe
 	for _, card := range m.cards {
-		if !m.living(card) {
-			continue
-		}
 		key := RelatedPeerKey{ProjectID: m.cardProjectID(card), Number: card.Number}
@@ -391,3 +392,3 @@ func (m *memoryRepo) ListRelatedPeersForView(_ context.Context, keys []RelatedPe
 			ViewAccess: card.ViewAccess, EditAccess: card.EditAccess, CreatedByUserID: card.CreatedByUserID,
-			Title: card.Title,
+			Title: card.Title, DeletedAt: card.DeletedAt,
 		}
diff --git a/backend/internal/kanban/project_member_handler_test.go b/backend/internal/kanban/project_member_handler_test.go
new file mode 100644
index 00000000..5d8454b6
--- /dev/null
+++ b/backend/internal/kanban/project_member_handler_test.go
@@ -0,0 +1,270 @@
+package kanban
+
+import (
+	"encoding/json"
+	"fmt"
+	"net/http"
+	"strings"
+	"testing"
+	"time"
+)
+
+// memberFixture has project 1 (no creator, admin only) and project 2, created by user 2 and shared
+// with user 3. User 4 is in no project. The sessions are by user id.
+func memberFixture(t *testing.T, opts ...Option) (*memoryRepo, http.Handler, map[int64]string) {
+	t.Helper()
+	m := fresh()
+	sessions := map[int64]string{1: HandlerTestSessionID}
+	now := time.Now().UTC()
+	for id, name := range map[int64]string{2: "creator", 3: "member", 4: "stranger"} {
+		sessions[id] = name + "-session"
+		m.putSession(Session{ID: sessions[id], UserID: id, ExpiresAt: now.Add(time.Hour)})
+	}
+	for id, name := range []string{2: "creator", 3: "member", 4: "stranger"} {
+		if name != "" {
+			m.users = append(m.users, User{ID: int64(id), LoginName: name, DisplayName: strings.ToUpper(name), Role: RoleMember, PasswordChangedAt: now})
+		}
+	}
+	creator := int64(2)
+	m.projects = append(m.projects, Project{ID: 2, Name: "shared", Position: 1, CreatedByUserID: &creator})
+	m.nextProject = 3
+	m.members = map[int64][]int64{2: {2}, 3: {2}}
+	return m, NewHandler(m, opts...), sessions
+}
+
+func TestProjectMembersAPI(t *testing.T) {
+	t.Parallel()
+	const members = "/api/projects/2/members"
+	const both = `{"members":[{"id":2,"loginName":"creator","displayName":"CREATOR","isCreator":true},{"id":3,"loginName":"member","displayName":"MEMBER","isCreator":false}]}`
+	for _, tc := range []struct {
+		name         string
+		as           int64
+		method, path string
+		body         string
+		want         int
+		wantBody     string // when not empty
+	}{
+		{"creator lists", 2, "GET", members, "", 200, both},
+		{"member lists", 3, "GET", members, "", 200, both},
+		{"admin lists", 1, "GET", members, "", 200, both},
+		{"stranger lists", 4, "GET", members, "", 404, ""},
+		{"creator adds", 2, "POST", members, `{"loginName":" stranger "}`, 201, `{"id":4,"loginName":"stranger","displayName":"STRANGER","isCreator":false}`},
+		{"admin adds", 1, "POST", members, `{"loginName":"stranger"}`, 201, ""},
+		{"already a member", 2, "POST", members, `{"loginName":"member"}`, 200, ""},
+		{"unknown login name", 2, "POST", members, `{"loginName":"nobody"}`, 404, ""},
+		{"no login name", 2, "POST", members, `{"loginName":" "}`, 400, ""},
+		{"member adds", 3, "POST", members, `{"loginName":"stranger"}`, 403, ""},
+		{"stranger adds themself", 4, "POST", members, `{"loginName":"stranger"}`, 404, ""},
+		{"creator removes", 2, "DELETE", members + "/3", "", 204, ""},
+		{"admin removes", 1, "DELETE", members + "/3", "", 204, ""},
+		{"member leaves", 3, "DELETE", members + "/3", "", 204, ""},
+		{"member removes the creator", 3, "DELETE", members + "/2", "", 403, ""},
+		{"creator leaves", 2, "DELETE", members + "/2", "", 400, ""},
+		{"admin removes the creator", 1, "DELETE", members + "/2", "", 400, ""},
+		{"not a member", 2, "DELETE", members + "/4", "", 404, ""},
+		{"stranger leaves", 4, "DELETE", members + "/4", "", 404, ""},
+		{"member deletes the project", 3, "DELETE", "/api/projects/2", "", 403, ""},
+		{"stranger deletes the project", 4, "DELETE", "/api/projects/2", "", 404, ""},
+		{"creator deletes the project", 2, "DELETE", "/api/projects/2", "", 204, ""},
+		{"admin deletes the project", 1, "DELETE", "/api/projects/2", "", 204, ""},
+	} {
+		t.Run(tc.name, func(t *testing.T) {
+			t.Parallel()
+			m, h, sessions := memberFixture(t)
+			before := fmt.Sprint(m.members)
+			res := requestWithCookie(h, tc.method, tc.path, tc.body, sessions[tc.as])
+			if res.Code != tc.want || tc.wantBody != "" && strings.TrimSpace(res.Body.String()) != tc.wantBody {
+				t.Fatalf("= %d %s, want %d %s", res.Code, res.Body, tc.want, tc.wantBody)
+			}
+			changed := fmt.Sprint(m.members) != before || len(m.projects) != 2
+			if want := tc.method != "GET" && (tc.want == 201 || tc.want == 204); changed != want {
+				t.Errorf("changed = %v, want %v: members %s -> %v", changed, want, before, m.members)
+			}
+		})
+	}
+}
+
+func TestProjectMemberChangesAreAudited(t *testing.T) { // not parallel: it replaces the default logger
+	_, h, sessions := memberFixture(t)
+	log := withAuditLog(t)
+	const members = "/api/projects/2/members"
+	for _, body := range []string{`{"loginName":"stranger"}`, `{"loginName":"stranger"}`, `{"loginName":"nobody"}`} {
+		requestWithCookie(h, "POST", members, body, sessions[2])
+	}
+	requestWithCookie(h, "DELETE", members+"/3", "", sessions[2])
+	requestWithCookie(h, "DELETE", members+"/3", "", sessions[2])
+	for _, event := range []string{"project.member.add", "project.member.remove"} {
+		if n := countAuditEvent(log.String(), event, "success"); n != 1 {
+			t.Errorf("%s logged %d times, want once: %s", event, n, log)
+		}
+	}
+	for _, attr := range []string{`"actor_user_id":2`, `"project_id":2`, `"target_user_id":4`, `"target_user_id":3`} {
+		if !strings.Contains(log.String(), attr) {
+			t.Errorf("no %s in %s", attr, log)
+		}
+	}
+}
+
+// A user without any project gets empty lists, and cannot create anything.
+func TestNoProjectAtAll(t *testing.T) {
+	t.Parallel()
+	_, h, sessions := memberFixture(t)
+	for _, tc := range []struct {
+		method, path, body string
+		want               int
+	}{
+		{"GET", "/api/board", "", 200},
+		{"GET", "/api/backlog", "", 200},
+		{"GET", "/api/archive", "", 200},
+		{"GET", "/api/trash", "", 200},
+		{"GET", "/api/items/by-number/1", "", 404},
+		{"POST", "/api/items", `{"title":"x","columnId":1}`, 400},
+	} {
+		if res := requestWithCookie(h, tc.method, tc.path, tc.body, sessions[4]); res.Code != tc.want {
+			t.Errorf("%s %s = %d %s, want %d", tc.method, tc.path, res.Code, res.Body, tc.want)
+		}
+	}
+}
+
+// The project someone works in follows the projects they still have.
+func TestActiveProjectAfterLeaving(t *testing.T) {
+	t.Parallel()
+	m, h, sessions := memberFixture(t)
+	m.members[3] = []int64{1, 2}
+	active := func() string {
+		var body struct {
+			Settings struct{ ActiveProjectID int64 }
+		}
+		res := requestWithCookie(h, "GET", "/api/board/meta", "", sessions[3])
+		if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
+			t.Fatal(err)
+		}
+		return fmt.Sprint(body.Settings.ActiveProjectID)
+	}
+	requestWithCookie(h, "PATCH", "/api/board/settings", `{"activeProjectId":2}`, sessions[3])
+	got := active()
+	for _, project := range []string{"2", "1"} {
+		if res := requestWithCookie(h, "DELETE", "/api/projects/"+project+"/members/3", "", sessions[1]); res.Code != 204 {
+			t.Fatalf("removing from %s = %d %s", project, res.Code, res.Body)
+		}
+		got += " " + active()
+	}
+	if got != "2 1 0" {
+		t.Errorf("active projects = %q, want \"2 1 0\"", got)
+	}
+}
+
+func TestProjectCanManage(t *testing.T) {
+	t.Parallel()
+	_, h, sessions := memberFixture(t)
+	for user, want := range map[int64]map[int64]bool{1: {1: true, 2: true}, 2: {2: true}, 3: {2: false}, 4: {}} {
+		var body struct{ Projects []Project }
+		res := requestWithCookie(h, "GET", "/api/projects", "", sessions[user])
+		if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
+			t.Fatal(err)
+		}
+		got := map[int64]bool{}
+		for _, p := range body.Projects {
+			got[p.ID] = p.CanManage
+		}
+		if fmt.Sprint(got) != fmt.Sprint(want) {
+			t.Errorf("user %d: canManage by project = %v, want %v", user, got, want)
+		}
+	}
+	res := requestWithCookie(h, "POST", "/api/projects", `{"name":"mine"}`, sessions[4])
+	if res.Code != 201 || !strings.Contains(res.Body.String(), `"canManage":true`) {
+		t.Errorf("creating a project = %d %s, want canManage", res.Code, res.Body)
+	}
+}
+
+// Every try tells whether a login name exists, so the ones that add nobody count too.
+func TestAddProjectMemberIsLimited(t *testing.T) {
+	t.Parallel()
+	now := time.Now().UTC()
+	m, h, sessions := memberFixture(t, WithClock(func() time.Time { return now }))
+	m.sessions[sessions[1]] = Session{ID: sessions[1], UserID: 1, ExpiresAt: now.Add(24 * time.Hour)}
+	m.putSession(Session{ID: sessions[2], UserID: 2, ExpiresAt: now.Add(24 * time.Hour)})
+	add := func(user int64) int {
+		return requestWithCookie(h, "POST", "/api/projects/2/members", `{"loginName":"nobody"}`, sessions[user]).Code
+	}
+	for i := range memberAddsPerHour {
+		if code := add(2); code != 404 {
+			t.Fatalf("try %d = %d, want 404", i+1, code)
+		}
+	}
+	if code := add(2); code != http.StatusTooManyRequests {
+		t.Errorf("one more = %d, want 429", code)
+	}
+	if code := add(1); code != 404 {
+		t.Errorf("someone else = %d, want 404", code)
+	}
+	now = now.Add(time.Hour + time.Second)
+	if code := add(2); code != 404 {
+		t.Errorf("an hour later = %d, want 404", code)
+	}
+}
+
+func TestUsersListShowsOnlyCoMembers(t *testing.T) {
+	t.Parallel()
+	_, h, sessions := memberFixture(t)
+	for user, want := range map[int64]string{
+		1: "admin:admin creator:member member:member stranger:member",
+		2: "creator:member member:",
+		4: "stranger:member",
+	} {
+		var users []UserPublic
+		res := requestWithCookie(h, "GET", "/api/users", "", sessions[user])
+		if err := json.Unmarshal(res.Body.Bytes(), &users); err != nil {
+			t.Fatal(err)
+		}
+		var got []string
+		for _, u := range users {
+			got = append(got, u.LoginName+":"+u.Role)
+		}
+		if strings.Join(got, " ") != want {
+			t.Errorf("user %d sees %q, want %q", user, got, want)
+		}
+	}
+}
+
+func TestItemACLNamesOnlyVisibleUsers(t *testing.T) {
+	t.Parallel()
+	m, h, sessions := memberFixture(t)
+	creator := int64(2)
+	m.cards[1] = Item{ID: 1, Number: 1, ColumnID: 1, ProjectID: 2, ViewAccess: ViewAccessRestricted, EditAccess: EditAccessRestricted, CreatedByUserID: &creator}
+	m.aclEntries[1] = ItemACL{ViewUserIDs: []int64{1}} // the admin shares no project with the creator
+	patch := func(ids string) int {
+		body := `{"viewAccess":"restricted","editAccess":"restricted","viewUserIds":[` + ids + `],"editUserIds":[]}`
+		return requestWithCookie(h, "PATCH", "/api/items/1/acl", body, sessions[2]).Code
+	}
+	for ids, want := range map[string]int{"3": 200, "4": 400, "9999": 400} {
+		m.aclEntries[1] = ItemACL{ViewUserIDs: []int64{1}}
+		if code := patch(ids); code != want {
+			t.Errorf("naming user %s = %d, want %d", ids, code, want)
+		}
+	}
+	m.aclEntries[1] = ItemACL{ViewUserIDs: []int64{1}}
+	if code := patch("1,3"); code != 200 {
+		t.Errorf("leaving someone on the list = %d, want 200", code)
+	}
+}
+
+func TestMergeProjectOrder(t *testing.T) {
+	t.Parallel()
+	existing := []Project{{ID: 5}, {ID: 2}, {ID: 9}, {ID: 4}}
+	for _, tc := range []struct {
+		requested, usable []int64
+		want              string
+	}{
+		{[]int64{4, 2}, []int64{2, 4}, "[5 4 9 2] true"},
+		{[]int64{9, 5, 4, 2}, []int64{2, 4, 5, 9}, "[9 5 4 2] true"},
+		{nil, nil, "[5 2 9 4] true"},
+		{[]int64{2}, []int64{2, 4}, "[] false"},
+		{[]int64{4, 2, 5}, []int64{2, 4}, "[] false"},
+	} {
+		order, ok := mergeProjectOrder(existing, tc.requested, someProjects(tc.usable))
+		if got := fmt.Sprint(order, ok); got != tc.want {
+			t.Errorf("mergeProjectOrder(%v, usable %v) = %s, want %s", tc.requested, tc.usable, got, tc.want)
+		}
+	}
+}
diff --git a/backend/internal/kanban/project_member_repo_test.go b/backend/internal/kanban/project_member_repo_test.go
new file mode 100644
index 00000000..579227cd
--- /dev/null
+++ b/backend/internal/kanban/project_member_repo_test.go
@@ -0,0 +1,200 @@
+package kanban
+
+import (
+	"context"
+	"errors"
+	"net/http"
+	"net/http/httptest"
+	"slices"
+	"sync"
+	"testing"
+	"time"
+)
+
+// joinProjects makes u a member of the projects and returns u the way a request would load it.
+func joinProjects(t *testing.T, r MySQLRepository, u User, projects ...int64) User {
+	t.Helper()
+	for _, id := range projects {
+		if _, err := r.AddProjectMember(t.Context(), id, u.ID); err != nil {
+			t.Fatal(err)
+		}
+	}
+	u, err := r.withMemberProjects(t.Context(), u)
+	if err != nil {
+		t.Fatal(err)
+	}
+	return u
+}
+
+func userIDs(users []User) (ids []int64) {
+	for _, u := range users {
+		ids = append(ids, u.ID)
+	}
+	return ids
+}
+
+func TestProjectMemberRepositoryMySQL(t *testing.T) {
+	r := MySQLRepository{DB: mysqlTestDB(t, "")}
+	ctx := t.Context()
+	creator, other, alone := apiKeyTestUser(t, r, "creator", RoleMember), apiKeyTestUser(t, r, "other", RoleMember), apiKeyTestUser(t, r, "alone", RoleMember)
+	p, err := r.CreateProject(withUser(ctx, creator), "shared")
+	if err != nil {
+		t.Fatal(err)
+	}
+	for i, want := range []bool{true, false} {
+		if added, err := r.AddProjectMember(ctx, p.ID, other.ID); err != nil || added != want {
+			t.Errorf("AddProjectMember %d = %v, %v, want %v", i+1, added, err, want)
+		}
+	}
+	for name, ids := range map[string][2]int64{"project": {9999, other.ID}, "user": {p.ID, 9999}} {
+		if added, err := r.AddProjectMember(ctx, ids[0], ids[1]); added || !errors.Is(err, ErrNotFound) {
+			t.Errorf("unknown %s = %v, %v, want ErrNotFound", name, added, err)
+		}
+	}
+	if users, err := r.ListProjectMembers(ctx, p.ID); err != nil || !slices.Equal(userIDs(users), []int64{creator.ID, other.ID}) {
+		t.Errorf("members = %v, %v, want %d and %d", userIDs(users), err, creator.ID, other.ID)
+	}
+	if users, err := r.ListCoMembers(ctx, other.ID); err != nil || !slices.Equal(userIDs(users), []int64{creator.ID}) {
+		t.Errorf("co-members = %v, %v, want %d", userIDs(users), err, creator.ID)
+	}
+	if users, err := r.ListCoMembers(ctx, alone.ID); err != nil || len(users) != 0 {
+		t.Errorf("co-members of someone without a project = %v, %v, want none", userIDs(users), err)
+	}
+	for i, want := range []error{nil, ErrNotFound} {
+		if err := r.RemoveProjectMember(ctx, p.ID, other.ID); !errors.Is(err, want) {
+			t.Errorf("RemoveProjectMember %d = %v, want %v", i+1, err, want)
+		}
+	}
+}
+
+// The handler refuses these first; the repository must do so on its own for any other caller.
+func TestProjectRepositoryRefusesOtherProjectsMySQL(t *testing.T) {
+	r := MySQLRepository{DB: mysqlTestDB(t, "")}
+	p, err := r.CreateProject(t.Context(), "closed")
+	if err != nil {
+		t.Fatal(err)
+	}
+	name := "renamed"
+	for _, tt := range []struct {
+		what string
+		call func(context.Context) error
+	}{
+		{"GetProjectDrawMyMapEmbedURL", func(ctx context.Context) error {
+			_, err := r.GetProjectDrawMyMapEmbedURL(ctx, p.ID)
+			return err
+		}},
+		{"PatchProject", func(ctx context.Context) error {
+			_, err := r.PatchProject(ctx, p.ID, ProjectPatch{Name: &name})
+			return err
+		}},
+		{"DeleteProject", func(ctx context.Context) error { return r.DeleteProject(ctx, p.ID) }},
+	} {
+		if err := tt.call(withProjectAccess(t.Context(), someProjects(nil))); !errors.Is(err, ErrNotFound) {
+			t.Errorf("%s = %v, want ErrNotFound", tt.what, err)
+		}
+	}
+	if got, err := r.GetProject(t.Context(), p.ID); err != nil || got.Name != "closed" {
+		t.Errorf("project = %+v, %v, want it unchanged", got, err)
+	}
+}
+
+// A member may be added while the project is being deleted: one of them wins, without a deadlock.
+func TestAddProjectMemberDuringDeleteMySQL(t *testing.T) {
+	r := MySQLRepository{DB: mysqlTestDB(t, "")}
+	mustInit(t, r)
+	ctx := t.Context()
+	u := apiKeyTestUser(t, r, "u", RoleMember)
+	for range 20 {
+		p, err := r.CreateProject(ctx, "short-lived")
+		if err != nil {
+			t.Fatal(err)
+		}
+		var addErr, deleteErr error
+		var wg sync.WaitGroup
+		wg.Go(func() { _, addErr = r.AddProjectMember(ctx, p.ID, u.ID) })
+		wg.Go(func() { deleteErr = r.DeleteProject(ctx, p.ID) })
+		wg.Wait()
+		if deleteErr != nil || addErr != nil && !errors.Is(addErr, ErrNotFound) {
+			t.Fatalf("delete = %v, add = %v; want nil, and nil or ErrNotFound", deleteErr, addErr)
+		}
+	}
+	if n := scalar[int](t, r.DB, `SELECT COUNT(*) FROM project_members WHERE user_id=?`, u.ID); n != 0 {
+		t.Errorf("%d memberships outlived their project", n)
+	}
+}
+
+func TestProjectAPIKeyStopsWithTheMembershipMySQL(t *testing.T) {
+	r := MySQLRepository{DB: mysqlTestDB(t, "")}
+	mustInit(t, r)
+	ctx := t.Context()
+	creator, member := apiKeyTestUser(t, r, "creator", RoleMember), apiKeyTestUser(t, r, "member", RoleMember)
+	p, err := r.CreateProject(withUser(ctx, creator), "shared")
+	if err != nil {
+		t.Fatal(err)
+	}
+	if _, err := r.AddProjectMember(ctx, p.ID, member.ID); err != nil {
+		t.Fatal(err)
+	}
+	key, err := r.CreateProjectAPIKey(ctx, member.ID, p.ID, "k")
+	if err != nil {
+		t.Fatal(err)
+	}
+	session, err := r.CreateSession(ctx, creator.ID, time.Now().UTC())
+	if err != nil {
+		t.Fatal(err)
+	}
+	h := NewHandler(r)
+	board := func() int {
+		req := httptest.NewRequest(http.MethodGet, "/api/board", nil)
+		req.Header.Set("Authorization", "Bearer "+key.APIKey)
+		w := httptest.NewRecorder()
+		h.ServeHTTP(w, req)
+		return w.Code
+	}
+	if code := board(); code != 200 {
+		t.Fatalf("as a member = %d, want 200", code)
+	}
+	if w := requestWithCookie(h, "DELETE", "/api/projects/"+itoa(p.ID)+"/members/"+itoa(member.ID), "", session.ID); w.Code != 204 {
+		t.Fatalf("remove = %d %s", w.Code, w.Body)
+	}
+	if code := board(); code != http.StatusUnauthorized {
+		t.Errorf("after leaving = %d, want 401", code)
+	}
+}
+
+func TestReorderProjectsKeepsTheOthersInPlaceMySQL(t *testing.T) {
+	r := MySQLRepository{DB: mysqlTestDB(t, "")}
+	u := apiKeyTestUser(t, r, "u", RoleMember)
+	mine := withUser(t.Context(), u)
+	var ids []int64
+	for i, isMine := range []bool{true, false, true} {
+		ctx := t.Context()
+		if isMine {
+			ctx = mine
+		}
+		p, err := r.CreateProject(ctx, "p"+itoa(int64(i)))
+		if err != nil {
+			t.Fatal(err)
+		}
+		ids = append(ids, p.ID)
+	}
+	ctx := withProjectAccess(mine, someProjects([]int64{ids[0], ids[2]}))
+	got, err := r.ReorderProjects(ctx, []int64{ids[2], ids[0]})
+	if err != nil || len(got) != 2 || got[0].ID != ids[2] || got[1].ID != ids[0] {
+		t.Fatalf("ReorderProjects = %+v, %v", got, err)
+	}
+	all, err := listAllProjects(t.Context(), r.DB)
+	if err != nil {
+		t.Fatal(err)
+	}
+	var order []int64
+	for _, p := range all {
+		order = append(order, p.ID)
+	}
+	if want := []int64{1, ids[2], ids[1], ids[0]}; !slices.Equal(order, want) {
+		t.Errorf("order of all projects = %v, want %v", order, want)
+	}
+	if _, err := r.ReorderProjects(ctx, ids); !errors.Is(err, ErrProjectMismatch) {
+		t.Errorf("naming a project of someone else = %v, want ErrProjectMismatch", err)
+	}
+}
````

- [ ] **Step 2: 失敗を確かめる**

Run: `cd backend && KANBAN_TEST_DSN=<テスト用 DB> go test ./internal/kanban/ -run 'ProjectMember|User'`
Expected: `AddProjectMember` などが無くてビルドに失敗する。

- [ ] **Step 3: 実装する**

````diff
diff --git a/backend/internal/kanban/ai_rate_limit.go b/backend/internal/kanban/ai_rate_limit.go
index dc20f377..1eb59779 100644
--- a/backend/internal/kanban/ai_rate_limit.go
+++ b/backend/internal/kanban/ai_rate_limit.go
@@ -29,6 +29,8 @@ func NewNoopAIRateLimiter() AIRateLimiter { return noopAIRateLimiter{} }
 
-type slidingAIRateLimiter struct {
-	n    int
-	mu   sync.Mutex
-	hits map[int64][]time.Time
+// slidingLimiter allows each user n tries in any window. It is not only for AI.
+type slidingLimiter struct {
+	n      int
+	window time.Duration
+	mu     sync.Mutex
+	hits   map[int64][]time.Time
 }
@@ -41,8 +43,12 @@ func NewSlidingAIRateLimiter(n int) AIRateLimiter {
 	}
-	return &slidingAIRateLimiter{n: n, hits: make(map[int64][]time.Time)}
+	return newSlidingLimiter(n, aiRateWindow)
 }
 
-func (l *slidingAIRateLimiter) Enabled() bool { return true }
+func newSlidingLimiter(n int, window time.Duration) *slidingLimiter {
+	return &slidingLimiter{n: n, window: window, hits: make(map[int64][]time.Time)}
+}
+
+func (l *slidingLimiter) Enabled() bool { return true }
 
-func (l *slidingAIRateLimiter) Try(userID int64, now time.Time) bool {
+func (l *slidingLimiter) Try(userID int64, now time.Time) bool {
 	l.mu.Lock()
@@ -57,3 +63,3 @@ func (l *slidingAIRateLimiter) Try(userID int64, now time.Time) bool {
 
-func (l *slidingAIRateLimiter) Release(userID int64, at time.Time) {
+func (l *slidingLimiter) Release(userID int64, at time.Time) {
 	l.mu.Lock()
@@ -76,4 +82,4 @@ func (l *slidingAIRateLimiter) Release(userID int64, at time.Time) {
 
-func (l *slidingAIRateLimiter) pruneLocked(userID int64, now time.Time) []time.Time {
-	cut := now.Add(-aiRateWindow)
+func (l *slidingLimiter) pruneLocked(userID int64, now time.Time) []time.Time {
+	cut := now.Add(-l.window)
 	old := l.hits[userID]
diff --git a/backend/internal/kanban/security_audit.go b/backend/internal/kanban/security_audit.go
index ac63e5a9..af499faa 100644
--- a/backend/internal/kanban/security_audit.go
+++ b/backend/internal/kanban/security_audit.go
@@ -95,2 +95,12 @@ func auditAPIKeyRevoke(actorID, keyID int64, clientIP string) {
 
+// auditProjectMember records event project.member.add or project.member.remove.
+func auditProjectMember(event string, actorID, projectID, targetUserID int64, clientIP string) {
+	securityAudit(slog.LevelInfo, event, "success",
+		"actor_user_id", actorID,
+		"client_ip", clientIP,
+		"project_id", projectID,
+		"target_user_id", targetUserID,
+	)
+}
+
 func auditItemACLUpdate(actorID, itemID int64, clientIP, viewAccess, editAccess string, viewUserCount, editUserCount int) {
diff --git a/backend/internal/kanban/user.go b/backend/internal/kanban/user.go
index fe3f66eb..1d1ad273 100644
--- a/backend/internal/kanban/user.go
+++ b/backend/internal/kanban/user.go
@@ -56,2 +56,5 @@ type User struct {
 	UpdatedAt         time.Time `json:"-"`
+	// memberOf is read only by the authentication lookups (UserBySessionID, UserByAPIKeyHash).
+	// Elsewhere it is empty: ask canAccessProject only about the caller.
+	memberOf projectAccess
 }
@@ -63,3 +66,3 @@ type UserPublic struct {
 	DisplayName     string `json:"displayName"`
-	Role            string `json:"role"`
+	Role            string `json:"role,omitempty"` // left out when the caller may not know it
 	Disabled        bool   `json:"disabled"`
@@ -174,5 +177,8 @@ func userSelectColsAliased(alias string) string {
 func (r MySQLRepository) ListUsers(ctx context.Context) ([]User, error) {
-	rows, err := r.DB.QueryContext(ctx, `
-SELECT `+userSelectCols+`
-  FROM users ORDER BY id`)
+	return r.queryUsers(ctx, `SELECT `+userSelectCols+` FROM users ORDER BY id`)
+}
+
+// queryUsers runs a query that selects userSelectCols.
+func (r MySQLRepository) queryUsers(ctx context.Context, query string, args ...any) ([]User, error) {
+	rows, err := r.DB.QueryContext(ctx, query, args...)
 	if err != nil {
@@ -498,3 +504,3 @@ SELECT u.id, u.login_name, u.display_name, u.password_hash, u.role, u.disabled,
 	}
-	return u, nil
+	return r.withMemberProjects(ctx, u)
 }
diff --git a/backend/internal/kanban/users_handler.go b/backend/internal/kanban/users_handler.go
index e40d731f..67a54e56 100644
--- a/backend/internal/kanban/users_handler.go
+++ b/backend/internal/kanban/users_handler.go
@@ -3,2 +3,4 @@ package kanban
 import (
+	"cmp"
+	"context"
 	"encoding/json"
@@ -6,2 +8,3 @@ import (
 	"net/http"
+	"slices"
 	"strings"
@@ -10,6 +13,7 @@ import (
 func (h handler) listUsers(w http.ResponseWriter, r *http.Request) {
-	if _, ok := requireUser(w, r); !ok {
+	viewer, ok := requireUser(w, r)
+	if !ok {
 		return
 	}
-	users, err := h.repo.ListUsers(r.Context())
+	users, err := h.visibleUsers(r.Context(), viewer)
 	if err != nil {
@@ -23,2 +27,9 @@ func (h handler) listUsers(w http.ResponseWriter, r *http.Request) {
 	}
+	if viewer.Role != RoleAdmin {
+		for i := range out {
+			if out[i].ID != viewer.ID {
+				out[i].Role = ""
+			}
+		}
+	}
 	reply(w, 200, out)
@@ -26,2 +37,17 @@ func (h handler) listUsers(w http.ResponseWriter, r *http.Request) {
 
+// visibleUsers are the users viewer may know of, by id: everyone for an admin, otherwise viewer and
+// those who share a project with viewer.
+func (h handler) visibleUsers(ctx context.Context, viewer User) ([]User, error) {
+	if viewer.Role == RoleAdmin {
+		return h.repo.ListUsers(ctx)
+	}
+	users, err := h.repo.ListCoMembers(ctx, viewer.ID)
+	if err != nil {
+		return nil, err
+	}
+	users = append(users, viewer)
+	slices.SortFunc(users, func(a, b User) int { return cmp.Compare(a.ID, b.ID) })
+	return users, nil
+}
+
 func (h handler) createUser(w http.ResponseWriter, r *http.Request) {
diff --git a/backend/internal/kanban/project_member_handler.go b/backend/internal/kanban/project_member_handler.go
new file mode 100644
index 00000000..478510e7
--- /dev/null
+++ b/backend/internal/kanban/project_member_handler.go
@@ -0,0 +1,164 @@
+package kanban
+
+import (
+	"errors"
+	"net/http"
+	"strings"
+)
+
+const (
+	memberAddsPerHour = 30
+
+	msgMemberManageForbidden = "参加者を変更できるのは、プロジェクトの作成者と管理者だけです。"
+	msgMemberNotFound        = "参加者が見つかりません。"
+	msgMemberIsCreator       = "プロジェクトの作成者は、参加者から外せません。"
+	msgMemberAddLimit        = "参加者の追加が多すぎます。時間をおいて再試行してください。"
+	msgMemberLoginRequired   = "追加する人のログイン名を入力してください。"
+)
+
+// projectMember is a member as the other members see them.
+type projectMember struct {
+	ID          int64  `json:"id"`
+	LoginName   string `json:"loginName"`
+	DisplayName string `json:"displayName"`
+	IsCreator   bool   `json:"isCreator"`
+}
+
+func newProjectMember(p Project, u User) projectMember {
+	return projectMember{
+		ID: u.ID, LoginName: u.LoginName, DisplayName: u.DisplayName,
+		IsCreator: p.createdBy(u.ID),
+	}
+}
+
+// requireProjectAccess loads the project for its member or an admin. Anyone else gets the 404 of an
+// unknown project.
+func (h handler) requireProjectAccess(w http.ResponseWriter, r *http.Request, id int64) (Project, User, bool) {
+	user, ok := requireUser(w, r)
+	if !ok {
+		return Project{}, User{}, false
+	}
+	p, err := h.repo.GetProject(r.Context(), id)
+	if err != nil {
+		failProject(w, err)
+		return Project{}, User{}, false
+	}
+	return p, user, true
+}
+
+// requireProjectManager is requireProjectAccess for the creator and admins; other members get 403.
+func (h handler) requireProjectManager(w http.ResponseWriter, r *http.Request, id int64, forbidden string) (Project, User, bool) {
+	p, user, ok := h.requireProjectAccess(w, r, id)
+	if !ok {
+		return Project{}, User{}, false
+	}
+	if !user.canManageProject(p) {
+		reply(w, 403, map[string]string{"message": forbidden})
+		return Project{}, User{}, false
+	}
+	return p, user, true
+}
+
+func (h handler) listProjectMembers(w http.ResponseWriter, r *http.Request) {
+	id, ok := projectPathID(w, r)
+	if !ok {
+		return
+	}
+	p, _, ok := h.requireProjectAccess(w, r, id)
+	if !ok {
+		return
+	}
+	users, err := h.repo.ListProjectMembers(r.Context(), id)
+	if err != nil {
+		fail(w, err)
+		return
+	}
+	members := make([]projectMember, 0, len(users))
+	for _, u := range users {
+		members = append(members, newProjectMember(p, u))
+	}
+	reply(w, 200, map[string][]projectMember{"members": members})
+}
+
+func (h handler) addProjectMember(w http.ResponseWriter, r *http.Request) {
+	id, ok := projectPathID(w, r)
+	if !ok {
+		return
+	}
+	p, actor, ok := h.requireProjectManager(w, r, id, msgMemberManageForbidden)
+	if !ok {
+		return
+	}
+	var in struct {
+		LoginName string `json:"loginName"`
+	}
+	if !decode(w, r, &in) {
+		return
+	}
+	loginName := strings.TrimSpace(in.LoginName)
+	if loginName == "" {
+		invalid(w, msgMemberLoginRequired)
+		return
+	}
+	if !h.memberAdds.Try(actor.ID, h.now()) {
+		reply(w, http.StatusTooManyRequests, map[string]string{"message": msgMemberAddLimit})
+		return
+	}
+	user, err := h.repo.GetUserByLoginName(r.Context(), loginName)
+	if err != nil {
+		failNotFound(w, err, "ユーザーが見つかりません。")
+		return
+	}
+	added, err := h.repo.AddProjectMember(r.Context(), id, user.ID)
+	if err != nil {
+		failProject(w, err)
+		return
+	}
+	status := 200
+	if added {
+		status = 201
+		auditProjectMember("project.member.add", actor.ID, id, user.ID, clientIP(r))
+	}
+	reply(w, status, newProjectMember(p, user))
+}
+
+// removeProjectMember lets the creator and admins remove a member, and members leave by themselves.
+func (h handler) removeProjectMember(w http.ResponseWriter, r *http.Request) {
+	id, ok := projectPathID(w, r)
+	if !ok {
+		return
+	}
+	userID, ok := pathID(w, r, "userId", "ユーザーIDが不正です。")
+	if !ok {
+		return
+	}
+	p, actor, ok := h.requireProjectAccess(w, r, id)
+	if !ok {
+		return
+	}
+	if userID != actor.ID && !actor.canManageProject(p) {
+		reply(w, 403, map[string]string{"message": msgMemberManageForbidden})
+		return
+	}
+	if p.createdBy(userID) {
+		invalid(w, msgMemberIsCreator)
+		return
+	}
+	if err := h.repo.RemoveProjectMember(r.Context(), id, userID); err != nil {
+		if errors.Is(err, ErrNotFound) {
+			reply(w, 404, map[string]string{"message": msgMemberNotFound})
+			return
+		}
+		fail(w, err)
+		return
+	}
+	auditProjectMember("project.member.remove", actor.ID, id, userID, clientIP(r))
+	w.WriteHeader(204)
+}
+
+// registerProjectMemberRoutes registers the project member routes.
+func registerProjectMemberRoutes(mux routeRegistrar, h handler) {
+	mux.HandleFunc("GET /api/projects/{id}/members", h.listProjectMembers)
+	mux.HandleFunc("POST /api/projects/{id}/members", h.addProjectMember)
+	mux.HandleFunc("DELETE /api/projects/{id}/members/{userId}", h.removeProjectMember)
+}
diff --git a/backend/internal/kanban/project_member_repo.go b/backend/internal/kanban/project_member_repo.go
new file mode 100644
index 00000000..d327123f
--- /dev/null
+++ b/backend/internal/kanban/project_member_repo.go
@@ -0,0 +1,90 @@
+package kanban
+
+import (
+	"context"
+	"errors"
+	"fmt"
+
+	"github.com/go-sql-driver/mysql"
+)
+
+// withMemberProjects returns u with the projects u is a member of.
+func (r MySQLRepository) withMemberProjects(ctx context.Context, u User) (User, error) {
+	rows, err := r.DB.QueryContext(ctx, `SELECT project_id FROM project_members WHERE user_id=?`, u.ID)
+	if err != nil {
+		return User{}, fmt.Errorf("read projects of user %d: %w", u.ID, err)
+	}
+	defer rows.Close()
+	var ids []int64
+	for rows.Next() {
+		var id int64
+		if err := rows.Scan(&id); err != nil {
+			return User{}, fmt.Errorf("read projects of user %d: %w", u.ID, err)
+		}
+		ids = append(ids, id)
+	}
+	if err := rows.Err(); err != nil {
+		return User{}, fmt.Errorf("read projects of user %d: %w", u.ID, err)
+	}
+	u.memberOf = someProjects(ids)
+	return u, nil
+}
+
+func (r MySQLRepository) ListProjectMembers(ctx context.Context, projectID int64) ([]User, error) {
+	return r.queryUsers(ctx, `
+SELECT `+userSelectColsAliased("u")+`
+  FROM project_members m JOIN users u ON u.id = m.user_id
+ WHERE m.project_id = ? ORDER BY u.id`, projectID)
+}
+
+func (r MySQLRepository) ListCoMembers(ctx context.Context, userID int64) ([]User, error) {
+	return r.queryUsers(ctx, `
+SELECT `+userSelectColsAliased("u")+`
+  FROM users u
+ WHERE u.id <> ? AND EXISTS (
+       SELECT 1 FROM project_members mine JOIN project_members theirs ON theirs.project_id = mine.project_id
+        WHERE mine.user_id = ? AND theirs.user_id = u.id)
+ ORDER BY u.id`, userID, userID)
+}
+
+func (r MySQLRepository) AddProjectMember(ctx context.Context, projectID, userID int64) (bool, error) {
+	tx, err := r.DB.BeginTx(ctx, nil)
+	if err != nil {
+		return false, err
+	}
+	defer tx.Rollback()
+	// The project before its member, like DeleteProject: the insert alone would take them the other
+	// way round and the two could deadlock.
+	var id int64
+	if err := tx.QueryRowContext(ctx, `SELECT id FROM projects WHERE id=? FOR SHARE`, projectID).Scan(&id); err != nil {
+		return false, dbError(err)
+	}
+	// Not INSERT IGNORE: it would also hide a user that is gone.
+	res, err := tx.ExecContext(ctx, `
+INSERT INTO project_members(project_id, user_id) VALUES(?, ?)
+ON DUPLICATE KEY UPDATE user_id=project_members.user_id`, projectID, userID)
+	var m *mysql.MySQLError
+	if errors.As(err, &m) && m.Number == 1452 {
+		return false, ErrNotFound
+	}
+	if err != nil {
+		return false, fmt.Errorf("add user %d to project %d: %w", userID, projectID, err)
+	}
+	n, err := res.RowsAffected()
+	if err != nil {
+		return false, err
+	}
+	return n > 0, tx.Commit()
+}
+
+func (r MySQLRepository) RemoveProjectMember(ctx context.Context, projectID, userID int64) error {
+	res, err := r.DB.ExecContext(ctx, `DELETE FROM project_members WHERE project_id=? AND user_id=?`, projectID, userID)
+	if err != nil {
+		return fmt.Errorf("remove user %d from project %d: %w", userID, projectID, err)
+	}
+	n, err := res.RowsAffected()
+	if err == nil && n == 0 {
+		return ErrNotFound
+	}
+	return err
+}
````

- [ ] **Step 4: 通ることを確かめてコミット**

Run: Step 2 と同じ。Expected: すべて成功。`feat(api): プロジェクトを参加者と管理者だけが使えるようにする`

### Task 3: 見えない関連アイテムの保持と、履歴からの除外

**Files:**
- Create: `backend/internal/kanban/related_item_save.go`
- Create: `backend/internal/kanban/history_related.go`
- Modify: `backend/internal/kanban/history_handler.go`
- Test: `backend/internal/kanban/history_related_test.go`
- Test: `backend/internal/kanban/related_peer_write_acl_test.go`

**Interfaces:**
- Produces: `relatedItemsToSave(w, r, stored, requested) ([]RelatedItem, bool)`、`historyForViewer(ctx, events, viewer)`

- [ ] **Step 1: テストを足す**

````diff
diff --git a/backend/internal/kanban/related_peer_write_acl_test.go b/backend/internal/kanban/related_peer_write_acl_test.go
index 2791ecdf..4ed50c57 100644
--- a/backend/internal/kanban/related_peer_write_acl_test.go
+++ b/backend/internal/kanban/related_peer_write_acl_test.go
@@ -4,2 +4,4 @@ import (
 	"errors"
+	"fmt"
+	"slices"
 	"strconv"
@@ -57,14 +59,77 @@ func TestRelatedPeerCreateForbidden(t *testing.T) {
 
-func TestRelatedPeerRemoveForbidden(t *testing.T) {
-	m, open, secret, _, sess := relatedACLFixture(t)
-	open.RelatedItems = []RelatedItem{{Kind: relatedKindItem, Number: secret.Number, ProjectID: 1, Title: secret.Title}}
+// The caller never saw the hidden peer, so a list without it does not ask to remove it.
+func TestRelatedPeerHiddenIsKept(t *testing.T) {
+	m, open, secret, allowed, sess := relatedACLFixture(t)
+	hidden := RelatedItem{Kind: relatedKindItem, Number: secret.Number, ProjectID: 1, Title: secret.Title}
+	peer := RelatedItem{Kind: relatedKindItem, Number: allowed.Number, ProjectID: 1, Title: allowed.Title}
+	link := RelatedItem{Kind: relatedKindURL, URL: "https://example.com"}
+	open.RelatedItems = []RelatedItem{hidden, peer}
 	m.cards[open.ID] = open
 	h := NewHandler(m)
-	w := requestWithCookie(h, "PATCH", "/api/items/"+strconv.FormatInt(open.ID, 10), `{"relatedItems":[]}`, sess.ID)
-	if w.Code != 403 || !strings.Contains(w.Body.String(), msgEditForbidden) {
-		t.Fatalf("remove: %d %s", w.Code, w.Body)
+	for _, tc := range []struct {
+		body string
+		want []RelatedItem
+	}{
+		{`[{"kind":"url","url":"https://example.com"}]`, []RelatedItem{hidden, link}},
+		{`[]`, []RelatedItem{hidden}},
+	} {
+		w := requestWithCookie(h, "PATCH", "/api/items/"+strconv.FormatInt(open.ID, 10), `{"relatedItems":`+tc.body+`}`, sess.ID)
+		if w.Code != 200 || strings.Contains(w.Body.String(), secretPeerTitle) {
+			t.Fatalf("PATCH %s: %d %s", tc.body, w.Code, w.Body)
+		}
+		got, _ := m.GetItem(t.Context(), open.ID)
+		if !slices.EqualFunc(got.RelatedItems, tc.want, func(a, b RelatedItem) bool {
+			return a.Kind == b.Kind && a.Number == b.Number && a.URL == b.URL
+		}) {
+			t.Errorf("after %s: related = %+v, want %+v", tc.body, got.RelatedItems, tc.want)
+		}
 	}
-	got, _ := m.GetItem(t.Context(), open.ID)
-	if len(got.RelatedItems) != 1 || got.RelatedItems[0].Number != secret.Number {
-		t.Fatalf("related cleared on 403: %+v", got.RelatedItems)
+}
+
+func TestWithHiddenRelatedItems(t *testing.T) {
+	item := func(n int64) RelatedItem { return RelatedItem{Kind: relatedKindItem, Number: n, ProjectID: 1} }
+	numbers := func(items []RelatedItem) (out []int64) {
+		for _, it := range items {
+			out = append(out, it.Number)
+		}
+		return out
+	}
+	for name, tc := range map[string]struct{ before, shown, sent, want []RelatedItem }{
+		"keeps the place":    {[]RelatedItem{item(1), item(2), item(3)}, []RelatedItem{item(1), item(3)}, []RelatedItem{item(3), item(1)}, []RelatedItem{item(3), item(2), item(1)}},
+		"list got shorter":   {[]RelatedItem{item(1), item(2), item(3)}, []RelatedItem{item(1), item(2)}, nil, []RelatedItem{item(3)}},
+		"sent by guessing":   {[]RelatedItem{item(1)}, nil, []RelatedItem{item(1)}, []RelatedItem{item(1)}},
+		"nothing was hidden": {[]RelatedItem{item(1)}, []RelatedItem{item(1)}, nil, nil},
+	} {
+		if got := withHiddenRelatedItems(tc.before, tc.shown, tc.sent); !slices.Equal(numbers(got), numbers(tc.want)) {
+			t.Errorf("%s: %v, want %v", name, numbers(got), numbers(tc.want))
+		}
+	}
+}
+
+// A peer in a project the caller may not use must look like one that does not exist.
+func TestRelatedPeerInAnotherProjectLooksUnknown(t *testing.T) {
+	m, h, outsider := outsiderFixture(t, 2)
+	own, err := m.CreateItem(t.Context(), ItemInput{ColumnID: 1, Title: "own"})
+	if err != nil {
+		t.Fatal(err)
+	}
+	const related = `"relatedItems":[{"kind":"item","number":%d,"projectId":%d}]`
+	send := func(method, path, prefix string, number, project int64) string {
+		w := requestWithCookie(h, method, path, `{`+prefix+fmt.Sprintf(related, number, project)+`}`, outsider)
+		return fmt.Sprint(w.Code, w.Body)
+	}
+	for _, r := range []struct{ method, path, prefix string }{
+		{"POST", "/api/items", `"title":"n","columnId":1,`},
+		{"PATCH", fmt.Sprintf("/api/items/%d", own.ID), ""},
+	} {
+		unknown := send(r.method, r.path, r.prefix, 9999, 1)
+		if !strings.HasPrefix(unknown, "400 ") {
+			t.Fatalf("%s with an unknown peer = %s, want 400", r.method, unknown)
+		}
+		if got := send(r.method, r.path, r.prefix, outsiderItem, 2); got != unknown {
+			t.Errorf("%s with a peer in another project = %s, want %s", r.method, got, unknown)
+		}
+	}
+	if w := requestWithCookie(h, "PATCH", fmt.Sprintf("/api/items/%d", own.ID), `{"projectId":2}`, outsider); w.Code != 400 || m.cards[own.ID].ProjectID != 1 {
+		t.Errorf("moving into another project = %d %s, project %d; want 400 and 1", w.Code, w.Body, m.cards[own.ID].ProjectID)
 	}
@@ -145,2 +210 @@ func TestRelatedPeerAddGetFailureReturns500(t *testing.T) {
 }
-
diff --git a/backend/internal/kanban/history_related_test.go b/backend/internal/kanban/history_related_test.go
new file mode 100644
index 00000000..5c9d7ef5
--- /dev/null
+++ b/backend/internal/kanban/history_related_test.go
@@ -0,0 +1,101 @@
+package kanban
+
+import (
+	"encoding/json"
+	"fmt"
+	"reflect"
+	"slices"
+	"testing"
+	"time"
+)
+
+func TestHistoryHidesRelatedItemsTheViewerCannotSee(t *testing.T) {
+	m, _, secret, allowed, _ := relatedACLFixture(t)
+	h := handler{repo: m}
+	member := m.withMemberProjects(m.users[1])
+	hidden := RelatedItem{Kind: relatedKindItem, Number: secret.Number, ProjectID: 1}
+	shown := RelatedItem{Kind: relatedKindItem, Number: allowed.Number, ProjectID: 1}
+	related := func(before, after []RelatedItem) HistoryChange {
+		return HistoryChange{Field: "relatedItems", Before: relatedItemsJSON(before), After: relatedItemsJSON(after)}
+	}
+	title := HistoryChange{Field: "title", Before: "a", After: "b"}
+	created := related(nil, []RelatedItem{hidden})
+	created.Before = ""
+	events := []HistoryEvent{
+		{ID: 1, Changes: []HistoryChange{related(nil, []RelatedItem{hidden})}},
+		{ID: 2, Changes: []HistoryChange{title, related([]RelatedItem{hidden}, nil)}},
+		{ID: 3, Changes: []HistoryChange{related([]RelatedItem{hidden}, []RelatedItem{hidden, shown})}},
+		{ID: 4, Changes: []HistoryChange{related([]RelatedItem{hidden}, nil)}, Note: "note"},
+		{ID: 5, Changes: []HistoryChange{{Field: "relatedItems", Before: "[]", After: "not JSON"}}},
+		{ID: 6, Changes: []HistoryChange{created}},
+		{ID: 7, Changes: []HistoryChange{}},
+	}
+	want := []HistoryEvent{
+		{ID: 2, Changes: []HistoryChange{title}},
+		{ID: 3, Changes: []HistoryChange{related(nil, []RelatedItem{shown})}},
+		{ID: 4, Changes: []HistoryChange{}, Note: "note"},
+		{ID: 6, Changes: []HistoryChange{{Field: "relatedItems", Before: "", After: "[]"}}},
+		{ID: 7, Changes: []HistoryChange{}},
+	}
+	got, err := h.historyForViewer(t.Context(), events, &member)
+	if err != nil || !reflect.DeepEqual(got, want) {
+		t.Errorf("as a member = %+v, %v\nwant %+v", got, err, want)
+	}
+
+	admin := m.withMemberProjects(m.users[0])
+	got, err = h.historyForViewer(t.Context(), events[:4], &admin)
+	if err != nil || !reflect.DeepEqual(got, events[:4]) {
+		t.Errorf("as an admin = %+v, %v\nwant %+v", got, err, events[:4])
+	}
+}
+
+func TestHistoryRouteHidesRelatedItemsMySQL(t *testing.T) {
+	r := MySQLRepository{DB: mysqlTestDB(t, "")}
+	mustInit(t, r)
+	member := apiKeyTestUser(t, r, "mem", RoleMember)
+	if _, err := r.AddProjectMember(t.Context(), 1, member.ID); err != nil {
+		t.Fatal(err)
+	}
+	other, err := r.CreateProject(t.Context(), "other")
+	if err != nil {
+		t.Fatal(err)
+	}
+	create := func(project int64, related ...RelatedItem) Item {
+		t.Helper()
+		it, err := r.CreateItem(t.Context(), ItemInput{ColumnID: 1, ProjectID: &project, Title: "x", RelatedItems: related})
+		if err != nil {
+			t.Fatal(err)
+		}
+		return it
+	}
+	peer := func(it Item) RelatedItem {
+		return RelatedItem{Kind: relatedKindItem, Number: it.Number, ProjectID: it.ProjectID}
+	}
+	create(other.ID) // so that the hidden number differs from the others
+	create(other.ID)
+	create(other.ID)
+	hidden, shown, trashed, closed := create(other.ID), create(1), create(1), create(1)
+	item := create(1, peer(hidden), peer(shown), peer(trashed), peer(closed))
+	mustExec(t, r.DB, fmt.Sprintf(`UPDATE items SET view_access='restricted' WHERE id=%d`, closed.ID))
+	mustExec(t, r.DB, fmt.Sprintf(`UPDATE items SET deleted_at=NOW(6) WHERE id IN (%d, %d)`, trashed.ID, closed.ID))
+	session, err := r.CreateSession(t.Context(), member.ID, time.Now().UTC())
+	if err != nil {
+		t.Fatal(err)
+	}
+	res := requestWithCookie(NewHandler(r), "GET", fmt.Sprintf("/api/items/by-number/%d/history?projectId=1", item.Number), "", session.ID)
+	var page HistoryPage
+	if err := json.Unmarshal(res.Body.Bytes(), &page); err != nil || res.Code != 200 {
+		t.Fatalf("= %d %s", res.Code, res.Body)
+	}
+	var got []RelatedItem
+	for _, e := range page.Events {
+		for _, c := range e.Changes {
+			if c.Field == "relatedItems" {
+				got = append(got, parseRelatedHistory(c.After)...)
+			}
+		}
+	}
+	if want := []RelatedItem{peer(shown), peer(trashed)}; !slices.Equal(got, want) {
+		t.Errorf("related items in the history = %+v, want %+v", got, want)
+	}
+}
````

- [ ] **Step 2: 失敗を確かめる**

Run: `cd backend && KANBAN_TEST_DSN=<テスト用 DB> go test ./internal/kanban/ -run 'Related|History'`
Expected: `withHiddenRelatedItems` などが無くてビルドに失敗する。

- [ ] **Step 3: 実装する**

````diff
diff --git a/backend/internal/kanban/history_handler.go b/backend/internal/kanban/history_handler.go
index 7e66eef6..f1d418f7 100644
--- a/backend/internal/kanban/history_handler.go
+++ b/backend/internal/kanban/history_handler.go
@@ -35,3 +35,4 @@ func (h handler) history(w http.ResponseWriter, r *http.Request) {
 	}
-	if _, _, ok := h.requireView(w, r, card); !ok {
+	_, viewer, ok := h.requireView(w, r, card)
+	if !ok {
 		return
@@ -43,2 +44,6 @@ func (h handler) history(w http.ResponseWriter, r *http.Request) {
 	}
+	if page.Events, err = h.historyForViewer(r.Context(), page.Events, viewer); err != nil {
+		fail(w, err)
+		return
+	}
 	reply(w, 200, page)
diff --git a/backend/internal/kanban/related_item_save.go b/backend/internal/kanban/related_item_save.go
new file mode 100644
index 00000000..3873bb82
--- /dev/null
+++ b/backend/internal/kanban/related_item_save.go
@@ -0,0 +1,77 @@
+package kanban
+
+import (
+	"errors"
+	"net/http"
+	"slices"
+)
+
+// relatedItemsToSave checks the peers a request adds to or removes from before, and returns the
+// list to store: sent, plus the peers of before the caller cannot see. Those were never shown to
+// the caller, so leaving them out of sent is not a request to remove them.
+//
+// A peer in a project the caller may not use is answered like one that does not exist.
+func (h handler) relatedItemsToSave(w http.ResponseWriter, r *http.Request, before, sent []RelatedItem) ([]RelatedItem, bool) {
+	pid := scopedProjectID(r.Context())
+	if !relatedWithinScope(pid, before) || !relatedWithinScope(pid, sent) {
+		reply(w, 403, map[string]string{"message": msgEditForbidden})
+		return nil, false
+	}
+	user, ok := requireUser(w, r)
+	if !ok {
+		return nil, false
+	}
+	peers, err := h.loadRelatedPeersForView(r.Context(), collectRelatedPeerKeys([]Item{{RelatedItems: before}}))
+	if err != nil {
+		fail(w, err)
+		return nil, false
+	}
+	shown := visibleRelatedItems(before, peers, &user)
+	known := relatedItemPeerSet(before)
+	for _, rel := range relatedItemPeersDiff(shown, sent) {
+		peer, err := h.repo.GetItemByNumber(r.Context(), rel.Number, rel.ProjectID)
+		if err != nil && !errors.Is(err, ErrNotFound) {
+			fail(w, err)
+			return nil, false
+		}
+		if err != nil || !user.canAccessProject(rel.ProjectID) {
+			key, _ := relatedItemPeerKey(rel)
+			if _, stored := known[key]; stored && user.canAccessProject(rel.ProjectID) {
+				continue // trashed after the caller read the item
+			}
+			fail(w, ErrRelatedItem)
+			return nil, false
+		}
+		st, err := h.loadItemACLState(r.Context(), peer)
+		if err != nil {
+			fail(w, err)
+			return nil, false
+		}
+		if !CanEdit(st, &user) {
+			reply(w, 403, map[string]string{"message": msgEditForbidden})
+			return nil, false
+		}
+	}
+	return withHiddenRelatedItems(before, shown, sent), true
+}
+
+// withHiddenRelatedItems puts the items of before that are not in shown back into sent, as near to
+// their old position as the length of sent allows.
+func withHiddenRelatedItems(before, shown, sent []RelatedItem) []RelatedItem {
+	visible, out := relatedItemPeerSet(shown), slices.Clone(sent)
+	taken := relatedItemPeerSet(sent)
+	for i, rel := range before {
+		key, isItem := relatedItemPeerKey(rel)
+		if !isItem {
+			continue
+		}
+		if _, ok := visible[key]; ok {
+			continue
+		}
+		if _, ok := taken[key]; ok {
+			continue
+		}
+		out = slices.Insert(out, min(i, len(out)), rel)
+	}
+	return out
+}
diff --git a/backend/internal/kanban/history_related.go b/backend/internal/kanban/history_related.go
new file mode 100644
index 00000000..edff0310
--- /dev/null
+++ b/backend/internal/kanban/history_related.go
@@ -0,0 +1,61 @@
+package kanban
+
+import (
+	"context"
+	"encoding/json"
+)
+
+// historyForViewer drops the related items the viewer cannot see from the recorded changes. A
+// change that then says nothing is dropped, and so is an event left without changes and note.
+// Related items in the trash stay: they were there when the change was made.
+func (h handler) historyForViewer(ctx context.Context, events []HistoryEvent, viewer *User) ([]HistoryEvent, error) {
+	// Each relatedItems change takes two entries: before, then after.
+	var lists []Item
+	for _, e := range events {
+		for _, c := range e.Changes {
+			if c.Field == "relatedItems" {
+				lists = append(lists, Item{RelatedItems: parseRelatedHistory(c.Before)}, Item{RelatedItems: parseRelatedHistory(c.After)})
+			}
+		}
+	}
+	if len(lists) == 0 {
+		return events, nil
+	}
+	if err := filterRelatedItemsByPeers(ctx, lists, viewer, h.loadRelatedPeersWithTrash); err != nil {
+		return nil, err
+	}
+	out := make([]HistoryEvent, 0, len(events))
+	next := 0
+	for _, e := range events {
+		changes := make([]HistoryChange, 0, len(e.Changes))
+		for _, c := range e.Changes {
+			if c.Field == "relatedItems" {
+				if c.Before != "" {
+					c.Before = relatedItemsJSON(lists[next].RelatedItems)
+				}
+				c.After = relatedItemsJSON(lists[next+1].RelatedItems)
+				next += 2
+				if c.Before == c.After {
+					continue
+				}
+			}
+			changes = append(changes, c)
+		}
+		if len(changes) == 0 && len(e.Changes) > 0 && e.Note == "" && e.EvidenceURL == "" {
+			continue
+		}
+		e.Changes = changes
+		out = append(out, e)
+	}
+	return out, nil
+}
+
+// parseRelatedHistory reads what relatedItemsJSON wrote. Imported history may hold any JSON: what
+// cannot be read is treated as empty, because it cannot be checked against the viewer.
+func parseRelatedHistory(s string) []RelatedItem {
+	var items []RelatedItem
+	if json.Unmarshal([]byte(s), &items) != nil {
+		return nil
+	}
+	return items
+}
````

- [ ] **Step 4: 通ることを確かめてコミット**

Run: Step 2 と同じ。Expected: すべて成功。`fix(api): 見えない関連アイテムを保存で消さず、履歴にも出さない`

### Task 4: 使用中のプロジェクトへの追従

**Files:**
- Create: `frontend/src/app/project-access.interceptor.ts`
- Create: `frontend/src/app/test/fake-project-server.ts`
- Modify: `frontend/src/app/api-board.ts`
- Modify: `frontend/src/app/api.ts`
- Modify: `frontend/src/app/app.config.ts`
- Modify: `frontend/src/app/backlog.ts`
- Modify: `frontend/src/app/board.ts`
- Modify: `frontend/src/app/item-detail.ts`
- Modify: `frontend/src/app/models.ts`
- Modify: `frontend/src/app/no-project.ts`
- Modify: `frontend/src/app/project-ai-chat.ts`
- Modify: `frontend/src/app/project-board-cache.ts`
- Modify: `frontend/src/app/project-session.ts`
- Test: `frontend/src/app/api-requests.spec.ts`
- Test: `frontend/src/app/backlog-project-switch.spec.ts`
- Test: `frontend/src/app/board-project-switch.spec.ts`
- Test: `frontend/src/app/item-detail-project.spec.ts`
- Test: `frontend/src/app/no-project.spec.ts`
- Test: `frontend/src/app/project-ai-chat.spec.ts`
- Test: `frontend/src/app/project-board-cache.spec.ts`
- Test: `frontend/src/app/project-session.spec.ts`
- Test: `frontend/src/app/project-access.interceptor.spec.ts`

**Interfaces:**
- Produces: `ProjectSession.followServer(id): boolean`、`recheck()`、`whenLoaded()`、`leave(id, userId)`、`ProjectBoardCache.retain(ids)`、`projectAccessInterceptor`

- [ ] **Step 1: テストを足す**

````diff
diff --git a/frontend/src/app/api-requests.spec.ts b/frontend/src/app/api-requests.spec.ts
index c0c97a5f..4e060aa9 100644
--- a/frontend/src/app/api-requests.spec.ts
+++ b/frontend/src/app/api-requests.spec.ts
@@ -62,2 +62,5 @@ const CALLS: Record<string, ((api: Api) => unknown)[]> = {
   reorderProjects: one((a) => a.reorderProjects([2, 1])),
+  listProjectMembers: one((a) => a.listProjectMembers(12)),
+  addProjectMember: one((a) => a.addProjectMember(12, 'n')),
+  removeProjectMember: one((a) => a.removeProjectMember(12, 8)),
   setColumnProjects: one((a) => a.setColumnProjects(12, [8])),
@@ -364,2 +367,5 @@ const EXPECTED: Record<string, string[]> = {
   reorderProjects: ['PUT /api/projects/order {"projectIds":[2,1]}'],
+  listProjectMembers: ['GET /api/projects/12/members'],
+  addProjectMember: ['POST /api/projects/12/members {"loginName":"n"}'],
+  removeProjectMember: ['DELETE /api/projects/12/members/8'],
   setColumnProjects: ['PUT /api/columns/12/projects {"projectIds":[8]}'],
diff --git a/frontend/src/app/backlog-project-switch.spec.ts b/frontend/src/app/backlog-project-switch.spec.ts
index ed9c9bcc..173bb7d3 100644
--- a/frontend/src/app/backlog-project-switch.spec.ts
+++ b/frontend/src/app/backlog-project-switch.spec.ts
@@ -9,2 +9,3 @@ import { ProjectBoardCache } from './project-board-cache';
 import { ProjectSession } from './project-session';
+import { ANSWER_MS, fakeProjectServer } from './test/fake-project-server';
 import { itemFixture } from './test/item-fixture';
@@ -303,2 +304,96 @@ describe('Backlog project switch', () => {
   });
+
+  it('follows a poll that names another project', async () => {
+    vi.useFakeTimers();
+    let active = 1;
+    const answer = () => ({ columns, items: [], settings: { cardLayout: 'pack', activeProjectId: active } });
+    TestBed.configureTestingModule({
+      imports: [Backlog],
+      providers: [
+        provideRouter([]),
+        {
+          provide: Api,
+          useValue: {
+            backlog: () => of({ items: [card(active, `P${active}`, active)] }),
+            board: () => of(answer()),
+            listProjects: () => of({ projects: [{ id: 2, name: '次', position: 1 }] }),
+            listLabels: () => of({ labels: [] }),
+            listFilter: () => of({ board: { query: '', statusIds: [] }, backlog: { query: '', statusIds: [] } }),
+          },
+        },
+      ],
+    });
+    const session = TestBed.inject(ProjectSession);
+    session.projects.set([{ id: 1, name: 'メイン', position: 0 }]);
+    session.bootstrapped.set(true);
+    const f = TestBed.createComponent(Backlog);
+    f.detectChanges();
+    await f.whenStable();
+    expect(f.componentInstance.items()[0].title).toBe('P1');
+
+    active = 2;
+    await vi.advanceTimersByTimeAsync(5000);
+    expect(session.activeId()).toBe(2);
+    expect(f.componentInstance.items()[0].title).toBe('P2');
+    expect(session.switching()).toBe(false);
+  });
+
+  describe('with answers that take time', () => {
+    async function open() {
+      vi.useFakeTimers();
+      const { server, api } = fakeProjectServer();
+      TestBed.configureTestingModule({
+        imports: [Backlog],
+        providers: [provideRouter([]), { provide: Api, useValue: api }],
+      });
+      const session = TestBed.inject(ProjectSession);
+      session.projects.set([1, 2, 3].map((id) => ({ id, name: `P${id}`, position: id })));
+      session.activeId.set(1);
+      session.bootstrapped.set(true);
+      const f = TestBed.createComponent(Backlog);
+      f.detectChanges();
+      await vi.advanceTimersByTimeAsync(ANSWER_MS);
+      const shown = () => [session.activeId(), f.componentInstance.items()[0]?.title];
+      expect(shown()).toEqual([1, 'P1']);
+      api.backlogConditional.mockClear();
+      return { server, api, session, shown };
+    }
+
+    it('moves with a later poll when the list could not be loaded', async () => {
+      const { server, api, shown } = await open();
+      server.active = 2;
+      server.listFails = true;
+      await vi.advanceTimersByTimeAsync(POLL_MS);
+      expect(api.listProjects).toHaveBeenCalledTimes(1);
+      expect(shown()).toEqual([1, 'P1']);
+
+      server.listFails = false;
+      await vi.advanceTimersByTimeAsync(POLL_MS + 3 * ANSWER_MS);
+      expect(shown()).toEqual([2, 'P2']);
+    });
+
+    it('drops a reload that already belongs to another project', async () => {
+      const { server, session, shown } = await open();
+      session.switchTo(2).subscribe();
+      await vi.advanceTimersByTimeAsync(ANSWER_MS); // saved; the reload is on its way
+      server.active = 3; // switched in another tab
+      await vi.advanceTimersByTimeAsync(ANSWER_MS);
+      expect(shown()).toEqual([2, 'P1']);
+      expect(TestBed.inject(ProjectBoardCache).getBacklog(2)).toBeUndefined();
+
+      await vi.advanceTimersByTimeAsync(5 * ANSWER_MS);
+      expect(shown()).toEqual([3, 'P3']);
+      expect(session.switching()).toBe(false);
+    });
+
+    it('ignores a poll answered while the user is switching', async () => {
+      const { server, api, session, shown } = await open();
+      server.revision++; // someone changed an item, so the poll gets a body and not a 304
+      while (!api.backlogConditional.mock.calls.length) await vi.advanceTimersByTimeAsync(ANSWER_MS);
+      session.switchTo(2).subscribe(); // the poll, still for project 1, is answered first
+      await vi.advanceTimersByTimeAsync(3 * ANSWER_MS);
+      expect(api.listProjects).not.toHaveBeenCalled();
+      expect(shown()).toEqual([2, 'P2']);
+    });
+  });
 });
diff --git a/frontend/src/app/board-project-switch.spec.ts b/frontend/src/app/board-project-switch.spec.ts
index 852c6021..45423745 100644
--- a/frontend/src/app/board-project-switch.spec.ts
+++ b/frontend/src/app/board-project-switch.spec.ts
@@ -10,2 +10,3 @@ import { ProjectBoardCache } from './project-board-cache';
 import { ProjectSession } from './project-session';
+import { ANSWER_MS, fakeProjectServer } from './test/fake-project-server';
 import { itemFixture } from './test/item-fixture';
@@ -362,2 +363,100 @@ describe('Board project switch', () => {
   });
+
+  it.each([
+    [2, [2, 'B']],
+    [0, [null, 'A']],
+  ])('follows a poll that names project %d', async (polled, expected) => {
+    vi.useFakeTimers();
+    let answer = boardFor(1, 'A');
+    const board = vi.fn(() => of(answer));
+    TestBed.configureTestingModule({
+      imports: [Board],
+      providers: [
+        provideRouter([]),
+        {
+          provide: Api,
+          useValue: {
+            board,
+            listProjects: () => of({ projects: [{ id: 2, name: '次', position: 1 }] }),
+            listCommandTemplates: () => of({ templates: [] }),
+            listItemCommandTemplatesByNumber: () => of({ templates: [] }),
+            listLabels: () => of({ labels: [] }),
+            listFilter: () => of({ board: { query: '', statusIds: [] }, backlog: { query: '', statusIds: [] } }),
+          },
+        },
+      ],
+    });
+    const session = TestBed.inject(ProjectSession);
+    session.projects.set([{ id: 1, name: 'メイン', position: 0 }]);
+    session.bootstrapped.set(true);
+    const f = TestBed.createComponent(Board);
+    f.detectChanges();
+    await f.whenStable();
+    const cache = TestBed.inject(ProjectBoardCache);
+
+    answer = { ...boardFor(2, 'B'), settings: { cardLayout: 'pack', activeProjectId: polled } };
+    await vi.advanceTimersByTimeAsync(POLL_MS);
+    expect([session.activeId(), f.componentInstance.data().items[0].title]).toEqual(expected);
+    expect(session.switching()).toBe(false);
+    expect(cache.getBoard(1)).toBeUndefined();
+  });
+
+  describe('with answers that take time', () => {
+    async function open() {
+      vi.useFakeTimers();
+      const { server, api } = fakeProjectServer();
+      TestBed.configureTestingModule({
+        imports: [Board],
+        providers: [provideRouter([]), { provide: Api, useValue: api }],
+      });
+      const session = TestBed.inject(ProjectSession);
+      session.projects.set([1, 2, 3].map((id) => ({ id, name: `P${id}`, position: id })));
+      session.activeId.set(1);
+      session.bootstrapped.set(true);
+      const f = TestBed.createComponent(Board);
+      f.detectChanges();
+      await vi.advanceTimersByTimeAsync(ANSWER_MS);
+      const shown = () => [session.activeId(), f.componentInstance.data().items[0]?.title];
+      expect(shown()).toEqual([1, 'P1']);
+      api.boardConditional.mockClear();
+      return { server, api, session, shown };
+    }
+
+    it('moves with a later poll when the list could not be loaded', async () => {
+      const { server, api, shown } = await open();
+      server.active = 2;
+      server.listFails = true;
+      await vi.advanceTimersByTimeAsync(POLL_MS);
+      expect(api.listProjects).toHaveBeenCalledTimes(1);
+      expect(shown()).toEqual([1, 'P1']);
+
+      server.listFails = false;
+      await vi.advanceTimersByTimeAsync(POLL_MS + 3 * ANSWER_MS);
+      expect(shown()).toEqual([2, 'P2']);
+    });
+
+    it('drops a reload that already belongs to another project', async () => {
+      const { server, session, shown } = await open();
+      session.switchTo(2).subscribe();
+      await vi.advanceTimersByTimeAsync(ANSWER_MS); // saved; the reload is on its way
+      server.active = 3; // switched in another tab
+      await vi.advanceTimersByTimeAsync(ANSWER_MS);
+      expect(shown()).toEqual([2, 'P1']);
+      expect(TestBed.inject(ProjectBoardCache).getBoard(2)).toBeUndefined();
+
+      await vi.advanceTimersByTimeAsync(5 * ANSWER_MS);
+      expect(shown()).toEqual([3, 'P3']);
+      expect(session.switching()).toBe(false);
+    });
+
+    it('ignores a poll answered while the user is switching', async () => {
+      const { server, api, session, shown } = await open();
+      server.revision++; // someone changed an item, so the poll gets a body and not a 304
+      while (!api.boardConditional.mock.calls.length) await vi.advanceTimersByTimeAsync(ANSWER_MS);
+      session.switchTo(2).subscribe(); // the poll, still for project 1, is answered first
+      await vi.advanceTimersByTimeAsync(3 * ANSWER_MS);
+      expect(api.listProjects).not.toHaveBeenCalled();
+      expect(shown()).toEqual([2, 'P2']);
+    });
+  });
 });
diff --git a/frontend/src/app/item-detail-project.spec.ts b/frontend/src/app/item-detail-project.spec.ts
index 47dad76d..773c7f27 100644
--- a/frontend/src/app/item-detail-project.spec.ts
+++ b/frontend/src/app/item-detail-project.spec.ts
@@ -28,3 +28,2 @@ function card(projectId: number): Item {
 
-
 const testUser = {
@@ -230,2 +229,20 @@ describe('ItemDetail project move', () => {
   });
+
+  it('waits for the project list, and sends no switch when there is no project', () => {
+    api.itemByNumber.mockReturnValue(throwError(() => ({ error: { message: '見つかりません' } })));
+    const projects = new Subject<{ projects: [] }>();
+    Object.assign(api, { listProjects: () => projects });
+    query.next(convertToParamMap({ project: '2' }));
+    const session = TestBed.inject(ProjectSession);
+    session.load();
+    const f = TestBed.createComponent(ItemDetail);
+    f.detectChanges();
+    expect(api.itemByNumber).not.toHaveBeenCalled();
+    projects.next({ projects: [] });
+    projects.complete();
+    expect(api.patchBoardSettings).not.toHaveBeenCalled();
+    expect(api.itemByNumber).toHaveBeenCalledWith(3, 2);
+    expect(f.componentInstance.error()).toBe('見つかりません');
+    expect(f.componentInstance.loading()).toBe(false);
+  });
 });
diff --git a/frontend/src/app/no-project.spec.ts b/frontend/src/app/no-project.spec.ts
index 0c5b97f8..53993c62 100644
--- a/frontend/src/app/no-project.spec.ts
+++ b/frontend/src/app/no-project.spec.ts
@@ -162,2 +162,26 @@ describe('no project', () => {
 
+  it('takes the focus the removed screen had, but not from elsewhere', async () => {
+    document.body.append(f.nativeElement);
+    try {
+      session.projects.set([main]);
+      session.bootstrapped.set(true);
+      await open('/backlog');
+      session.syncActiveFromBoard(0);
+      f.detectChanges();
+      await f.whenStable();
+      expect(document.activeElement?.textContent).toBe('プロジェクトがありません。');
+
+      session.projects.set([main]);
+      f.detectChanges();
+      const trigger = f.nativeElement.querySelector('.sidebar-toggle') as HTMLElement;
+      trigger.focus();
+      session.syncActiveFromBoard(0);
+      f.detectChanges();
+      await f.whenStable();
+      expect(document.activeElement).toBe(trigger);
+    } finally {
+      f.nativeElement.remove();
+    }
+  });
+
   it('still asks the sprint detail before leaving while its screen is there', async () => {
diff --git a/frontend/src/app/project-ai-chat.spec.ts b/frontend/src/app/project-ai-chat.spec.ts
index 938e12e8..24546f88 100644
--- a/frontend/src/app/project-ai-chat.spec.ts
+++ b/frontend/src/app/project-ai-chat.spec.ts
@@ -181,2 +181,3 @@ function setup(
   const activeId = signal<number | null>(1);
+  const recheckIfRefused = vi.fn();
   const stubs = {
@@ -207,3 +208,3 @@ function setup(
       { provide: AuthSession, useValue: { user, isAdmin: () => false } },
-      { provide: ProjectSession, useValue: { activeId } },
+      { provide: ProjectSession, useValue: { activeId, recheckIfRefused } },
     ],
@@ -223,3 +224,3 @@ function setup(
   f.detectChanges();
-  return { f, c, user, activeId, api: stubs, shown, sendingEvents };
+  return { f, c, user, activeId, recheckIfRefused, api: stubs, shown, sendingEvents };
 }
@@ -1560,2 +1561,12 @@ describe('ProjectAiChat', () => {
 
+    it('tells the session when the project refuses the message', () => {
+      const refused = { status: 404, error: { message: '見つかりません。' } };
+      const { c, recheckIfRefused } = setup({
+        postProjectAIChat: vi.fn(() => throwError(() => refused)),
+      });
+      c.draft.set('hi');
+      c.send();
+      expect(recheckIfRefused.mock.calls).toEqual([[1, 404]]);
+    });
+
     it('drops the error, but ends sending, when another conversation is shown by then', () => {
diff --git a/frontend/src/app/project-board-cache.spec.ts b/frontend/src/app/project-board-cache.spec.ts
index 4373bca7..4ba38ede 100644
--- a/frontend/src/app/project-board-cache.spec.ts
+++ b/frontend/src/app/project-board-cache.spec.ts
@@ -456,2 +456,22 @@ describe('ProjectBoardCache', () => {
   });
+
+  it('retain drops the snapshots of other projects, also from a refresh in flight', () => {
+    const cache = new ProjectBoardCache();
+    for (const id of [1, 2]) {
+      cache.putBoard(id, [item(id, id)], cols);
+      cache.putBacklog(id, [item(id, id)], cols);
+    }
+    const held = new Subject<{ items: Item[]; columns: Column[] }>();
+    cache.refreshOthers({ board: () => held } as unknown as Api, fetcher, 2, [1]);
+    cache.retain([2]);
+    held.next({ items: [item(9, 1)], columns: cols });
+    held.complete();
+    expect([cache.getBoard(1), cache.getBacklog(1), cache.getBacklogView(1)]).toEqual([
+      undefined,
+      undefined,
+      undefined,
+    ]);
+    expect(cache.getBoard(2)).toHaveLength(1);
+    expect(cache.getBacklogView(2)?.items).toHaveLength(1);
+  });
 });
diff --git a/frontend/src/app/project-session.spec.ts b/frontend/src/app/project-session.spec.ts
index b18c9ab1..594ebba5 100644
--- a/frontend/src/app/project-session.spec.ts
+++ b/frontend/src/app/project-session.spec.ts
@@ -6,2 +6,3 @@ import { ProjectSession, PROJECT_NAME_REQUIRED } from './project-session';
 import type { Project } from './models';
+import { ProjectBoardCache } from './project-board-cache';
 
@@ -473,2 +474,199 @@ describe('ProjectSession', () => {
   });
+
+  describe('when the server moved to another project', () => {
+    const other = { id: 3, name: '別', position: 2 };
+    let reloaded: number[];
+
+    beforeEach(() => {
+      session.load();
+      flushLoad(1);
+      reloaded = [];
+      session.onSwitched((id) => reloaded.push(id));
+    });
+
+    function flush(projects: Project[], activeProjectId: number) {
+      http.expectOne('/api/projects').flush({ projects });
+      http
+        .expectOne('/api/board/meta')
+        .flush({ columns: [], settings: { cardLayout: 'pack', activeProjectId } });
+    }
+
+    it('follows it, drops the lost project and reloads the screen', () => {
+      const cache = TestBed.inject(ProjectBoardCache);
+      cache.putBoard(1, [], [{ id: 1, name: 'Todo', position: 0 }]);
+      session.error.set('前の失敗');
+      expect(session.followServer(3)).toBe(true);
+      expect(session.followServer(3)).toBe(true); // the next poll: no second request
+      flush([next, other], 3);
+      expect(session.projects().map((p) => p.id)).toEqual([2, 3]);
+      expect(session.activeId()).toBe(3);
+      expect(reloaded).toEqual([3]);
+      expect(session.switching()).toBe(true);
+      expect(cache.getBoard(1)).toBeUndefined();
+      expect(session.error()).toBe('前の失敗');
+    });
+
+    it('does nothing for the same project, a missing id or a deep-link view', () => {
+      expect([session.followServer(1), session.followServer(undefined)]).toEqual([false, false]);
+      session.viewFromDeepLink(2);
+      session.endSwitch();
+      expect(session.followServer(1)).toBe(false);
+    });
+
+    it('becomes empty at once for 0, also in a deep-link view', () => {
+      session.viewFromDeepLink(2);
+      expect(session.followServer(0)).toBe(true);
+      expect(session.hasNoProjects()).toBe(true);
+      expect(session.switching()).toBe(false);
+    });
+
+    it('leaves a deep-link view of a project that is gone', () => {
+      session.viewFromDeepLink(2);
+      session.endSwitch();
+      session.recheck();
+      flush([main], 1);
+      expect(session.activeId()).toBe(1);
+      expect(session.ephemeralActiveView()).toBe(false);
+      expect(reloaded).toEqual([2, 1]);
+    });
+
+    it('keeps a deep-link view while its project is still there', () => {
+      session.viewFromDeepLink(2);
+      session.endSwitch();
+      session.recheck();
+      flush([main, next], 1);
+      expect(session.activeId()).toBe(2);
+      expect(reloaded).toEqual([2]);
+    });
+
+    it.each([
+      [1, 404, true],
+      [1, 400, true],
+      [2, 404, false],
+      [null, 404, false],
+      [1, 403, false],
+      [1, 500, false],
+    ])('a request for project %s answered %d: looks again = %s', (project, status, again) => {
+      session.recheckIfRefused(project, status);
+      expect(http.match('/api/projects')).toHaveLength(again ? 1 : 0);
+      http.match('/api/board/meta');
+    });
+
+    it('takes a listed project when the meta still names the lost one', () => {
+      session.recheck();
+      flush([next, other], 1);
+      expect(session.activeId()).toBe(2);
+    });
+
+    it('tries again after a silent failure', () => {
+      session.followServer(2);
+      http.expectOne('/api/projects').flush({}, { status: 500, statusText: 'x' });
+      http.expectOne('/api/board/meta');
+      expect(session.error()).toBe('');
+      expect(session.activeId()).toBe(1);
+      session.followServer(2);
+      flush([main, next], 2);
+      expect(session.activeId()).toBe(2);
+    });
+
+    it('loads the list again when a board names a project that is not in it', () => {
+      session.syncActiveFromBoard(3);
+      flush([main, next, other], 3);
+      expect(session.projects().map((p) => p.id)).toEqual([1, 2, 3]);
+      expect(session.activeId()).toBe(3);
+    });
+
+    it('loads the list again when a board that was just opened names another project', () => {
+      session.syncActiveFromBoard(2);
+      flush([next, other], 2);
+      expect(session.projects().map((p) => p.id)).toEqual([2, 3]);
+      expect(session.activeId()).toBe(2);
+      expect(reloaded).toEqual([]); // the board already shows project 2
+      session.syncActiveFromBoard(2);
+      http.expectNone('/api/projects');
+    });
+
+    it('does not move while the user is switching', () => {
+      session.recheck();
+      session.switchTo(2).subscribe();
+      flush([main, next], 1);
+      expect(session.activeId()).toBe(2);
+      http
+        .expectOne('/api/board/settings')
+        .flush({ settings: { cardLayout: 'pack', activeProjectId: 2 } });
+      flush([main, next], 2);
+      expect(session.activeId()).toBe(2);
+      expect(reloaded).toEqual([2]);
+    });
+
+    it('does not undo a switch that ended before a slow answer', () => {
+      session.recheck();
+      const [list, meta] = [http.expectOne('/api/projects'), http.expectOne('/api/board/meta')];
+      session.switchTo(2).subscribe();
+      http
+        .expectOne('/api/board/settings')
+        .flush({ settings: { cardLayout: 'pack', activeProjectId: 2 } });
+      session.endSwitch();
+      list.flush({ projects: [main, next] });
+      meta.flush({ columns: [], settings: { cardLayout: 'pack', activeProjectId: 1 } });
+      expect(session.activeId()).toBe(2);
+      flush([main, next], 2); // asked again, now for the state after the switch
+      expect(session.activeId()).toBe(2);
+      expect(reloaded).toEqual([2]);
+    });
+
+    it('does not drop a project created before a slow answer', () => {
+      session.recheck();
+      const [list, meta] = [http.expectOne('/api/projects'), http.expectOne('/api/board/meta')];
+      session.create('別').subscribe();
+      http.expectOne({ method: 'POST', url: '/api/projects' }).flush(other);
+      list.flush({ projects: [main, next] });
+      meta.flush({ columns: [], settings: { cardLayout: 'pack', activeProjectId: 1 } });
+      expect(session.projects().map((p) => p.id)).toEqual([1, 2, 3]);
+      flush([main, next, other], 1);
+      expect(session.projects().map((p) => p.id)).toEqual([1, 2, 3]);
+    });
+
+    it('loads everything again after leaving', () => {
+      session.leave(1, 9).subscribe();
+      expect(session.mutating()).toBe(true);
+      http.expectOne({ method: 'DELETE', url: '/api/projects/1/members/9' }).flush(null);
+      expect(session.mutating()).toBe(false);
+      flush([next], 2);
+      expect(session.activeId()).toBe(2);
+      expect(reloaded).toEqual([2]);
+    });
+
+    it('stays when leaving fails', () => {
+      let message = '';
+      session.leave(1, 9).subscribe({ error: (e) => (message = e.error.message) });
+      http
+        .expectOne('/api/projects/1/members/9')
+        .flush({ message: 'だめ' }, { status: 400, statusText: 'x' });
+      expect(message).toBe('だめ');
+      expect(session.mutating()).toBe(false);
+      expect(session.projects()).toHaveLength(2);
+    });
+
+    it('is empty when no project is left after a delete', () => {
+      session.delete(1);
+      http.expectOne('/api/projects/1').flush(null);
+      http
+        .expectOne('/api/board/meta')
+        .flush({ columns: [], settings: { cardLayout: 'pack', activeProjectId: 0 } });
+      expect(session.hasNoProjects()).toBe(true);
+      expect([session.mutating(), session.switching()]).toEqual([false, false]);
+    });
+  });
+
+  it('whenLoaded waits for a load in progress, also one that fails', () => {
+    const seen: string[] = [];
+    session.whenLoaded().subscribe(() => seen.push('idle'));
+    session.load();
+    session.whenLoaded().subscribe(() => seen.push('loaded'));
+    expect(seen).toEqual(['idle']);
+    http.expectOne('/api/board/meta');
+    http.expectOne('/api/projects').flush({}, { status: 500, statusText: 'x' });
+    expect(seen).toEqual(['idle', 'loaded']);
+  });
 });
diff --git a/frontend/src/app/project-access.interceptor.spec.ts b/frontend/src/app/project-access.interceptor.spec.ts
new file mode 100644
index 00000000..fdf63088
--- /dev/null
+++ b/frontend/src/app/project-access.interceptor.spec.ts
@@ -0,0 +1,64 @@
+import { HttpClient, HttpRequest, provideHttpClient, withInterceptors } from '@angular/common/http';
+import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
+import { TestBed } from '@angular/core/testing';
+import { beforeEach, describe, expect, it, vi } from 'vitest';
+import { appConfig } from './app.config';
+import { projectAccessInterceptor, requestedProjectId } from './project-access.interceptor';
+import { ProjectSession } from './project-session';
+
+describe('projectAccessInterceptor', () => {
+  const recheckIfRefused = vi.fn();
+
+  beforeEach(() => {
+    recheckIfRefused.mockClear();
+    TestBed.configureTestingModule({
+      providers: [
+        provideHttpClient(withInterceptors([projectAccessInterceptor])),
+        provideHttpClientTesting(),
+        { provide: ProjectSession, useValue: { recheckIfRefused } },
+      ],
+    });
+  });
+
+  it.each([
+    ['/api/projects/7/roadmap', 404, 7],
+    ['/api/projects/70', 404, 70],
+    ['/api/sprints?projectId=7', 400, 7],
+    ['/api/projects/7/roadmap', 500, 7],
+    ['/api/items/7', 404, null],
+    ['/api/projects', 404, null],
+  ])('%s answered %d: tells the session about project %s', (path, status, project) => {
+    const [url, query] = path.split('?');
+    const params = Object.fromEntries(new URLSearchParams(query));
+    let failed = 0;
+    TestBed.inject(HttpClient)
+      .get(url, { params })
+      .subscribe({ error: (e) => (failed = e.status) });
+    TestBed.inject(HttpTestingController).expectOne(path).flush(null, { status, statusText: 'x' });
+    expect(failed).toBe(status);
+    expect(recheckIfRefused.mock.calls).toEqual([[project, status]]);
+  });
+
+  it('finds a project written into the URL', () => {
+    const url = '/api/item-titles?projectId=7&numbers=1';
+    expect(requestedProjectId(new HttpRequest('GET', url))).toBe(7);
+  });
+
+  it('is part of the app', () => {
+    TestBed.resetTestingModule();
+    TestBed.configureTestingModule({
+      providers: [
+        ...appConfig.providers,
+        provideHttpClientTesting(),
+        { provide: ProjectSession, useValue: { recheckIfRefused } },
+      ],
+    });
+    TestBed.inject(HttpClient)
+      .get('/api/projects/7/roadmap')
+      .subscribe({ error: () => undefined });
+    TestBed.inject(HttpTestingController)
+      .expectOne('/api/projects/7/roadmap')
+      .flush(null, { status: 404, statusText: 'x' });
+    expect(recheckIfRefused.mock.calls).toEqual([[7, 404]]);
+  });
+});
````

- [ ] **Step 2: 失敗を確かめる**

Run: `cd frontend && npx ng test --watch=false --include='src/app/*project*.spec.ts' --include='src/app/api-requests.spec.ts'`
Expected: `followServer` などが無くてビルドに失敗する。

- [ ] **Step 3: 実装する**

````diff
diff --git a/frontend/src/app/api-board.ts b/frontend/src/app/api-board.ts
index 22c94f1c..552cb520 100644
--- a/frontend/src/app/api-board.ts
+++ b/frontend/src/app/api-board.ts
@@ -13,2 +13,3 @@ import {
   Project,
+  ProjectMember,
   RoadmapEdit,
@@ -87,2 +88,11 @@ export function boardApi(http: HttpClient) {
     },
+    listProjectMembers(id: number) {
+      return http.get<{ members: ProjectMember[] }>(`/api/projects/${id}/members`);
+    },
+    addProjectMember(id: number, loginName: string) {
+      return http.post<ProjectMember>(`/api/projects/${id}/members`, { loginName });
+    },
+    removeProjectMember(id: number, userId: number) {
+      return http.delete<void>(`/api/projects/${id}/members/${userId}`);
+    },
     setColumnProjects(id: number, projectIds: number[]) {
diff --git a/frontend/src/app/api.ts b/frontend/src/app/api.ts
index 33eac021..11981ed0 100644
--- a/frontend/src/app/api.ts
+++ b/frontend/src/app/api.ts
@@ -71,2 +71,5 @@ export class Api {
   readonly reorderProjects = this.boardArea.reorderProjects;
+  readonly listProjectMembers = this.boardArea.listProjectMembers;
+  readonly addProjectMember = this.boardArea.addProjectMember;
+  readonly removeProjectMember = this.boardArea.removeProjectMember;
   readonly setColumnProjects = this.boardArea.setColumnProjects;
diff --git a/frontend/src/app/app.config.ts b/frontend/src/app/app.config.ts
index 9c8dea76..3174b11a 100644
--- a/frontend/src/app/app.config.ts
+++ b/frontend/src/app/app.config.ts
@@ -6,2 +6,3 @@ import { credentialsInterceptor } from './credentials.interceptor';
 import { apiWriteInterceptor } from './api-write.interceptor';
+import { projectAccessInterceptor } from './project-access.interceptor';
 import { ProjectUrlSerializer } from './project-url-serializer';
@@ -13,3 +14,6 @@ export const appConfig: ApplicationConfig = {
     { provide: UrlSerializer, useClass: ProjectUrlSerializer },
-    provideHttpClient(withXhr(), withInterceptors([credentialsInterceptor, apiWriteInterceptor])),
+    provideHttpClient(
+      withXhr(),
+      withInterceptors([credentialsInterceptor, apiWriteInterceptor, projectAccessInterceptor]),
+    ),
   ],
diff --git a/frontend/src/app/backlog.ts b/frontend/src/app/backlog.ts
index 7008d753..130a67b7 100644
--- a/frontend/src/app/backlog.ts
+++ b/frontend/src/app/backlog.ts
@@ -22,3 +22,13 @@ import { Location } from '@angular/common';
 import { Router, RouterLink } from '@angular/router';
-import { EMPTY, Observable, Subscription, finalize, forkJoin, map, mergeMap, tap } from 'rxjs';
+import {
+  EMPTY,
+  Observable,
+  Subscription,
+  filter,
+  finalize,
+  forkJoin,
+  map,
+  mergeMap,
+  tap,
+} from 'rxjs';
 import { mergeBacklogBoardPoll } from './backlog-board-poll';
@@ -383,2 +393,5 @@ export class Backlog implements OnInit {
     }).pipe(
+      filter(
+        ({ board }) => !this.projectSession.switching() && !this.belongsToAnotherProject(board),
+      ),
       tap(({ backlog, board }) => this.rememberEtagsFromOk(backlog, board)),
@@ -402,2 +415,9 @@ export class Backlog implements OnInit {
 
+  private belongsToAnotherProject(board: ConditionalGetResult<BoardMeta>): boolean {
+    return (
+      board.status === 'ok' &&
+      this.projectSession.followServer(board.body.settings?.activeProjectId)
+    );
+  }
+
   private rememberEtagsFromOk(
@@ -442,2 +462,3 @@ export class Backlog implements OnInit {
           if (backlog.status !== 'ok' || board.status !== 'ok') return;
+          if (this.belongsToAnotherProject(board)) return;
           this.rememberEtagsFromOk(backlog, board);
diff --git a/frontend/src/app/board.ts b/frontend/src/app/board.ts
index c11f8d3a..b2b3c99a 100644
--- a/frontend/src/app/board.ts
+++ b/frontend/src/app/board.ts
@@ -379,3 +379,2 @@ export class Board implements OnInit {
         if (sameJson(this.data(), d)) return;
-        // Do not sync activeProjectId from poll — only initial load / post-switch reload.
         this.data.set(d);
@@ -447,2 +446,7 @@ export class Board implements OnInit {
       ),
+      filter(
+        (r) =>
+          !this.projectSession.switching() &&
+          !this.projectSession.followServer(r.body.settings?.activeProjectId),
+      ),
       tap((r) => {
@@ -583,2 +587,3 @@ export class Board implements OnInit {
           if (r.status !== 'ok') return;
+          if (this.projectSession.followServer(r.body.settings?.activeProjectId)) return;
           if (r.etag) this.boardEtags.set(key, r.etag);
diff --git a/frontend/src/app/item-detail.ts b/frontend/src/app/item-detail.ts
index aaaccdb4..3bc40603 100644
--- a/frontend/src/app/item-detail.ts
+++ b/frontend/src/app/item-detail.ts
@@ -26,4 +26,6 @@ import { CdkDrag, CdkDragDrop, CdkDragHandle, CdkDropList } from '@angular/cdk/d
 import {
+  Observable,
   catchError,
   combineLatest,
+  defer,
   EMPTY,
@@ -586,3 +588,19 @@ export class ItemDetail implements OnInit {
       );
-    if (projectId > 0 && projectId !== this.projectSession.activeId()) {
+    return this.projectSession.whenLoaded().pipe(
+      switchMap(() =>
+        this.withProjectShown(
+          projectId,
+          defer(() => settleLoad(load$())),
+        ),
+      ),
+    );
+  }
+
+  /** Switch to the item's project first when another one is shown. */
+  private withProjectShown<T>(projectId: number, load: Observable<T>): Observable<T> {
+    if (
+      projectId > 0 &&
+      projectId !== this.projectSession.activeId() &&
+      !this.projectSession.hasNoProjects() // the switch could only fail
+    ) {
       // Temporary listener so switchTo keeps switching until endSwitch (L-037).
@@ -591,3 +609,3 @@ export class ItemDetail implements OnInit {
       return this.projectSession.switchTo(projectId).pipe(
-        switchMap(() => settleLoad(load$())),
+        switchMap(() => load),
         catchError((error) => {
@@ -605,3 +623,3 @@ export class ItemDetail implements OnInit {
     }
-    return settleLoad(load$());
+    return load;
   }
diff --git a/frontend/src/app/models.ts b/frontend/src/app/models.ts
index 2fb545f4..68326ee2 100644
--- a/frontend/src/app/models.ts
+++ b/frontend/src/app/models.ts
@@ -30,2 +30,4 @@ export interface Project {
   repositoryUrl?: string | null;
+  /** 参加者の管理と削除ができるか（作成者と管理者） */
+  canManage?: boolean;
   createdAt?: string;
@@ -34,2 +36,9 @@ export interface Project {
 
+export interface ProjectMember {
+  id: number;
+  loginName: string;
+  displayName: string;
+  isCreator: boolean;
+}
+
 export interface SecurityAuditEvent {
diff --git a/frontend/src/app/no-project.ts b/frontend/src/app/no-project.ts
index 72111d59..852d56e7 100644
--- a/frontend/src/app/no-project.ts
+++ b/frontend/src/app/no-project.ts
@@ -1,2 +1,8 @@
-import { ChangeDetectionStrategy, Component } from '@angular/core';
+import {
+  ChangeDetectionStrategy,
+  Component,
+  ElementRef,
+  afterNextRender,
+  viewChild,
+} from '@angular/core';
 import { RouterLink } from '@angular/router';
@@ -11,3 +17,3 @@ import { RouterLink } from '@angular/router';
       <div class="state-panel">
-        <h1>プロジェクトがありません。</h1>
+        <h1 #heading tabindex="-1">プロジェクトがありません。</h1>
         <a routerLink="/projects">プロジェクトを追加する</a>
@@ -21,4 +27,17 @@ import { RouterLink } from '@angular/router';
     }
+    h1:focus {
+      outline: none;
+    }
   `,
 })
-export class NoProject {}
+export class NoProject {
+  private readonly heading = viewChild.required<ElementRef<HTMLElement>>('heading');
+
+  constructor() {
+    afterNextRender(() => {
+      // The screen it replaces took the focus with it. Moving it here also gets the heading read out.
+      const focused = document.activeElement;
+      if (!focused || focused === document.body) this.heading().nativeElement.focus();
+    });
+  }
+}
diff --git a/frontend/src/app/project-ai-chat.ts b/frontend/src/app/project-ai-chat.ts
index 9cd2ca32..066f1477 100644
--- a/frontend/src/app/project-ai-chat.ts
+++ b/frontend/src/app/project-ai-chat.ts
@@ -35,2 +35,3 @@ import { errorMessage, isNotFound } from './api-error';
 import { AuthSession } from './auth-session';
+import { ProjectSession } from './project-session';
 import { blockedReason, isComposeBlocked, isLowRemaining } from './ai-credits-state';
@@ -146,2 +147,3 @@ export class ProjectAiChat implements OnChanges {
   private readonly auth = inject(AuthSession);
+  private readonly projectSession = inject(ProjectSession);
   private readonly inputRef = viewChild<ElementRef<HTMLTextAreaElement>>('messageInput');
@@ -926,2 +928,7 @@ export class ProjectAiChat implements OnChanges {
             this.onSendFailed(job.sentTo, err);
+            // The stream uses fetch, so projectAccessInterceptor does not see it.
+            this.projectSession.recheckIfRefused(
+              scope.projectId,
+              (err as { status?: number }).status ?? 0,
+            );
             this.drainSendQueue();
diff --git a/frontend/src/app/project-board-cache.ts b/frontend/src/app/project-board-cache.ts
index c102fade..6ff73486 100644
--- a/frontend/src/app/project-board-cache.ts
+++ b/frontend/src/app/project-board-cache.ts
@@ -59,2 +59,18 @@ export class ProjectBoardCache {
 
+  /** Drop the snapshots of every project that is not in projectIds. */
+  retain(projectIds: readonly number[]): void {
+    const kept = new Set(projectIds);
+    let changed = false;
+    for (const id of new Set([...this.boardSnapshots.keys(), ...this.backlogItems.keys()])) {
+      if (kept.has(id)) continue;
+      this.boardSnapshots.delete(id);
+      this.backlogItems.delete(id);
+      this.backlogColumns.delete(id);
+      this.snapshotEtag.delete(id);
+      this.bumpBoardWriteGen(id); // a refresh in flight must not put it back
+      changed = true;
+    }
+    if (changed) this.bumpRevision();
+  }
+
   /** Reflect a renamed/recolored label across every cached board/backlog snapshot. */
diff --git a/frontend/src/app/project-session.ts b/frontend/src/app/project-session.ts
index b8d29828..b52301e4 100644
--- a/frontend/src/app/project-session.ts
+++ b/frontend/src/app/project-session.ts
@@ -1,4 +1,4 @@
 import { Injectable, computed, inject, signal } from '@angular/core';
-import { defer, EMPTY, Observable, Subject, forkJoin, throwError } from 'rxjs';
-import { catchError, map, tap } from 'rxjs';
+import { BehaviorSubject, defer, EMPTY, Observable, Subject, forkJoin, throwError } from 'rxjs';
+import { catchError, filter, map, take, tap } from 'rxjs';
 import { Api } from './api';
@@ -8,2 +8,3 @@ import { fetchBoardMeta } from './conditional-get';
 import { Project } from './models';
+import { ProjectBoardCache } from './project-board-cache';
 
@@ -42,2 +43,3 @@ export class ProjectSession {
   private readonly api = inject(Api);
+  private readonly boardCache = inject(ProjectBoardCache);
   readonly projects = signal<Project[]>([]);
@@ -67,2 +69,3 @@ export class ProjectSession {
   private loadGeneration = 0;
+  private readonly loading$ = new BehaviorSubject(false);
 
@@ -71,2 +74,3 @@ export class ProjectSession {
     this.loadGeneration++;
+    this.loading$.next(false);
     this.projects.set([]);
@@ -99,3 +103,8 @@ export class ProjectSession {
     if (next != null) {
+      const previous = this.activeId();
       this.activeId.set(next);
+      // Moved by the server: the user may have been removed from the previous project.
+      const moved = previous != null && previous !== next;
+      const list = this.projects();
+      if (moved || (list.length > 0 && !list.some((p) => p.id === next))) this.recheck();
       return;
@@ -109,2 +118,3 @@ export class ProjectSession {
   private enterNoProjects(): void {
+    this.boardCache.retain([]);
     this.projects.set([]);
@@ -116,4 +126,57 @@ export class ProjectSession {
 
+  /**
+   * Compare the active project named by a board answer with the one on screen, and move there when
+   * they differ: the user was removed from the project, or switched in another tab. Returns true
+   * when the answer belongs to another project than the one on screen, so the caller must drop it
+   * (with its ETag, or the next poll would get a 304 and never learn of the move).
+   */
+  followServer(activeProjectId: unknown): boolean {
+    if (activeProjectId === 0) {
+      this.enterNoProjects();
+      return true;
+    }
+    if (this.ephemeralActiveView()) return false;
+    const next = parseActiveProjectId(activeProjectId);
+    const current = this.activeId();
+    if (next == null || current == null || next === current) return false;
+    this.recheck();
+    return true;
+  }
+
+  /**
+   * Load again after a sign that the list or the active project is out of date. Silent: messages on
+   * screen stay, and a failure is left to the next sign.
+   */
+  recheck(): void {
+    if (this.bootstrapped() && !this.loading$.value) this.fetchWorkspace(true);
+  }
+
+  /**
+   * Look at the list again when a request naming the project on screen failed the way a project the
+   * user was removed from does: 404, or 400 where the project is a parameter. Both also have other
+   * causes, and then the list just stays the same.
+   */
+  recheckIfRefused(projectId: number | null, status: number): void {
+    if (projectId != null && projectId === this.activeId() && (status === 404 || status === 400)) {
+      this.recheck();
+    }
+  }
+
+  /** Emits once, at once or when the load in progress has ended (even if it failed). */
+  whenLoaded(): Observable<void> {
+    return this.loading$.pipe(
+      filter((loading) => !loading),
+      take(1),
+      map(() => undefined),
+    );
+  }
+
   load(): void {
+    this.fetchWorkspace(false);
+  }
+
+  private fetchWorkspace(silent: boolean): void {
     const generation = ++this.loadGeneration;
+    const before = this.workspaceState();
+    this.loading$.next(true);
     forkJoin({
@@ -124,2 +187,7 @@ export class ProjectSession {
         if (generation !== this.loadGeneration) return;
+        // The user switched, created, ... meanwhile: the answer may be from before that (L-860).
+        if (this.bootstrapped() && this.workspaceState().some((v, i) => v !== before[i])) {
+          this.fetchWorkspace(silent);
+          return;
+        }
         const list = sortProjects(projects.projects ?? []);
@@ -132,7 +200,7 @@ export class ProjectSession {
           const metaActiveId = normalizeBoardMeta(meta).settings.activeProjectId;
-          this.syncActiveFromBoard(parseActiveProjectId(metaActiveId), true);
-          this.projects.set(list);
+          this.adoptProjects(list, parseActiveProjectId(metaActiveId));
         }
         this.bootstrapped.set(true);
-        this.error.set('');
+        if (!silent) this.error.set('');
+        this.loading$.next(false);
       },
@@ -141,3 +209,4 @@ export class ProjectSession {
         // Leave the previous list in place. A failed load is not an empty workspace (L-001).
-        this.error.set(errorMessage(e));
+        if (!silent) this.error.set(errorMessage(e));
+        this.loading$.next(false);
       },
@@ -146,2 +215,30 @@ export class ProjectSession {
 
+  /** Everything a change by the user replaces; `projects` is a new array after each one. */
+  private workspaceState(): readonly unknown[] {
+    return [this.projects(), this.activeId(), this.ephemeralActiveView(), this.switching()];
+  }
+
+  /** Take over a non-empty list. The screens reload when the project on screen changes with it. */
+  private adoptProjects(list: Project[], serverActiveId: number | null): void {
+    const previous = this.activeId();
+    let next = serverActiveId;
+    const lost = previous != null && !list.some((p) => p.id === previous);
+    if (lost && !this.switching()) {
+      this.ephemeralActiveView.set(false);
+      // The two GETs are separate: the meta may still name the project that is gone.
+      if (!list.some((p) => p.id === next)) next = list[0].id;
+    }
+    this.syncActiveFromBoard(next, true);
+    this.projects.set(list);
+    this.boardCache.retain(list.map((p) => p.id));
+    const current = this.activeId();
+    if (previous != null && current != null && current !== previous) this.reloadScreens(current);
+  }
+
+  /** Have the screens reload for `id`. `switching` stays true until one calls `endSwitch()`. */
+  private reloadScreens(id: number): void {
+    this.switching.set(this.switchListeners > 0);
+    this.switched$.next(id);
+  }
+
   /**
@@ -245,2 +342,21 @@ export class ProjectSession {
 
+  /** Leave a project. The server then decides which project is active, so everything is loaded again. */
+  leave(id: number, userId: number): Observable<void> {
+    return defer(() => {
+      if (this.switching() || this.mutating()) return EMPTY;
+      this.mutating.set(true);
+      this.error.set('');
+      return this.api.removeProjectMember(id, userId).pipe(
+        tap(() => {
+          this.mutating.set(false);
+          this.load();
+        }),
+        catchError((e) => {
+          this.mutating.set(false);
+          return throwError(() => e);
+        }),
+      );
+    });
+  }
+
   /**
@@ -270,12 +386,13 @@ export class ProjectSession {
           next: (meta) => {
-            const next = parseActiveProjectId(
-              normalizeBoardMeta(meta).settings.activeProjectId,
-            );
-            this.activeId.set(next);
-            this.mutating.set(false);
-            if (next == null || this.switchListeners === 0) {
-              this.switching.set(false);
+            const raw = normalizeBoardMeta(meta).settings.activeProjectId;
+            if (raw === 0) {
+              this.enterNoProjects();
+              this.mutating.set(false);
               return;
             }
-            this.switched$.next(next);
+            const next = parseActiveProjectId(raw);
+            this.activeId.set(next);
+            this.mutating.set(false);
+            if (next == null) this.switching.set(false);
+            else this.reloadScreens(next);
           },
@@ -328,7 +445,3 @@ export class ProjectSession {
     this.activeId.set(id);
-    if (this.switchListeners === 0) {
-      this.switching.set(false);
-      return;
-    }
-    this.switched$.next(id);
+    this.reloadScreens(id);
   }
@@ -375,7 +488,3 @@ export class ProjectSession {
         this.activeId.set(next);
-        if (this.switchListeners === 0) {
-          this.switching.set(false);
-        } else {
-          this.switched$.next(next);
-        }
+        this.reloadScreens(next);
       }),
diff --git a/frontend/src/app/project-access.interceptor.ts b/frontend/src/app/project-access.interceptor.ts
new file mode 100644
index 00000000..dcf5b641
--- /dev/null
+++ b/frontend/src/app/project-access.interceptor.ts
@@ -0,0 +1,26 @@
+import { HttpErrorResponse, HttpInterceptorFn, HttpRequest } from '@angular/common/http';
+import { Injector, inject } from '@angular/core';
+import { tap } from 'rxjs';
+import { ProjectSession } from './project-session';
+
+/** The project a request names in its path or its query, or null. */
+export function requestedProjectId(req: HttpRequest<unknown>): number | null {
+  // Not req.params: some callers write the query into the URL.
+  const { pathname, searchParams } = new URL(req.urlWithParams, 'http://localhost');
+  const id = /^\/api\/projects\/(\d+)(?:\/|$)/.exec(pathname)?.[1] ?? searchParams.get('projectId');
+  return id == null ? null : Number(id);
+}
+
+/** Tells the session about refused requests. The answer itself reaches the screen unchanged. */
+export const projectAccessInterceptor: HttpInterceptorFn = (req, next) => {
+  const injector = inject(Injector);
+  return next(req).pipe(
+    tap({
+      error: (e) => {
+        if (!(e instanceof HttpErrorResponse)) return;
+        // Not injected up front: ProjectSession needs HttpClient itself.
+        injector.get(ProjectSession).recheckIfRefused(requestedProjectId(req), e.status);
+      },
+    }),
+  );
+};
diff --git a/frontend/src/app/test/fake-project-server.ts b/frontend/src/app/test/fake-project-server.ts
new file mode 100644
index 00000000..10331e25
--- /dev/null
+++ b/frontend/src/app/test/fake-project-server.ts
@@ -0,0 +1,62 @@
+import { map, throwError, timer } from 'rxjs';
+import { vi } from 'vitest';
+import type { ConditionalGetResult } from '../conditional-get';
+import { itemFixture } from './item-fixture';
+
+/** How long each answer takes, so that a test can act between a request and its answer. */
+export const ANSWER_MS = 1;
+
+/**
+ * The parts of `Api` that the board and the backlog need to follow the active project, with ETags
+ * the way the server gives them. Every answer is made when it arrives, not when it was asked for.
+ */
+export function fakeProjectServer() {
+  const later = <T>(answer: () => T) => timer(ANSWER_MS).pipe(map(answer));
+  const server = { active: 1, revision: 1, listFails: false };
+  const meta = () => ({
+    columns: [{ id: 1, name: 'Todo', position: 0 }],
+    settings: { cardLayout: 'pack' as const, activeProjectId: server.active },
+  });
+  const items = () => [
+    itemFixture({
+      id: server.active,
+      projectId: server.active,
+      columnId: 1,
+      title: `P${server.active}`,
+      position: 0,
+    }),
+  ];
+  const conditional = <T>(body: () => T, sent?: string | null) =>
+    later((): ConditionalGetResult<T> => {
+      const etag = `"${server.active}-${server.revision}"`;
+      return sent === etag ? { status: 'notModified', etag } : { status: 'ok', etag, body: body() };
+    });
+  const filter = { query: '', statusIds: [] };
+  const api = {
+    boardConditional: vi.fn((_projectId?: number, etag?: string | null) =>
+      conditional(() => ({ ...meta(), items: items() }), etag),
+    ),
+    backlogConditional: vi.fn((_projectId?: number, etag?: string | null) =>
+      conditional(() => ({ items: items() }), etag),
+    ),
+    boardMetaConditional: (etag?: string | null) => conditional(meta, etag),
+    boardMeta: () => later(meta),
+    listProjects: vi.fn(() =>
+      server.listFails
+        ? throwError(() => new Error('offline'))
+        : later(() => ({
+            projects: [1, 2, 3].map((id) => ({ id, name: `P${id}`, position: id })),
+          })),
+    ),
+    patchBoardSettings: (patch: { activeProjectId: number }) =>
+      later(() => {
+        server.active = patch.activeProjectId;
+        return { settings: meta().settings };
+      }),
+    listCommandTemplates: () => later(() => ({ templates: [] })),
+    listItemCommandTemplatesByNumber: () => later(() => ({ templates: [] })),
+    listLabels: () => later(() => ({ labels: [] })),
+    listFilter: () => later(() => ({ board: filter, backlog: filter })),
+  };
+  return { server, api };
+}
````

- [ ] **Step 4: 通ることを確かめてコミット**

Run: Step 2 と同じ。Expected: すべて成功。`feat(frontend): 使えなくなったプロジェクトから、使えるプロジェクトへ移る`

### Task 5: 参加者の画面

**Files:**
- Create: `frontend/src/app/project-members.ts`
- Modify: `frontend/src/app/projects.ts`
- Modify: `frontend/src/app/projects.html`
- Modify: `frontend/src/app/auth.ts`
- Modify: `frontend/src/app/item-comments.ts`
- Test: `frontend/src/app/project-members.spec.ts`
- Test: `frontend/src/app/projects.spec.ts`

**Interfaces:**
- Consumes: `ProjectSession.leave`、参加者の API
- Produces: `app-project-members`、`Project.canManage`、`ProjectMember`

- [ ] **Step 1: テストを足す**

````diff
diff --git a/frontend/src/app/projects.spec.ts b/frontend/src/app/projects.spec.ts
index cdbb8ae1..7f56123e 100644
--- a/frontend/src/app/projects.spec.ts
+++ b/frontend/src/app/projects.spec.ts
@@ -5,2 +5,3 @@ import { afterEach, describe, expect, it, vi } from 'vitest';
 import { Api } from './api';
+import { AuthSession } from './auth-session';
 import { ProjectSession } from './project-session';
@@ -10,4 +11,4 @@ import { stubDialog } from './test/dialog-stub';
 const projects = [
-  { id: 1, name: 'メイン', position: 0, repositoryUrl: null as string | null },
-  { id: 2, name: '次', position: 1, repositoryUrl: null as string | null },
+  { id: 1, name: 'メイン', position: 0, repositoryUrl: null as string | null, canManage: true },
+  { id: 2, name: '次', position: 1, repositoryUrl: null as string | null, canManage: true },
 ];
@@ -81,2 +82,65 @@ describe('ProjectsPage', () => {
 
+  it('offers delete only for a project the user manages', () => {
+    const { f, session } = setup();
+    session.projects.set([projects[0], { ...projects[1], canManage: false }]);
+    f.detectChanges();
+    const rows = [...f.nativeElement.querySelectorAll('.project-row')] as HTMLElement[];
+    expect(rows.map((row) => row.textContent?.includes('削除'))).toEqual([true, false]);
+  });
+
+  it('shows the members of one project at a time', () => {
+    const listProjectMembers = vi.fn((id: number) =>
+      of({ members: [{ id, loginName: `u${id}`, displayName: `U${id}`, isCreator: true }] }),
+    );
+    const { f } = setup({ listProjectMembers });
+    const buttons = [
+      ...f.nativeElement.querySelectorAll('[aria-label$="の参加者"]'),
+    ] as HTMLButtonElement[];
+    const shown = () => {
+      f.detectChanges();
+      return [...f.nativeElement.querySelectorAll('app-project-members .name')].map((e) =>
+        e.textContent.trim(),
+      );
+    };
+    buttons[0].click();
+    expect(shown()).toEqual(['U1（u1）']);
+    expect(buttons[0].getAttribute('aria-expanded')).toBe('true');
+    buttons[1].click();
+    expect(shown()).toEqual(['U2（u2）']);
+    buttons[1].click();
+    expect(shown()).toEqual([]);
+  });
+
+  it('says that the user left, although the row is gone, and moves the focus to the heading', () => {
+    vi.spyOn(window, 'confirm').mockReturnValue(true);
+    let list = projects;
+    const { f } = setup({
+      listProjects: () => of({ projects: list }),
+      listProjectMembers: () =>
+        of({ members: [{ id: 9, loginName: 'me', displayName: '私', isCreator: false }] }),
+      removeProjectMember: () => {
+        list = [projects[0]];
+        return of(undefined);
+      },
+    });
+    TestBed.inject(AuthSession).user.set({
+      id: 9,
+      loginName: 'me',
+      displayName: '私',
+      role: 'member',
+      disabled: false,
+    });
+    const el = f.nativeElement as HTMLElement;
+    el.querySelectorAll<HTMLButtonElement>('[aria-label$="の参加者"]')[1].click();
+    f.detectChanges();
+    el.querySelector<HTMLButtonElement>('app-project-members li button')!.click();
+    f.detectChanges();
+    expect(el.querySelectorAll('.project-row')).toHaveLength(1);
+    expect(el.querySelector('[role="status"]')?.textContent).toBe('「次」から抜けました。');
+    expect(document.activeElement).toBe(el.querySelector('h1'));
+    el.querySelector<HTMLButtonElement>('[aria-label$="の参加者"]')!.click();
+    f.detectChanges();
+    expect(el.querySelector('[role="status"]')?.textContent).toBe('');
+  });
+
   it('ignores key repeat on delete before confirm', () => {
diff --git a/frontend/src/app/project-members.spec.ts b/frontend/src/app/project-members.spec.ts
new file mode 100644
index 00000000..fc682d58
--- /dev/null
+++ b/frontend/src/app/project-members.spec.ts
@@ -0,0 +1,205 @@
+import { signal } from '@angular/core';
+import { TestBed } from '@angular/core/testing';
+import { Subject, of, throwError } from 'rxjs';
+import { afterEach, describe, expect, it, vi } from 'vitest';
+import { Api } from './api';
+import { AuthSession } from './auth-session';
+import { ProjectMember } from './models';
+import { ProjectMembers } from './project-members';
+import { ProjectSession } from './project-session';
+
+const creator = { id: 2, loginName: 'creator', displayName: '作成', isCreator: true };
+const member = { id: 3, loginName: 'member', displayName: '参加', isCreator: false };
+const third = { id: 4, loginName: 'third', displayName: '三人目', isCreator: false };
+
+describe('ProjectMembers', () => {
+  afterEach(() => vi.restoreAllMocks());
+
+  async function setup(
+    options: {
+      me?: number;
+      admin?: boolean;
+      canManage?: boolean;
+      api?: Record<string, unknown>;
+    } = {},
+  ) {
+    const api = {
+      listProjectMembers: vi.fn(() => of({ members: [creator, member, third] })),
+      addProjectMember: vi.fn(() => of({ ...third, id: 5, displayName: '新人' })),
+      removeProjectMember: vi.fn(() => of(undefined)),
+      ...options.api,
+    };
+    TestBed.configureTestingModule({
+      providers: [
+        { provide: Api, useValue: api },
+        {
+          provide: AuthSession,
+          useValue: {
+            user: signal({ id: options.me ?? 2 }),
+            isAdmin: () => options.admin === true,
+          },
+        },
+      ],
+    });
+    const session = TestBed.inject(ProjectSession);
+    const load = vi.spyOn(session, 'load').mockReturnValue();
+    const f = TestBed.createComponent(ProjectMembers);
+    f.componentRef.setInput('project', {
+      id: 12,
+      name: '共有',
+      position: 0,
+      canManage: options.canManage ?? true,
+    });
+    await f.whenStable();
+    const el = f.nativeElement as HTMLElement;
+    const click = async (label: string) => {
+      const button = [...el.querySelectorAll('button')].find(
+        (b) => (b.getAttribute('aria-label') ?? b.textContent?.trim()) === label,
+      );
+      if (!button) throw new Error(`no button ${label}`);
+      button.click();
+      await f.whenStable();
+    };
+    const buttons = () =>
+      [...el.querySelectorAll('button')].map(
+        (b) => b.getAttribute('aria-label') ?? b.textContent?.trim(),
+      );
+    const alert = () => el.querySelector('[role="alert"]')?.textContent;
+    const notice = () => el.querySelector('[role="status"]')?.textContent;
+    return { f, el, api, load, click, buttons, alert, notice };
+  }
+
+  it('lets the creator add and remove others, but not themself', async () => {
+    const { buttons, el } = await setup();
+    expect(buttons()).toEqual(['参加 を参加者から外す', '三人目 を参加者から外す', '追加']);
+    expect(el.querySelector('li')?.textContent).toContain('作成者');
+  });
+
+  it('lets another member only leave', async () => {
+    const { buttons, el } = await setup({ me: 3, canManage: false });
+    expect(buttons()).toEqual(['このプロジェクトから抜ける']);
+    expect(el.querySelector('form')).toBeNull();
+  });
+
+  async function type(s: Awaited<ReturnType<typeof setup>>, value: string) {
+    const input = s.el.querySelector('input')!;
+    input.value = value;
+    input.dispatchEvent(new Event('input'));
+    await s.click('追加');
+    return input;
+  }
+
+  it('adds by login name and reads the list again', async () => {
+    const s = await setup();
+    const input = await type(s, ' new ');
+    expect(s.api.addProjectMember).toHaveBeenCalledWith(12, 'new');
+    expect(s.api.listProjectMembers).toHaveBeenCalledTimes(2);
+    expect(s.notice()).toBe('新人 を追加しました。');
+    expect(input.value).toBe('');
+  });
+
+  it('says so when the person already is a member', async () => {
+    const s = await setup({ api: { addProjectMember: () => of(member) } });
+    await type(s, 'member');
+    expect(s.notice()).toBe('参加 は、既に参加者です。');
+  });
+
+  it('asks for a login name without a request', async () => {
+    const s = await setup();
+    await type(s, ' ');
+    expect(s.api.addProjectMember).not.toHaveBeenCalled();
+    expect(s.alert()).toBe('追加する人のログイン名を入力してください。');
+  });
+
+  it('keeps the input and the list when adding fails', async () => {
+    const s = await setup({
+      api: { addProjectMember: () => throwError(() => ({ error: { message: 'いません' } })) },
+    });
+    const input = await type(s, 'nobody');
+    expect(s.alert()).toBe('いません');
+    expect(input.value).toBe('nobody');
+    expect(s.el.querySelectorAll('li')).toHaveLength(3);
+    expect(s.f.componentInstance.busy()).toBe(false);
+  });
+
+  it('sends one request while the answer is still on its way', async () => {
+    const answer = new Subject<ProjectMember>();
+    const addProjectMember = vi.fn(() => answer);
+    const s = await setup({ api: { addProjectMember } });
+    await type(s, 'new');
+    expect(s.el.querySelector<HTMLButtonElement>('form button')?.disabled).toBe(true);
+    s.f.componentInstance.add(); // Enter in the input does not go through the button
+    expect(addProjectMember).toHaveBeenCalledTimes(1);
+    answer.next(member);
+    answer.complete();
+    await s.f.whenStable();
+    expect(s.el.querySelector<HTMLButtonElement>('form button')?.disabled).toBe(false);
+  });
+
+  it('reads the list again when the member is already gone, and keeps the message', async () => {
+    vi.spyOn(window, 'confirm').mockReturnValue(true);
+    const listProjectMembers = vi
+      .fn()
+      .mockReturnValueOnce(of({ members: [creator, member] }))
+      .mockReturnValue(of({ members: [creator] }));
+    const gone = { status: 404, error: { message: '参加者が見つかりません' } };
+    const s = await setup({
+      api: { listProjectMembers, removeProjectMember: () => throwError(() => gone) },
+    });
+    const recheck = vi.spyOn(TestBed.inject(ProjectSession), 'recheck');
+    await s.click('参加 を参加者から外す');
+    expect(s.el.querySelectorAll('li')).toHaveLength(1);
+    expect(s.alert()).toBe('参加者が見つかりません');
+    expect(recheck).toHaveBeenCalledTimes(1);
+  });
+
+  it('removes only after a confirmation', async () => {
+    const confirm = vi
+      .spyOn(window, 'confirm')
+      .mockReturnValueOnce(false)
+      .mockReturnValueOnce(true);
+    const s = await setup();
+    await s.click('参加 を参加者から外す');
+    expect(s.api.removeProjectMember).not.toHaveBeenCalled();
+    await s.click('参加 を参加者から外す');
+    expect(confirm).toHaveBeenCalledTimes(2);
+    expect(s.api.removeProjectMember).toHaveBeenCalledWith(12, 3);
+    expect(s.load).not.toHaveBeenCalled();
+    expect(s.notice()).toBe('参加 を外しました。');
+    expect(document.activeElement).toBe(s.el.querySelector('ul'));
+  });
+
+  it.each([
+    [false, 1],
+    [true, 2],
+  ])('leaves after a confirmation (admin: %s)', async (admin, reads) => {
+    const confirm = vi
+      .spyOn(window, 'confirm')
+      .mockReturnValueOnce(false)
+      .mockReturnValueOnce(true);
+    const s = await setup({ me: 3, canManage: admin, admin });
+    let left = 0;
+    s.f.componentInstance.left.subscribe(() => left++);
+    await s.click('このプロジェクトから抜ける');
+    expect(s.api.removeProjectMember).not.toHaveBeenCalled();
+    await s.click('このプロジェクトから抜ける');
+    expect(s.api.removeProjectMember).toHaveBeenCalledWith(12, 3);
+    expect(s.load).toHaveBeenCalledTimes(1);
+    expect(s.api.listProjectMembers).toHaveBeenCalledTimes(reads);
+    expect(left).toBe(admin ? 0 : 1);
+    expect(confirm.mock.calls[0][0]?.includes('開けなくなり')).toBe(!admin);
+    expect(s.notice()).toBe(admin ? '「共有」から抜けました。' : '');
+  });
+
+  it('can read again after a failed read', async () => {
+    const listProjectMembers = vi
+      .fn()
+      .mockReturnValueOnce(throwError(() => ({ error: { message: '失敗' } })))
+      .mockReturnValue(of({ members: [creator] }));
+    const s = await setup({ canManage: false, api: { listProjectMembers } });
+    expect(s.alert()).toBe('失敗');
+    await s.click('再読み込み');
+    expect(s.alert()).toBeUndefined();
+    expect(s.el.querySelectorAll('li')).toHaveLength(1);
+  });
+});
````

- [ ] **Step 2: 失敗を確かめる**

Run: `cd frontend && npx ng test --watch=false --include='src/app/project*.spec.ts'`
Expected: `project-members` が無くてビルドに失敗する。

- [ ] **Step 3: 実装する**

````diff
diff --git a/frontend/src/app/auth.ts b/frontend/src/app/auth.ts
index 87da9018..78e94830 100644
--- a/frontend/src/app/auth.ts
+++ b/frontend/src/app/auth.ts
@@ -6,3 +6,4 @@ export type UserPublic = {
   displayName: string;
-  role: UserRole;
+  /** 管理者以外には、自分以外の人の role は届かない */
+  role?: UserRole;
   disabled: boolean;
diff --git a/frontend/src/app/item-comments.ts b/frontend/src/app/item-comments.ts
index bd409003..c01c5b79 100644
--- a/frontend/src/app/item-comments.ts
+++ b/frontend/src/app/item-comments.ts
@@ -71,3 +71,3 @@ export function canModifyCommentForUser(
   c: ItemComment,
-  user: { id: number; role: string } | null,
+  user: { id: number; role?: string } | null,
   readOnly: boolean,
diff --git a/frontend/src/app/projects.html b/frontend/src/app/projects.html
index f212cc70..0bb4e4bc 100644
--- a/frontend/src/app/projects.html
+++ b/frontend/src/app/projects.html
@@ -7,4 +7,6 @@
       <p class="eyebrow">PROJECTS</p>
-      <h1>プロジェクト<span class="heading-dot">.</span></h1>
-      <p>追加・名称変更・削除・並び替えができます。切替はヘッダーのセレクトのままです。</p>
+      <h1 #heading tabindex="-1">プロジェクト<span class="heading-dot">.</span></h1>
+      <p>
+        追加・名称変更・並び替え・参加者の確認ができます。削除と参加者の追加・削除は、作成者と管理者だけができます。切替はヘッダーのセレクトのままです。
+      </p>
     </div>
@@ -20,2 +22,3 @@
 
+  <p role="status">{{ notice() }}</p>
   @if (projectSession.error()) {
@@ -110,9 +113,23 @@
               class="secondary"
-              [disabled]="!canDelete() || saving()"
-              (click)="delete(project)"
-              (keydown)="onDestructiveKeydown($event)"
+              [attr.aria-expanded]="membersOf() === project.id"
+              [attr.aria-label]="project.name + ' の参加者'"
+              (click)="toggleMembers(project)"
             >
-              削除
+              参加者
             </button>
+            @if (project.canManage) {
+              <button
+                type="button"
+                class="secondary"
+                [disabled]="!canDelete() || saving()"
+                (click)="delete(project)"
+                (keydown)="onDestructiveKeydown($event)"
+              >
+                削除
+              </button>
+            }
           </div>
+          @if (membersOf() === project.id) {
+            <app-project-members [project]="project" (left)="onLeft(project); heading.focus()" />
+          }
           @if (repoErrors()[project.id]; as err) {
diff --git a/frontend/src/app/projects.ts b/frontend/src/app/projects.ts
index 5d5a8a23..2001b632 100644
--- a/frontend/src/app/projects.ts
+++ b/frontend/src/app/projects.ts
@@ -15,2 +15,3 @@ import { Project } from './models';
 import { normalizeRepositoryUrlInput } from './project-repository-url';
+import { ProjectMembers } from './project-members';
 import { ProjectSession } from './project-session';
@@ -19,3 +20,11 @@ import { ProjectSession } from './project-session';
   selector: 'app-projects',
-  imports: [RouterLink, ReactiveFormsModule, Modal, CdkDropList, CdkDrag, CdkDragHandle],
+  imports: [
+    RouterLink,
+    ReactiveFormsModule,
+    Modal,
+    ProjectMembers,
+    CdkDropList,
+    CdkDrag,
+    CdkDragHandle,
+  ],
   templateUrl: './projects.html',
@@ -37,2 +46,17 @@ export class ProjectsPage {
 
+  /** The project whose members are shown. One at a time keeps the list readable. */
+  readonly membersOf = signal<number | null>(null);
+
+  /** What a member panel could not tell itself, because it went away with its project. */
+  readonly notice = signal('');
+
+  onLeft(project: Project) {
+    this.notice.set(`「${project.name}」から抜けました。`);
+  }
+
+  toggleMembers(project: Project) {
+    this.notice.set('');
+    this.membersOf.update((id) => (id === project.id ? null : project.id));
+  }
+
   readonly list = computed(() => this.draftOrder() ?? this.projectSession.projects());
diff --git a/frontend/src/app/project-members.ts b/frontend/src/app/project-members.ts
new file mode 100644
index 00000000..748d91f7
--- /dev/null
+++ b/frontend/src/app/project-members.ts
@@ -0,0 +1,250 @@
+import {
+  ChangeDetectionStrategy,
+  Component,
+  ElementRef,
+  computed,
+  inject,
+  input,
+  output,
+  signal,
+  viewChild,
+} from '@angular/core';
+import { FormControl, ReactiveFormsModule } from '@angular/forms';
+import { EMPTY, Observable, Subject, catchError, finalize, map, merge, switchMap, tap } from 'rxjs';
+import { takeUntilDestroyed, toObservable } from '@angular/core/rxjs-interop';
+import { Api } from './api';
+import { errorMessage } from './api-error';
+import { AuthSession } from './auth-session';
+import { Project, ProjectMember } from './models';
+import { ProjectSession } from './project-session';
+
+/** The members of one project: the list, adding and removing for those who may, and leaving. */
+@Component({
+  selector: 'app-project-members',
+  imports: [ReactiveFormsModule],
+  changeDetection: ChangeDetectionStrategy.OnPush,
+  template: `
+    @if (error()) {
+      <p class="form-error" role="alert">{{ error() }}</p>
+    }
+    @if (members(); as list) {
+      <ul #list tabindex="-1" [attr.aria-label]="project().name + ' の参加者'">
+        @for (member of list; track member.id) {
+          <li>
+            <span class="name">{{ member.displayName }}（{{ member.loginName }}）</span>
+            @if (member.isCreator) {
+              <span class="note">作成者</span>
+            } @else if (member.id === auth.user()?.id) {
+              <button type="button" class="secondary" [disabled]="busy()" (click)="leave(member)">
+                このプロジェクトから抜ける
+              </button>
+            } @else if (project().canManage) {
+              <button
+                type="button"
+                class="secondary"
+                [disabled]="busy()"
+                [attr.aria-label]="member.displayName + ' を参加者から外す'"
+                (click)="remove(member)"
+              >
+                外す
+              </button>
+            }
+          </li>
+        } @empty {
+          <li class="note">参加者はいません。</li>
+        }
+      </ul>
+    } @else if (loading()) {
+      <p class="note" role="status">参加者を読み込み中…</p>
+    } @else {
+      <button type="button" class="secondary" (click)="load()">再読み込み</button>
+    }
+    @if (project().canManage) {
+      <form (submit)="$event.preventDefault(); add()">
+        <label [attr.for]="inputId()">追加する人のログイン名</label>
+        <div class="row">
+          <input
+            type="text"
+            [id]="inputId()"
+            [formControl]="loginName"
+            autocomplete="off"
+            autocapitalize="none"
+            spellcheck="false"
+          />
+          <button type="submit" class="secondary" [disabled]="busy()">追加</button>
+        </div>
+      </form>
+    }
+    <p class="note" role="status">{{ notice() }}</p>
+  `,
+  styles: `
+    :host {
+      flex: 1 1 100%;
+      /* 行のハンドル幅 + gap。名前の左端にそろえる */
+      padding-left: calc(1.5rem + 0.75rem);
+      display: grid;
+      gap: 0.5rem;
+      font-size: 0.85rem;
+    }
+    ul {
+      list-style: none;
+      margin: 0;
+      padding: 0;
+      display: grid;
+      gap: 0.35rem;
+    }
+    li,
+    .row {
+      display: flex;
+      flex-wrap: wrap;
+      align-items: center;
+      gap: 0.5rem;
+    }
+    .name {
+      overflow-wrap: anywhere;
+    }
+    .note,
+    label {
+      margin: 0;
+      color: var(--muted);
+    }
+    input {
+      flex: 1 1 12rem;
+      min-width: 0;
+      font: inherit;
+      color: var(--ink);
+      padding: 0.35rem 0.5rem;
+      border: 1px solid var(--line);
+      border-radius: 6px;
+      background: var(--paper);
+    }
+  `,
+})
+export class ProjectMembers {
+  private readonly api = inject(Api);
+  private readonly session = inject(ProjectSession);
+  readonly auth = inject(AuthSession);
+  readonly project = input.required<Project>();
+  /** The user left and cannot see the project any more, so this component is about to go away. */
+  readonly left = output<void>();
+  private readonly listElement = viewChild<ElementRef<HTMLElement>>('list');
+
+  readonly members = signal<ProjectMember[] | null>(null);
+  readonly loading = signal(false);
+  readonly saving = signal(false);
+  readonly error = signal('');
+  readonly notice = signal('');
+  readonly loginName = new FormControl('', { nonNullable: true });
+  readonly busy = computed(
+    () => this.saving() || this.session.mutating() || this.session.switching(),
+  );
+  protected readonly inputId = computed(() => `project-member-${this.project().id}`);
+  private readonly reload$ = new Subject<void>();
+  private readonly projectId = computed(() => this.project().id);
+
+  constructor() {
+    merge(toObservable(this.projectId), this.reload$)
+      .pipe(
+        switchMap(() => this.fetchMembers()),
+        takeUntilDestroyed(),
+      )
+      .subscribe((members) => this.members.set(members));
+  }
+
+  load(): void {
+    this.error.set('');
+    this.reload$.next();
+  }
+
+  private fetchMembers(): Observable<ProjectMember[]> {
+    this.loading.set(true);
+    return this.api.listProjectMembers(this.projectId()).pipe(
+      map((res) => res.members),
+      catchError((e) => {
+        this.error.set(errorMessage(e));
+        return EMPTY;
+      }),
+      finalize(() => this.loading.set(false)),
+    );
+  }
+
+  add(): void {
+    const loginName = this.loginName.value.trim();
+    if (this.busy()) return;
+    if (!loginName) {
+      this.error.set('追加する人のログイン名を入力してください。');
+      return;
+    }
+    this.save(this.api.addProjectMember(this.projectId(), loginName), (member) => {
+      const known = this.members()?.some((m) => m.id === member.id) === true;
+      this.loginName.reset();
+      this.notice.set(
+        known
+          ? `${member.displayName} は、既に参加者です。`
+          : `${member.displayName} を追加しました。`,
+      );
+    });
+  }
+
+  remove(member: ProjectMember): void {
+    if (this.busy()) return;
+    if (
+      !window.confirm(`${member.displayName} を「${this.project().name}」の参加者から外しますか？`)
+    )
+      return;
+    this.save(this.api.removeProjectMember(this.projectId(), member.id), () => {
+      this.notice.set(`${member.displayName} を外しました。`);
+      this.focusList();
+    });
+  }
+
+  leave(member: ProjectMember): void {
+    if (this.busy()) return;
+    const name = this.project().name;
+    // Only an admin still sees the project afterwards; for anyone else the row goes away.
+    const stays = this.auth.isAdmin();
+    const consequence = stays
+      ? ''
+      : 'このプロジェクトは開けなくなり、戻るには作成者か管理者に追加してもらう必要があります。';
+    if (!window.confirm(`「${name}」から抜けますか？${consequence}`)) return;
+    this.save(
+      this.session.leave(this.projectId(), member.id),
+      () => {
+        if (!stays) return this.left.emit();
+        this.notice.set(`「${name}」から抜けました。`);
+        this.focusList();
+      },
+      stays,
+    );
+  }
+
+  /** The button that was pressed goes away with its row, and would take the focus with it. */
+  private focusList(): void {
+    this.listElement()?.nativeElement.focus();
+  }
+
+  /** Runs one change, then reads the list again: other people may have changed it too. */
+  private save<T>(change: Observable<T>, done: (result: T) => void, reload = true): void {
+    this.saving.set(true);
+    this.error.set('');
+    this.notice.set('');
+    change
+      .pipe(
+        tap((result) => {
+          done(result);
+          if (reload) this.load();
+        }),
+        finalize(() => this.saving.set(false)),
+      )
+      .subscribe({
+        error: (e) => {
+          this.error.set(errorMessage(e));
+          // Someone else was faster: the member or the whole project is already gone.
+          if (e.status === 404) {
+            this.reload$.next();
+            this.session.recheck();
+          }
+        },
+      });
+  }
+}
````

- [ ] **Step 4: 通ることを確かめてコミット**

Run: Step 2 と同じ。Expected: すべて成功。`feat(frontend): プロジェクトの参加者を確認・追加・削除できるようにする`

### Task 6: 文書

**Files:**
- Modify: `docs/openapi.yaml`、`docs/api.md`、`SECURITY.md`、`README.md`、`mcp/README.md`

- [ ] **Step 1: 書く**

````diff
diff --git a/README.md b/README.md
index 422a3548..347860ed 100644
--- a/README.md
+++ b/README.md
@@ -8,2 +8,3 @@
 - ワークスペース内のプロジェクトでボード／バックログの表示を切り替え（ヘッダーで作成・改名・空プロジェクトの削除、詳細から所属移動）。列名と並び順は共通
+- プロジェクトごとの参加者（プロジェクト画面の「参加者」で確認・追加・削除。参加していないプロジェクトは見えない。管理者は全プロジェクトを扱える）
 - 任意のステータス列を末尾へ追加（同名不可・1〜60文字）
@@ -44,2 +45,4 @@ docker compose up -d --build
 
+**プロジェクトの参加者について:** この機能を入れて最初に起動したとき、その時点の全ユーザーが、その時点の全プロジェクトの参加者になります。その後に管理者が作ったユーザーは、参加者に追加されるまでプロジェクトが見えません。カバレッジや行数の記録に使うユーザーを新しく作った場合も、記録先のプロジェクトへの追加が必要です。この機能より前の版に戻すと、全プロジェクトが全員に見え、外した人のプロジェクト用の API キーも使えるようになります。戻している間に作ったプロジェクトは参加者が 0 人になるので、もう一度更新した後に管理者が追加してください。
+
 **認証について:** ブラウザではアプリのログイン画面で認証し、Cookie セッションを使います。初期管理者のログイン名はシード時の `AUTH_USER`、初期パスワードは `ADMIN_INITIAL_PASSWORD` です。変更後は現在のパスワードを使ってください。Firebase 設定時はメールアドレスとパスワードでログインします。CLI はユーザー API キーを推奨します。ブラウザ・API ともに Basic 認証は使用できません。各 API の認証要件は [OpenAPI](docs/openapi.yaml) を参照してください。Compose はローカル専用です。
diff --git a/SECURITY.md b/SECURITY.md
index 2dc65855..d7cb4b34 100644
--- a/SECURITY.md
+++ b/SECURITY.md
@@ -25,6 +25,7 @@ The HTTP API is **not** open. Behavior depends on the layer:
 | Firebase Auth (email/password) | FE obtains an ID token; server verifies with `FIREBASE_PROJECT_ID` (JWKS) and matches `users.firebase_uid`. Unlinked / disabled → 401. Without `FIREBASE_PROJECT_ID` the exchange API returns 503; `GET /api/public-config` omits `firebase` unless `FIREBASE_API_KEY` / `FIREBASE_AUTH_DOMAIN` / `FIREBASE_PROJECT_ID` are all set |
-| User API key | Global keys use `sbk_` + hex. Project keys use `sbk_p_` + hex and a distinct hash input so older servers reject them. Project keys take precedence over session cookies, inherit the issuer’s ACLs and are restricted to an explicit set of routes and one project. Header `X-Api-Key` or `Authorization: Bearer sbk_…`. The MCP server (`mcp/`) sends it as `X-Api-Key` from `SCRUM_BOARD_API_KEY` (and then sends no Basic header); it does not follow redirects, so the key cannot be forwarded to another host (#338). DB stores **SHA-256 hash only** (plaintext shown once on mint). Failures rate-limited like login on **separate counters** (`api_key`). Success is not audited per request. Inherits the user’s role / disabled. All of a user’s keys are revoked on password change / admin reset / disable / logout-all (see Password change) |
+| User API key | Global keys use `sbk_` + hex. Project keys use `sbk_p_` + hex and a distinct hash input so older servers reject them. Project keys take precedence over session cookies, inherit the issuer’s ACLs and are restricted to an explicit set of routes and one project. A project key stops working (401) as soon as its owner is no longer a member of that project. Header `X-Api-Key` or `Authorization: Bearer sbk_…`. The MCP server (`mcp/`) sends it as `X-Api-Key` from `SCRUM_BOARD_API_KEY` (and then sends no Basic header); it does not follow redirects, so the key cannot be forwarded to another host (#338). DB stores **SHA-256 hash only** (plaintext shown once on mint). Failures rate-limited like login on **separate counters** (`api_key`). Success is not audited per request. Inherits the user’s role / disabled. All of a user’s keys are revoked on password change / admin reset / disable / logout-all (see Password change) |
 | COOKIE_ONLY | `POST /api/auth/change-password`, `POST /api/auth/logout-all`, and `/api/users/me/api-keys` CRUD require a valid `sb_session` Cookie; global API key alone → 401, project API key → 403 |
 | Roles | `admin` / `member` (and related checks in handlers) |
-| Item ACL | Per-item view/edit access where configured |
+| Project membership | Members use only the projects they belong to; admins use all of them. Every other project answers like one that does not exist, on every route (`project_outsider_routes_test.go` runs all project routes as an outsider). The creator and admins add and remove members and delete the project; a member can leave, the creator cannot. The user list shows a non-admin only themself and the people they share a project with, without roles. Labels, columns and display settings are still shared by all projects (#401, #402) |
+| Item ACL | Per-item view/edit access where configured, within the project's members: `public` items are not visible outside the project either |
 | CSRF | State-changing requests (not GET/HEAD/OPTIONS) must carry an `Origin` equal to `PUBLIC_ORIGIN` (or, when unset, the request's own origin); without `Origin`, `Sec-Fetch-Site: cross-site`/`same-site` is rejected and non-browser clients (no fetch metadata) pass. JSON bodies require `Content-Type: application/json`. SameSite=Lax cookies remain as a second layer (#172) |
@@ -57,3 +58,3 @@ Session-exempt routes are documented in [docs/openapi.yaml](docs/openapi.yaml) (
 
-Privilege-related actions emit structured `slog` events (`msg` = `security audit`) to stdout → Cloud Run → Cloud Logging. Only one event, `auth.password_change`, is also stored in the database (`security_audit_events`; see [Persisted audit events (DB)](#persisted-audit-events-db)); every other event is `slog` only. Search Cloud Logging with `jsonPayload.event="auth.login"` (also `user.create`, `user.update`, `api_key.create`, `api_key.revoke`, `item.acl.update`, `ai.credits.update`, and the WARN `security_audit.persist`).
+Privilege-related actions emit structured `slog` events (`msg` = `security audit`) to stdout → Cloud Run → Cloud Logging. Only one event, `auth.password_change`, is also stored in the database (`security_audit_events`; see [Persisted audit events (DB)](#persisted-audit-events-db)); every other event is `slog` only. Search Cloud Logging with `jsonPayload.event="auth.login"` (also `user.create`, `user.update`, `api_key.create`, `api_key.revoke`, `item.acl.update`, `project.member.add`, `project.member.remove`, `ai.credits.update`, and the WARN `security_audit.persist`).
 
@@ -70,2 +71,4 @@ Privilege-related actions emit structured `slog` events (`msg` = `security audit
 | `item.acl.update` | `success` | Item ACL replaced |
+| `project.member.add` | `success` | A person was added to a project (not when they already were a member). Logs the actor, project and target user IDs and the client IP |
+| `project.member.remove` | `success` | A person was removed from a project or left it. Same attributes |
 | `ai.credits.update` | `success` | AI credit limit set or cleared |
@@ -111,2 +114,8 @@ Cloud Scheduler calls six session-exempt routes (`/api/trash/purge`, `/api/sessi
 
+### Known limitations of project membership
+
+- `POST /api/projects/{id}/members` answers 404 for an unknown login name, so a project creator can test whether a login name exists. It is limited to 30 tries per person and hour (process-local, like the login counters).
+- An AI answer that is already running when a person is removed is still sent to the end.
+- Rolling back to a version without membership shows every project to every user again and revives the project keys of removed members.
+
 ### Known limitations of CSRF protection
diff --git a/docs/api.md b/docs/api.md
index 738e497c..2e5148d7 100644
--- a/docs/api.md
+++ b/docs/api.md
@@ -13,2 +13,11 @@
 
+## プロジェクトの参加者
+
+プロジェクトを使えるのは、参加者と管理者だけです。参加していないプロジェクトは、存在しないプロジェクトと同じ応答になります。アイテムの閲覧を「公開」にしても、参加者以外には見えません。
+
+- `GET /api/projects` は使えるプロジェクトだけを返します。`canManage` が `true` なら、参加者の管理とプロジェクトの削除ができます（作成者と管理者）。
+- `GET /api/projects/{id}/members` で参加者の一覧、`POST` に `{"loginName": "..."}` で追加、`DELETE /api/projects/{id}/members/{userId}` で削除します。自分の id を指定すると、そのプロジェクトから抜けます。作成者は外せません。
+- 使用中のプロジェクト（`activeProjectId`）は利用者ごとです。使えるプロジェクトが 1 つも無いときは `0` になり、`projectId` を省いた一覧の取得は空、アイテムなどの作成は 400（プロジェクトの作成はできます）、番号や id を指定する操作は 404 です。
+- `GET /api/users` は、管理者以外には自分と同じプロジェクトの参加者だけを返します。
+
 ## アーカイブ
diff --git a/docs/openapi.yaml b/docs/openapi.yaml
index deb619cd..a66fcdd7 100644
--- a/docs/openapi.yaml
+++ b/docs/openapi.yaml
@@ -3196,2 +3196,3 @@ paths:
       operationId: patch_api_items_id_acl
+      description: 新しく加えられるのは、`GET /api/users` で見える人だけ。それ以外の id は、存在しない id と同じ 400。
       responses:
@@ -3716,3 +3717,3 @@ paths:
               $ref: '#/components/schemas/JsonValue'
-      description: '全プロジェクト ID の順列。集合不一致は 409。requestBody は暫定 JsonValue。'
+      description: '参加している全プロジェクト ID の順列（管理者は全件）。それらが占めている位置の中だけで並べ替え、参加していないプロジェクトの位置は変えない。集合不一致は 409。requestBody は暫定 JsonValue。'
   /api/projects:
@@ -3721,2 +3722,5 @@ paths:
       operationId: get_api_projects
+      description: |
+        参加しているプロジェクトだけを返す（管理者は全件）。各項目の `canManage` は、参加者の管理とプロジェクトの削除ができるか（作成者と管理者が true）。
+        ほかの API でも、参加していないプロジェクトは存在しないプロジェクトと同じ応答（経路によって 404 か 400）になる。
       responses:
@@ -3761,3 +3765,3 @@ paths:
               $ref: '#/components/schemas/JsonValue'
-      description: ' requestBody は暫定 JsonValue。変更時に具体化する。'
+      description: '作成した人は作成者として記録され、同時に参加者になる。requestBody は暫定 JsonValue。変更時に具体化する。'
   /api/projects/{id}:
@@ -3803,6 +3807,6 @@ paths:
       description: |
-        name の変更はログイン済みユーザーなら誰でも可（従来どおり）。
+        name の変更は参加者なら誰でも可。
         roadmapView（members|public）と roadmapEdit（members|admins）は管理者のみ変更可。未知値は 400。
         drawMyMapEmbedUrl は roadmapEdit に従う（https・許可ホスト・パスに /share/ を含む共有閲覧 URL。空文字でクリア。最大 2048 文字。既定許可ホストは draw-my-map.example。BE は DRAW_MY_MAP_EMBED_HOSTS で上書き可。CSP frame-src は同ホストに固定し deploy 時に揃える）。
-        repositoryUrl は name と同様ログイン済みなら誰でも更新可（https・ホスト非空・userinfo 無し。空文字 "" でクリア。最大 2048 文字。ホスト allowlist 無し）。
+        repositoryUrl は name と同様に参加者なら誰でも更新可（https・ホスト非空・userinfo 無し。空文字 "" でクリア。最大 2048 文字。ホスト allowlist 無し）。
         リクエストで repositoryUrl を省略した場合は未変更。JSON null は未指定と同じ（クリアしない）。クリアは空文字のみ。
@@ -3836,2 +3840,3 @@ paths:
       operationId: delete_api_projects_id
+      description: 作成者と管理者だけが削除できる。
       responses:
@@ -3839,2 +3844,8 @@ paths:
           description: 削除成功（本文なし）
+        '403':
+          description: 作成者でも管理者でもない参加者
+          content:
+            application/json:
+              schema:
+                $ref: '#/components/schemas/Error'
         '404':
@@ -3854,2 +3865,156 @@ paths:
       - apiKeyAuth: []
+  /api/projects/{id}/members:
+    get:
+      summary: プロジェクトの参加者の一覧
+      operationId: get_api_projects_id_members
+      description: 参加者と管理者が使える。管理者は、参加者でなければ一覧に出ない。
+      parameters:
+      - name: id
+        in: path
+        required: true
+        schema:
+          type: integer
+      responses:
+        '200':
+          description: 成功
+          content:
+            application/json:
+              schema:
+                type: object
+                required: [members]
+                properties:
+                  members:
+                    type: array
+                    items:
+                      $ref: '#/components/schemas/ProjectMember'
+        '401':
+          description: 未認証
+          content:
+            application/json:
+              schema:
+                $ref: '#/components/schemas/Error'
+        '404':
+          description: プロジェクトが無い、または参加していない
+          content:
+            application/json:
+              schema:
+                $ref: '#/components/schemas/Error'
+      security:
+      - cookieAuth: []
+      - apiKeyAuth: []
+    post:
+      summary: プロジェクトの参加者の追加
+      operationId: post_api_projects_id_members
+      description: 作成者と管理者だけが追加できる。1 人あたり 1 時間に 30 回まで（追加できなかった要求も数える）。
+      parameters:
+      - name: id
+        in: path
+        required: true
+        schema:
+          type: integer
+      requestBody:
+        required: true
+        content:
+          application/json:
+            schema:
+              type: object
+              required: [loginName]
+              properties:
+                loginName:
+                  type: string
+                  description: 追加する人のログイン名。前後の空白は除く。
+      responses:
+        '200':
+          description: 既に参加者だった（変更なし）
+          content:
+            application/json:
+              schema:
+                $ref: '#/components/schemas/ProjectMember'
+        '201':
+          description: 追加した
+          content:
+            application/json:
+              schema:
+                $ref: '#/components/schemas/ProjectMember'
+        '400':
+          description: ログイン名が空
+          content:
+            application/json:
+              schema:
+                $ref: '#/components/schemas/Error'
+        '401':
+          description: 未認証
+          content:
+            application/json:
+              schema:
+                $ref: '#/components/schemas/Error'
+        '403':
+          description: 作成者でも管理者でもない参加者
+          content:
+            application/json:
+              schema:
+                $ref: '#/components/schemas/Error'
+        '404':
+          description: プロジェクトが無い、参加していない、またはそのログイン名の人がいない
+          content:
+            application/json:
+              schema:
+                $ref: '#/components/schemas/Error'
+        '429':
+          description: 追加の回数の上限
+          content:
+            application/json:
+              schema:
+                $ref: '#/components/schemas/Error'
+      security:
+      - cookieAuth: []
+      - apiKeyAuth: []
+  /api/projects/{id}/members/{userId}:
+    delete:
+      summary: プロジェクトの参加者の削除
+      operationId: delete_api_projects_id_members_userid
+      description: |
+        作成者と管理者は参加者を外せる。参加者は自分だけを外せる（抜ける）。作成者は外せない。
+        外れた人は、そのプロジェクトのアイテムなどを使えなくなり、そのプロジェクト用の API キーも 401 になる。
+      parameters:
+      - name: id
+        in: path
+        required: true
+        schema:
+          type: integer
+      - name: userId
+        in: path
+        required: true
+        schema:
+          type: integer
+      responses:
+        '204':
+          description: 削除成功（本文なし）
+        '400':
+          description: 作成者は外せない
+          content:
+            application/json:
+              schema:
+                $ref: '#/components/schemas/Error'
+        '401':
+          description: 未認証
+          content:
+            application/json:
+              schema:
+                $ref: '#/components/schemas/Error'
+        '403':
+          description: ほかの参加者を外そうとした
+          content:
+            application/json:
+              schema:
+                $ref: '#/components/schemas/Error'
+        '404':
+          description: プロジェクトが無い、参加していない、または対象が参加者ではない
+          content:
+            application/json:
+              schema:
+                $ref: '#/components/schemas/Error'
+      security:
+      - cookieAuth: []
+      - apiKeyAuth: []
   /api/projects/{id}/ai-chat-images:
@@ -4753,3 +4918,3 @@ paths:
         '404':
-          description: プロジェクトが存在しません
+          description: プロジェクトが存在しない、または参加していない
         '401':
@@ -6025,2 +6190,4 @@ paths:
       operationId: get_api_users
+      description: |
+        管理者には全員を返す。それ以外の人には、自分と、同じプロジェクトの参加者だけを返す。その場合、自分以外の `role` は含まない。
       responses:
@@ -6192,2 +6359,15 @@ components:
   schemas:
+    ProjectMember:
+      type: object
+      required: [id, loginName, displayName, isCreator]
+      properties:
+        id:
+          type: integer
+        loginName:
+          type: string
+        displayName:
+          type: string
+        isCreator:
+          type: boolean
+          description: プロジェクトの作成者か。作成者は参加者から外せない。
     Error:
diff --git a/mcp/README.md b/mcp/README.md
index fc35fb5a..a972223a 100644
--- a/mcp/README.md
+++ b/mcp/README.md
@@ -71,5 +71,5 @@ npm run build
 |--------|------|----------|
-| `list_projects` | プロジェクト一覧 | なし |
+| `list_projects` | API キーの持ち主が参加しているプロジェクトの一覧（管理者は全件） | なし |
 | `get_board` | 列・アイテム・settings（アイテムの説明は先頭 500 文字まで、`solution` は空文字。全文は `get_item`） | なし |
-| `set_active_project` | アクティブプロジェクト切替（API キーの持ち主だけに効く。その人の画面も切り替わる） | **必須** `activeProjectId` |
+| `set_active_project` | アクティブプロジェクト切替（API キーの持ち主だけに効く。その人の画面も切り替わる。参加しているプロジェクトだけを指定できる） | **必須** `activeProjectId` |
 | `get_item` | 番号で取得 | **必須** `number`；任意 `projectId` |
````

- [ ] **Step 2: 確かめてコミット**

Run: `python3 scripts/check-openapi-routes.py`
Expected: `ok: 145 operations match openapi + security policy`。`docs: プロジェクトの参加者の仕様と運用の注意を書く`

### Task 7: 全体の確認

- [ ] backend の全テスト（MySQL なし・あり）、frontend の全テスト、`npx tsc --noEmit -p tsconfig.app.json`、`npx ng build`
- [ ] 使い捨ての DB と実際のサーバで、ブラウザから確かめる: 参加者の表示と権限、ボードを開いたまま外されたときに別のプロジェクトへ移ること、最後の 1 つを失ったときの案内とフォーカス
