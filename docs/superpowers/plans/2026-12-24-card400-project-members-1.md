# #400 プロジェクトの参加者の権限 第 1 段階 実装プラン

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

> **実装前の版。** 正はコード。レビューで次の点を変えた。
> - 移行のロックは手書きの `GET_LOCK` ではなく、`named_lock.go` へ移した `acquireNamedLock` を使う。AI 画像のアップロードも同じ関数を使う。
> - 項目テンプレートの追加・変更・並べ替え・削除は、`routeProject` ではなく `routeAdmin`。
> - 表の比較は既存の `tableShape` を使い、作成のテストは、記録、途中の失敗、削除の 3 本に分けた。
> - `001_schema.sql` の `created_by_user_id` は `CREATE TABLE projects` に書き、`ALTER TABLE` では外部キーだけを足す。

**Goal:** 参加者の表と作成者の記録を足し、全 API の経路を分類する。権限は変えない。

**Architecture:** 設計書（`docs/superpowers/specs/2026-12-24-card400-project-members-design.md`）の「分けて出す順」の 1。`InitializeProjectMembers` が起動時に列・外部キー・表を足し、`CreateProject` が作成者を記録して最初の参加者にする。経路の分類はテストに置き、分類のない経路があると落とす。

**Tech Stack:** Go、MySQL 8.4

## Global Constraints

- 応答、権限、使用中のプロジェクトの動きは変えない。今いるユーザーの引き継ぎは第 3 段階で行い、ここでは入れない。
- `001_schema.sql` で作った表と、起動時の移行で足した表は同じ形にする。
- プロジェクトの削除と、参加者の追加や作成が重なるときのテストは、参加者の追加ができる第 3 段階で足す。
- 気をつける過去の知見: L-1208（同時の起動）、L-731（移行の途中の状態）、L-876（移行の完了の判定）、L-1213（テスト用 DB の削除の順）、L-7649（移行がスキーマの書き漏れを隠す）。

---

### Task 1: 経路の分類

**Files:**
- Create: `backend/internal/kanban/route_access_test.go`

**Interfaces:**
- Produces: `routeAccessTable map[routeAccess][]string`。第 3 段階で、`routeProject` の全経路を参加していない利用者で確かめるのに使う。`POST /api/projects` は誰でも成功するので除く。`PATCH /api/board/settings` は、配置を free から pack に変えたときだけアイテムを返すので、その条件で確かめる。

- [ ] **Step 1: 分類とテストを足す**

```diff
diff --git a/backend/internal/kanban/route_access_test.go b/backend/internal/kanban/route_access_test.go
new file mode 100644
index 0000000..1781cc6
--- /dev/null
+++ b/backend/internal/kanban/route_access_test.go
@@ -0,0 +1,230 @@
+package kanban
+
+import (
+	"net/http"
+	"net/http/httptest"
+	"strings"
+	"testing"
+)
+
+// routeAccess says whose data a route touches. Project membership has to be enforced on every
+// routeProject route.
+type routeAccess string
+
+const (
+	routePublic  routeAccess = "public"  // answers without a login
+	routeJob     routeAccess = "job"     // scheduler token or admin session; works on every project
+	routeAdmin   routeAccess = "admin"   // admins only
+	routeSelf    routeAccess = "self"    // only the caller's own account
+	routeShared  routeAccess = "shared"  // one copy for the whole workspace; may still name projects
+	routeProject routeAccess = "project" // reads or writes project data, or switches the project in use
+)
+
+// routeAccessTable classifies every registered route. A new route fails TestEveryRouteIsClassified
+// until it is added here, so nobody adds one without deciding who may use it.
+var routeAccessTable = map[routeAccess][]string{
+	routePublic: {
+		"GET /api/auth/github/callback",
+		"GET /api/auth/github/start",
+		"GET /api/auth/google/challenge",
+		"GET /api/health",
+		"GET /api/public-config",
+		"POST /api/auth/firebase",
+		"POST /api/auth/google",
+		"POST /api/auth/login",
+		"POST /api/auth/logout",
+	},
+	routeJob: {
+		"POST /api/ai-chat-images/purge",
+		"POST /api/archive/auto-archive",
+		"POST /api/recurring/run",
+		"POST /api/sessions/purge",
+		"POST /api/sprints/run-weekly",
+		"POST /api/trash/purge",
+	},
+	routeAdmin: {
+		"DELETE /api/command-templates/{id}",
+		"GET /api/security-audit",
+		"PATCH /api/command-templates/{id}",
+		"PATCH /api/users/{id}",
+		"POST /api/admin/repair-doubled-text",
+		"POST /api/command-templates",
+		"POST /api/command-templates/apply-to-all-items",
+		"POST /api/users",
+		"PUT /api/ai/credits",
+		"PUT /api/columns/{id}/projects",
+		"PUT /api/command-template-defaults",
+	},
+	routeSelf: {
+		"DELETE /api/users/me/api-keys/{id}",
+		"GET /api/auth/me",
+		"GET /api/users/me/api-keys",
+		"GET /api/users/me/github",
+		"GET /api/users/me/google",
+		"GET /api/weekly-reports",
+		"POST /api/auth/change-password",
+		"POST /api/auth/logout-all",
+		"POST /api/users/me/api-keys",
+		"POST /api/users/me/github/start",
+		"POST /api/users/me/google",
+		"PUT /api/weekly-reports",
+	},
+	routeShared: {
+		"DELETE /api/labels/{id}",
+		"GET /api/ai/credits",
+		"GET /api/ai/usage",
+		"GET /api/board/meta",
+		"GET /api/command-template-defaults",
+		"GET /api/command-templates",
+		"GET /api/header-menu",
+		"GET /api/labels",
+		"GET /api/list-filter",
+		"GET /api/users",
+		"PATCH /api/labels/{id}",
+		"POST /api/columns",
+		"POST /api/items/proofread",
+		"POST /api/labels",
+		"POST /api/link-previews",
+		"PUT /api/columns/order",
+		"PUT /api/header-menu",
+		"PUT /api/list-filter",
+	},
+	routeProject: {
+		"DELETE /api/code-line-records/{id}",
+		"DELETE /api/coverage-records/{id}",
+		"DELETE /api/item-templates/{id}",
+		"DELETE /api/items/by-number/{number}/ai-chat",
+		"DELETE /api/items/by-number/{number}/attachments/{id}",
+		"DELETE /api/items/by-number/{number}/comments/{id}",
+		"DELETE /api/items/{id}",
+		"DELETE /api/perf-records/{id}",
+		"DELETE /api/projects/{id}",
+		"DELETE /api/projects/{id}/ai-chat",
+		"DELETE /api/projects/{id}/ai-conversations/{cid}",
+		"DELETE /api/recurring-rules/{id}",
+		"DELETE /api/sprints/{id}",
+		"DELETE /api/trash/{id}",
+		"GET /api/archive",
+		"GET /api/backlog",
+		"GET /api/board",
+		"GET /api/code-line-records",
+		"GET /api/coverage-records",
+		"GET /api/coverage-records/{id}",
+		"GET /api/item-templates",
+		"GET /api/item-titles",
+		"GET /api/items/by-number/{number}",
+		"GET /api/items/by-number/{number}/ai-chat",
+		"GET /api/items/by-number/{number}/attachments",
+		"GET /api/items/by-number/{number}/attachments/{id}/content",
+		"GET /api/items/by-number/{number}/command-templates",
+		"GET /api/items/by-number/{number}/comments",
+		"GET /api/items/by-number/{number}/history",
+		"GET /api/items/{id}",
+		"GET /api/perf-records",
+		"GET /api/perf-records/{id}",
+		"GET /api/projects",
+		"GET /api/projects/{id}/ai-chat",
+		"GET /api/projects/{id}/ai-chat-images/{iid}/content",
+		"GET /api/projects/{id}/ai-conversations",
+		"GET /api/projects/{id}/ai-conversations/{cid}",
+		"GET /api/recurring-rules",
+		"GET /api/roadmap-embed",
+		"GET /api/roadmap-export",
+		"GET /api/sprint-weekly-rules",
+		"GET /api/sprints",
+		"GET /api/sprints/{id}",
+		"GET /api/todo-count",
+		"GET /api/trash",
+		"GET /api/weekly-reports/suggestions",
+		"PATCH /api/board/settings",
+		"PATCH /api/item-templates/{id}",
+		"PATCH /api/items/by-number/{number}/assignee",
+		"PATCH /api/items/by-number/{number}/comments/{id}",
+		"PATCH /api/items/by-number/{number}/status",
+		"PATCH /api/items/{id}",
+		"PATCH /api/items/{id}/acl",
+		"PATCH /api/projects/{id}",
+		"PATCH /api/projects/{id}/ai-proposals/{pid}",
+		"PATCH /api/recurring-rules/{id}",
+		"PATCH /api/sprint-weekly-rules/{id}",
+		"PATCH /api/sprints/{id}",
+		"POST /api/code-line-records",
+		"POST /api/coverage-records",
+		"POST /api/item-search",
+		"POST /api/item-templates",
+		"POST /api/items",
+		"POST /api/items/by-number/{number}/ai-chat",
+		"POST /api/items/by-number/{number}/attachments",
+		"POST /api/items/by-number/{number}/attachments/from-ai-chat-images",
+		"POST /api/items/by-number/{number}/comments",
+		"POST /api/items/refined",
+		"POST /api/items/{id}/restore",
+		"POST /api/items/{id}/unarchive",
+		"POST /api/perf-records",
+		"POST /api/pr-titles",
+		"POST /api/projects", // anyone may create one: the caller becomes its first member
+		"POST /api/projects/{id}/ai-chat",
+		"POST /api/projects/{id}/ai-chat-images",
+		"POST /api/recurring-rules",
+		"POST /api/sprints",
+		"POST /api/sprints/{id}/activate",
+		"POST /api/sprints/{id}/complete",
+		"POST /api/users/me/api-keys/projects/{projectId}",
+		"PUT /api/backlog/order",
+		"PUT /api/item-templates/order",
+		"PUT /api/items/by-number/{number}/command-templates",
+		"PUT /api/items/order",
+		"PUT /api/projects/order",
+		"PUT /api/sprints/{id}/items",
+	},
+}
+
+func TestEveryRouteIsClassified(t *testing.T) {
+	t.Parallel()
+	classified := map[string]routeAccess{}
+	for access, patterns := range routeAccessTable {
+		for _, p := range patterns {
+			if other, dup := classified[p]; dup {
+				t.Errorf("%s is both %s and %s", p, other, access)
+			}
+			classified[p] = access
+		}
+	}
+	for _, line := range registeredRoutes() {
+		pattern, _, _ := strings.Cut(line, "\t")
+		if _, ok := classified[pattern]; !ok {
+			t.Errorf("%s is not in routeAccessTable", pattern)
+		}
+		delete(classified, pattern)
+	}
+	for p := range classified {
+		t.Errorf("%s is in routeAccessTable but not registered", p)
+	}
+}
+
+// The middleware must let exactly the public and job routes through without a login.
+func TestRoutesWithoutLoginAreClassifiedAsSuch(t *testing.T) {
+	t.Parallel()
+	for access, patterns := range routeAccessTable {
+		for _, p := range patterns {
+			method, path, _ := strings.Cut(p, " ")
+			want := access == routePublic || access == routeJob
+			if got := sessionExempt(httptest.NewRequest(method, path, nil)); got != want {
+				t.Errorf("sessionExempt(%s) = %v, want %v for %s", p, got, want, access)
+			}
+		}
+	}
+}
+
+func TestAdminRoutesRejectMembers(t *testing.T) {
+	t.Parallel()
+	m := fresh()
+	h, session := NewHandler(m), memberSession(t, m)
+	for _, p := range routeAccessTable[routeAdmin] {
+		method, path, _ := strings.Cut(p, " ")
+		path = strings.ReplaceAll(path, "{id}", "1")
+		if res := requestWithCookie(h, method, path, `{}`, session); res.Code != http.StatusForbidden {
+			t.Errorf("%s as a member = %d %s, want 403", p, res.Code, res.Body)
+		}
+	}
+}
```

- [ ] **Step 2: 通ることを確かめる**

Run: `cd backend && go test ./internal/kanban -run 'RouteIsClassified|RoutesWithoutLogin|AdminRoutes'`
Expected: `ok`。`handler.go` に経路を 1 つ仮に足すと `TestEveryRouteIsClassified` が落ちる（確かめたら戻す）。

- [ ] **Step 3: コミット**

`test(api): 全経路が誰のデータを扱うかを分類する`

### Task 2: 参加者の表と作成者の記録

**Files:**
- Create: `backend/internal/kanban/project_members_migrate.go`、`backend/internal/kanban/project_members_migrate_test.go`
- Modify: `database/init/001_schema.sql`、`backend/cmd/server/migrations.go`、`backend/internal/kanban/project.go`、`backend/internal/kanban/migrate_schema.go`（コメント）
- Test: `backend/cmd/server/migrations_test.go`、`backend/internal/kanban/mysql_test.go`、`backend/internal/kanban/project_integration_test.go`、`backend/internal/kanban/users_migrate_test.go`

**Interfaces:**
- Produces: `MySQLRepository.InitializeProjectMembers(ctx) error`、表 `project_members(project_id, user_id, created_at)`、列 `projects.created_by_user_id`。
- `CreateProject(ctx, name)` の引数は変えない。`ctx` の利用者を作成者とする。

- [ ] **Step 1: 差分のうちテストを先に足し、失敗を確かめる**

Run: `cd backend && KANBAN_TEST_DSN=<使い捨ての DB> go test ./internal/kanban -run 'ProjectMembers|CreateProjectRecords'`
Expected: `InitializeProjectMembers` が未定義でビルドに失敗する。

- [ ] **Step 2: 実装を足す**

```diff
diff --git a/database/init/001_schema.sql b/database/init/001_schema.sql
index 78b986f..d0512a3 100644
--- a/database/init/001_schema.sql
+++ b/database/init/001_schema.sql
@@ -89,6 +89,18 @@ CREATE TABLE IF NOT EXISTS users (
  UNIQUE KEY uq_users_firebase_uid (firebase_uid),
  CONSTRAINT chk_users_role CHECK (role IN ('admin', 'member'))
 ) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
+ALTER TABLE projects
+ ADD COLUMN created_by_user_id BIGINT NULL,
+ ADD CONSTRAINT fk_projects_created_by FOREIGN KEY (created_by_user_id) REFERENCES users(id) ON DELETE SET NULL;
+CREATE TABLE IF NOT EXISTS project_members (
+ project_id BIGINT NOT NULL,
+ user_id BIGINT NOT NULL,
+ created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
+ PRIMARY KEY (project_id, user_id),
+ INDEX project_members_user_id (user_id),
+ CONSTRAINT fk_project_members_project FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE,
+ CONSTRAINT fk_project_members_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
+) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
 CREATE TABLE IF NOT EXISTS user_google_accounts (
  user_id BIGINT NOT NULL PRIMARY KEY,
  subject VARBINARY(255) NOT NULL UNIQUE,
diff --git a/backend/cmd/server/migrations.go b/backend/cmd/server/migrations.go
index 19ce7b4..1ac4e3d 100644
--- a/backend/cmd/server/migrations.go
+++ b/backend/cmd/server/migrations.go
@@ -57,6 +57,8 @@ func migrationSteps(repo kanban.MySQLRepository, getenv func(string) string) []m
 		{"InitializeComments", repo.InitializeComments},
 		{"InitializeAIChat", repo.InitializeAIChat},
 		{"InitializeUsers", repo.InitializeUsers},
+		// References both projects and users.
+		{"InitializeProjectMembers", repo.InitializeProjectMembers},
 		// project_ai_messages references users: it cannot be part of InitializeAIChat, which runs before InitializeUsers.
 		{"InitializeProjectAIChat", repo.InitializeProjectAIChat},
 		{"InitializeSessions", repo.InitializeSessions},
diff --git a/backend/cmd/server/migrations_test.go b/backend/cmd/server/migrations_test.go
index 8014f5d..0dda1a4 100644
--- a/backend/cmd/server/migrations_test.go
+++ b/backend/cmd/server/migrations_test.go
@@ -54,6 +54,7 @@ var startupOrder = []string{
 	"InitializeComments",
 	"InitializeAIChat",
 	"InitializeUsers",
+	"InitializeProjectMembers",
 	"InitializeProjectAIChat",
 	"InitializeSessions",
 	"InitializeUserAPIKeys",
diff --git a/backend/internal/kanban/migrate_schema.go b/backend/internal/kanban/migrate_schema.go
index 70dbed5..ef2f6a1 100644
--- a/backend/internal/kanban/migrate_schema.go
+++ b/backend/internal/kanban/migrate_schema.go
@@ -7,7 +7,8 @@ import (
 
 // マイグレーションが使う、スキーマの存在確認と「無ければ足す」の共通処理。
 // r.DB（接続プール）で実行する。名前付きロックと同じ接続で確かめる必要があるマイグレーション
-// （*sql.Conn を使うもの）は、これを使わない。
+// （*sql.Conn を使うもの）は、これを使わない。ほかのインスタンスを待たせるロックを別の接続で
+// 持っているだけなら、使ってよい（InitializeProjectMembers）。
 
 func (r MySQLRepository) tableExists(ctx context.Context, name string) (bool, error) {
 	var n int
diff --git a/backend/internal/kanban/mysql_test.go b/backend/internal/kanban/mysql_test.go
index 769ca30..94c6ea1 100644
--- a/backend/internal/kanban/mysql_test.go
+++ b/backend/internal/kanban/mysql_test.go
@@ -74,8 +74,9 @@ func mysqlTestDB(t *testing.T, suffix string) *sql.DB {
 		"weekly_reports",
 		"security_audit_events",
 		"user_github_accounts", "user_google_accounts", "user_api_keys",
-		"users",
+		"project_members",
 		"projects",
+		"users",
 		"board_settings",
 		"board_columns",
 		"board_revision",
@@ -179,6 +180,8 @@ func mysqlTestDB(t *testing.T, suffix string) *sql.DB {
 	if err = repo.InitializeUsers(t.Context()); err != nil {
 		t.Fatal(err)
 	}
+	// InitializeProjectMembers is left out on purpose: it would add whatever 001_schema.sql forgot,
+	// and TestInitializeProjectMembersMySQL compares the two.
 	// project_ai_messages references users, so it comes after InitializeUsers (same order as cmd/server).
 	if err = repo.InitializeProjectAIChat(t.Context()); err != nil {
 		t.Fatal(err)
diff --git a/backend/internal/kanban/project_integration_test.go b/backend/internal/kanban/project_integration_test.go
index e16ead8..d17d51a 100644
--- a/backend/internal/kanban/project_integration_test.go
+++ b/backend/internal/kanban/project_integration_test.go
@@ -57,6 +57,7 @@ func TestInitializeProjectsSeedsMainAndKeepsItemIdentity(t *testing.T) {
 	mustExec(t, db, `DROP TABLE IF EXISTS project_ai_proposals`)
 	mustExec(t, db, `DROP TABLE IF EXISTS project_ai_messages`)
 	mustExec(t, db, `DROP TABLE IF EXISTS project_ai_conversations`)
+	mustExec(t, db, `DROP TABLE IF EXISTS project_members`)
 	mustExec(t, db, `DROP TABLE projects`)
 
 	if err := r.InitializeProjects(ctx); err != nil {
diff --git a/backend/internal/kanban/users_migrate_test.go b/backend/internal/kanban/users_migrate_test.go
index 0ad164f..bc00c9e 100644
--- a/backend/internal/kanban/users_migrate_test.go
+++ b/backend/internal/kanban/users_migrate_test.go
@@ -25,6 +25,8 @@ func dropUsersTables(t *testing.T, db *sql.DB) {
 	// project_ai_conversations references users too, and project_ai_messages references it.
 	mustExec(t, db, `DROP TABLE IF EXISTS project_ai_conversations`)
 	mustExec(t, db, `ALTER TABLE items DROP FOREIGN KEY fk_items_created_by`)
+	mustExec(t, db, `ALTER TABLE projects DROP FOREIGN KEY fk_projects_created_by`)
+	mustExec(t, db, `DROP TABLE IF EXISTS project_members`)
 	mustExec(t, db, `DROP TABLE IF EXISTS user_github_accounts`)
 	mustExec(t, db, `DROP TABLE IF EXISTS user_google_accounts`)
 	mustExec(t, db, `DROP TABLE IF EXISTS user_api_keys`)
diff --git a/backend/internal/kanban/project.go b/backend/internal/kanban/project.go
index d310cf8..860559b 100644
--- a/backend/internal/kanban/project.go
+++ b/backend/internal/kanban/project.go
@@ -274,6 +274,8 @@ func (r MySQLRepository) ProjectExists(ctx context.Context, id int64) (bool, err
 	return true, nil
 }
 
+// CreateProject records the logged in user of ctx as the creator and first member, in the same
+// transaction as the project. Without a user (jobs, tools) the project has neither.
 func (r MySQLRepository) CreateProject(ctx context.Context, name string) (Project, error) {
 	name, err := normalizeProjectName(name)
 	if err != nil {
@@ -304,7 +306,11 @@ func (r MySQLRepository) CreateProject(ctx context.Context, name string) (Projec
 		return Project{}, err
 	}
 	rows.Close()
-	res, err := tx.ExecContext(ctx, `INSERT INTO projects(name, position) VALUES(?, ?)`, name, maxPos+1)
+	var creatorID *int64
+	if u, ok := CurrentUser(ctx); ok {
+		creatorID = &u.ID
+	}
+	res, err := tx.ExecContext(ctx, `INSERT INTO projects(name, position, created_by_user_id) VALUES(?, ?, ?)`, name, maxPos+1, creatorID)
 	if err != nil {
 		return Project{}, err
 	}
@@ -315,6 +321,11 @@ func (r MySQLRepository) CreateProject(ctx context.Context, name string) (Projec
 	if _, err = tx.ExecContext(ctx, `INSERT IGNORE INTO item_number_sequence(project_id, next_number) VALUES(?, 1)`, id); err != nil {
 		return Project{}, err
 	}
+	if creatorID != nil {
+		if _, err = tx.ExecContext(ctx, `INSERT INTO project_members(project_id, user_id) VALUES(?, ?)`, id, *creatorID); err != nil {
+			return Project{}, err
+		}
+	}
 	p, err := loadProject(ctx, tx, id)
 	if err != nil {
 		return Project{}, err
diff --git a/backend/internal/kanban/project_members_migrate.go b/backend/internal/kanban/project_members_migrate.go
new file mode 100644
index 0000000..3419719
--- /dev/null
+++ b/backend/internal/kanban/project_members_migrate.go
@@ -0,0 +1,65 @@
+package kanban
+
+import (
+	"context"
+	"fmt"
+	"time"
+)
+
+// Keep in sync with database/init/001_schema.sql (project_members).
+const projectMembersDDL = `CREATE TABLE IF NOT EXISTS project_members (
+ project_id BIGINT NOT NULL,
+ user_id BIGINT NOT NULL,
+ created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
+ PRIMARY KEY (project_id, user_id),
+ INDEX project_members_user_id (user_id),
+ CONSTRAINT fk_project_members_project FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE,
+ CONSTRAINT fk_project_members_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
+) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci`
+
+const projectMembersMigrateLock = "scrumboard_project_members_migrate"
+
+// InitializeProjectMembers adds projects.created_by_user_id and project_members. It must run after
+// InitializeProjects and InitializeUsers. Existing projects keep a NULL creator: nobody recorded it.
+//
+// The checks and the DDL are separate statements, so a named lock keeps two instances that start
+// together from both adding the column. The lock belongs to its connection: it is taken and
+// released on conn, while the DDL runs on the pool.
+func (r MySQLRepository) InitializeProjectMembers(ctx context.Context) error {
+	conn, err := r.DB.Conn(ctx)
+	if err != nil {
+		return fmt.Errorf("project_members connection: %w", err)
+	}
+	defer conn.Close()
+	var locked int
+	if err := conn.QueryRowContext(ctx, "SELECT GET_LOCK(?, ?)", projectMembersMigrateLock, migrateLockWaitSeconds).Scan(&locked); err != nil {
+		return fmt.Errorf("project_members migrate lock: %w", err)
+	}
+	if locked != 1 {
+		return fmt.Errorf("project_members migrate lock busy")
+	}
+	defer func() {
+		release, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
+		defer cancel()
+		_, _ = conn.ExecContext(release, "SELECT RELEASE_LOCK(?)", projectMembersMigrateLock)
+	}()
+	if _, err := r.addColumnIfMissing(ctx, "projects", "created_by_user_id",
+		"ALTER TABLE projects ADD COLUMN created_by_user_id BIGINT NULL"); err != nil {
+		return err
+	}
+	// Checked apart from the column: a start that stopped between the two still gets the constraint.
+	exists, err := r.foreignKeyExists(ctx, "projects", "fk_projects_created_by")
+	if err != nil {
+		return fmt.Errorf("check fk_projects_created_by: %w", err)
+	}
+	if !exists {
+		if _, err := r.DB.ExecContext(ctx, `ALTER TABLE projects
+ ADD CONSTRAINT fk_projects_created_by FOREIGN KEY (created_by_user_id) REFERENCES users(id) ON DELETE SET NULL`); err != nil {
+			return fmt.Errorf("add fk_projects_created_by: %w", err)
+		}
+	}
+	if _, err := r.DB.ExecContext(ctx, projectMembersDDL); err != nil {
+		return fmt.Errorf("create project_members: %w", err)
+	}
+	return nil
+}
diff --git a/backend/internal/kanban/project_members_migrate_test.go b/backend/internal/kanban/project_members_migrate_test.go
new file mode 100644
index 0000000..cef4a31
--- /dev/null
+++ b/backend/internal/kanban/project_members_migrate_test.go
@@ -0,0 +1,147 @@
+package kanban
+
+import (
+	"context"
+	"database/sql"
+	"encoding/json"
+	"net/http"
+	"sync"
+	"testing"
+	"time"
+)
+
+func showCreateTable(t *testing.T, db *sql.DB, table string) string {
+	t.Helper()
+	var name, ddl string
+	if err := db.QueryRow("SHOW CREATE TABLE "+table).Scan(&name, &ddl); err != nil {
+		t.Fatal(err)
+	}
+	return ddl
+}
+
+// A database from before this migration, a half migrated one and a new one (001_schema.sql) all end
+// up with the same tables, and running it again changes nothing.
+func TestInitializeProjectMembersMySQL(t *testing.T) {
+	db := mysqlTestDB(t, "")
+	r := MySQLRepository{DB: db}
+	wantProjects, wantMembers := showCreateTable(t, db, "projects"), showCreateTable(t, db, "project_members")
+
+	for _, tc := range []struct {
+		name string
+		undo []string
+	}{
+		{"already migrated", nil},
+		{"before the migration", []string{
+			`DROP TABLE project_members`,
+			`ALTER TABLE projects DROP FOREIGN KEY fk_projects_created_by`,
+			`ALTER TABLE projects DROP COLUMN created_by_user_id`,
+		}},
+		{"stopped after the column", []string{
+			`DROP TABLE project_members`,
+			`ALTER TABLE projects DROP FOREIGN KEY fk_projects_created_by`,
+			`ALTER TABLE projects DROP INDEX fk_projects_created_by`,
+		}},
+		{"stopped before the table", []string{`DROP TABLE project_members`}},
+	} {
+		t.Run(tc.name, func(t *testing.T) {
+			for _, q := range tc.undo {
+				mustExec(t, db, q)
+			}
+			if err := r.InitializeProjectMembers(t.Context()); err != nil {
+				t.Fatal(err)
+			}
+			if got := showCreateTable(t, db, "projects"); got != wantProjects {
+				t.Errorf("projects =\n%s\nwant\n%s", got, wantProjects)
+			}
+			if got := showCreateTable(t, db, "project_members"); got != wantMembers {
+				t.Errorf("project_members =\n%s\nwant\n%s", got, wantMembers)
+			}
+		})
+	}
+}
+
+func TestInitializeProjectMembersConcurrentStartsMySQL(t *testing.T) {
+	db := mysqlTestDB(t, "")
+	r := MySQLRepository{DB: db}
+	mustExec(t, db, `DROP TABLE project_members`)
+	mustExec(t, db, `ALTER TABLE projects DROP FOREIGN KEY fk_projects_created_by`)
+	mustExec(t, db, `ALTER TABLE projects DROP COLUMN created_by_user_id`)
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
+}
+
+func TestCreateProjectRecordsCreatorMySQL(t *testing.T) {
+	db := mysqlTestDB(t, "")
+	r := MySQLRepository{DB: db}
+	u, err := r.CreateUser(t.Context(), UserCreateInput{LoginName: "creator", DisplayName: "Creator", Password: "password-1", Role: RoleMember})
+	if err != nil {
+		t.Fatal(err)
+	}
+	creatorAndMembers := func(id int64) (creator sql.NullInt64, members []int64) {
+		t.Helper()
+		if err := db.QueryRow(`SELECT created_by_user_id FROM projects WHERE id=?`, id).Scan(&creator); err != nil {
+			t.Fatal(err)
+		}
+		rows, err := db.Query(`SELECT user_id FROM project_members WHERE project_id=?`, id)
+		if err != nil {
+			t.Fatal(err)
+		}
+		defer rows.Close()
+		for rows.Next() {
+			var m int64
+			if err := rows.Scan(&m); err != nil {
+				t.Fatal(err)
+			}
+			members = append(members, m)
+		}
+		if err := rows.Err(); err != nil {
+			t.Fatal(err)
+		}
+		return creator, members
+	}
+
+	session, err := r.CreateSession(t.Context(), u.ID, time.Now().UTC())
+	if err != nil {
+		t.Fatal(err)
+	}
+	res := requestWithCookie(NewHandler(r), http.MethodPost, "/api/projects", `{"name":"mine"}`, session.ID)
+	var p Project
+	if err := json.Unmarshal(res.Body.Bytes(), &p); err != nil || res.Code != http.StatusCreated {
+		t.Fatalf("POST /api/projects = %d %s, %v", res.Code, res.Body, err)
+	}
+	if creator, members := creatorAndMembers(p.ID); creator.Int64 != u.ID || len(members) != 1 || members[0] != u.ID {
+		t.Errorf("creator = %v, members = %v, want %d for both", creator, members, u.ID)
+	}
+
+	anonymous, err := r.CreateProject(context.Background(), "nobody's")
+	if err != nil {
+		t.Fatal(err)
+	}
+	if creator, members := creatorAndMembers(anonymous.ID); creator.Valid || len(members) != 0 {
+		t.Errorf("without a user: creator = %v, members = %v, want none", creator, members)
+	}
+
+	// Deleting the user keeps the project; deleting the project removes its members.
+	mustExec(t, db, `DELETE FROM users WHERE id=?`, u.ID)
+	if creator, members := creatorAndMembers(p.ID); creator.Valid || len(members) != 0 {
+		t.Errorf("after deleting the user: creator = %v, members = %v, want none", creator, members)
+	}
+	mustExec(t, db, `INSERT INTO project_members(project_id, user_id) SELECT ?, MIN(id) FROM users`, anonymous.ID)
+	if err := r.DeleteProject(t.Context(), anonymous.ID); err != nil {
+		t.Fatal(err)
+	}
+	var left int
+	if err := db.QueryRow(`SELECT COUNT(*) FROM project_members WHERE project_id=?`, anonymous.ID).Scan(&left); err != nil || left != 0 {
+		t.Errorf("members left after deleting the project = %d, %v", left, err)
+	}
+}
```

- [ ] **Step 3: 通ることを確かめる**

Run: 上と同じ。続けて `go vet ./...`、全件のテスト（メモリ版と実 MySQL）。
Expected: すべて成功。`./internal/kanban` のトップレベルのテストは 1274 件。

- [ ] **Step 4: コミット**

`feat(projects): 参加者の表を足し、作成者を記録して最初の参加者にする`
