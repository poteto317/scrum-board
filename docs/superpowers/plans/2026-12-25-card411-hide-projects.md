# プロジェクトの表示・非表示 Implementation Plan（#411）

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** ヘッダーのプロジェクトの選択の一覧から、使わないプロジェクトを利用者ごとに隠せるようにする。

**Architecture:** 隠した組（利用者とプロジェクト）を `user_hidden_projects` に持ち、`GET /api/projects` の `hiddenProjectIds` で返し、`PUT /api/projects/{id}/hidden` で 1 件ずつ変える。画面は `ProjectVisibility` が値と保存を持ち、`ProjectSwitcher` が一覧から除く。

**Tech Stack:** Go 1.26（net/http、database/sql）、MySQL 8.4、Angular 22（signals）、Vitest。

設計書: `docs/superpowers/specs/2026-12-25-card411-hide-projects-design.md`

## Global Constraints

- 隠すのはヘッダーの選択の一覧だけ。`projects` の応答、管理画面、検索、URL の動きは変えない。
- 開いているプロジェクトは、隠していても一覧に出す。
- 使えないプロジェクトは、無いプロジェクトと同じ 404。
- コミットは、レビューの後にまとめて行う。

## Task 1: サーバー

**Interfaces:**
- Produces: `ListHiddenProjectIDs(ctx) ([]int64, error)`、`SetProjectHidden(ctx, projectID int64, hidden bool) error`、`GET /api/projects` → `{"projects": [...], "hiddenProjectIds": [...]}`、`PUT /api/projects/{id}/hidden` `{"hidden": bool}` → 同じ形。

- [ ] **Step 1: テストを書く**

`backend/internal/kanban/user_hidden_project_test.go`（新規）

````go
package kanban

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"
)

func TestHiddenProjectsBelongToTheUser(t *testing.T) {
	t.Parallel()
	m := fresh()
	memberSession(t, m)
	checkHiddenProjects(t, NewHandler(m), HandlerTestSessionID, "mem-sess", 2)
}

func TestHiddenProjectsBelongToTheUserMySQL(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	admin := apiKeyTestUser(t, r, "hider", RoleAdmin)
	member := joinProjects(t, r, apiKeyTestUser(t, r, "other", RoleMember), 1)
	var sessions [2]string
	for i, u := range []User{admin, member} {
		s, err := r.CreateSession(t.Context(), u.ID, time.Now().UTC())
		if err != nil {
			t.Fatal(err)
		}
		sessions[i] = s.ID
	}
	checkHiddenProjects(t, NewHandler(r), sessions[0], sessions[1], member.ID)
}

// admin may use every project. memberID is the user of member, who is in project 1.
func checkHiddenProjects(t *testing.T, h http.Handler, admin, member string, memberID int64) {
	t.Helper()
	call := func(session, method, path, body string, want int) []byte {
		t.Helper()
		res := requestWithCookie(h, method, path, body, session)
		if res.Code != want {
			t.Fatalf("%s %s %s = %d %s, want %d", method, path, body, res.Code, res.Body, want)
		}
		return res.Body.Bytes()
	}
	wantHidden := func(name, session string, want ...int64) {
		t.Helper()
		var got struct {
			Projects         []Project
			HiddenProjectIDs []int64
		}
		if err := json.Unmarshal(call(session, "GET", "/api/projects", "", 200), &got); err != nil {
			t.Fatal(err)
		}
		if got.HiddenProjectIDs == nil || fmt.Sprint(got.HiddenProjectIDs) != fmt.Sprint(want) {
			t.Errorf("%s: hidden = %#v, want %v", name, got.HiddenProjectIDs, want)
		}
		for _, id := range want {
			found := false
			for _, p := range got.Projects {
				found = found || p.ID == id
			}
			if !found {
				t.Errorf("%s: the hidden project %d is missing from projects", name, id)
			}
		}
	}
	var mine Project
	if err := json.Unmarshal(call(admin, "POST", "/api/projects", `{"name":"mine"}`, 201), &mine); err != nil {
		t.Fatal(err)
	}
	hide := func(id int64) string { return "/api/projects/" + itoa(id) + "/hidden" }

	wantHidden("nothing hidden yet", admin, []int64{}...)
	if got := string(call(admin, "PUT", hide(mine.ID), `{"hidden":true}`, 200)); got != "{\"hidden\":true}\n" {
		t.Errorf("PUT answered %q", got)
	}
	call(admin, "PUT", hide(mine.ID), `{"hidden":true}`, 200) // again
	call(admin, "PUT", hide(1), `{"hidden":true}`, 200)
	wantHidden("both hidden", admin, 1, mine.ID)
	wantHidden("someone else", member)
	call(admin, "PUT", hide(1), `{"hidden":false}`, 200)
	call(admin, "PUT", hide(1), `{"hidden":false}`, 200) // again
	wantHidden("one shown again", admin, mine.ID)

	for _, body := range []string{`{}`, `{"hidden":null}`, `{"hidden":"true"}`, `{"hidden":true,"x":1}`} {
		call(admin, "PUT", hide(mine.ID), body, 400)
	}
	call(admin, "PUT", "/api/projects/0/hidden", `{"hidden":true}`, 400)
	for _, body := range []string{`{"hidden":true}`, `{"hidden":false}`} {
		call(admin, "PUT", hide(999999), body, 404)
		call(member, "PUT", hide(mine.ID), body, 404)
	}
	call("", "PUT", hide(1), `{"hidden":true}`, 401)

	// Out of the project: not named any more. In again: shown, although it was hidden before.
	members := "/api/projects/" + itoa(mine.ID) + "/members"
	login := loginOf(t, h, admin, memberID)
	join := func(want int) { t.Helper(); call(admin, "POST", members, `{"loginName":"`+login+`"}`, want) }
	join(201)
	call(member, "PUT", hide(mine.ID), `{"hidden":true}`, 200)
	wantHidden("member hid it", member, mine.ID)
	join(200) // already a member: the choice stays
	wantHidden("added twice", member, mine.ID)
	call(admin, "DELETE", members+"/"+itoa(memberID), "", 204)
	wantHidden("removed", member)
	join(201)
	wantHidden("joined again", member)
	call(member, "PUT", hide(mine.ID), `{"hidden":true}`, 200)
	call(admin, "DELETE", members+"/"+itoa(memberID), "", 204)
	call(admin, "POST", "/api/projects/"+itoa(mine.ID)+"/invitations", `{"loginName":"`+login+`"}`, 201)
	var received struct{ Invitations []struct{ ID int64 } }
	if err := json.Unmarshal(call(member, "GET", "/api/invitations", "", 200), &received); err != nil || len(received.Invitations) != 1 {
		t.Fatalf("invitations = %+v, %v", received, err)
	}
	call(member, "POST", "/api/invitations/"+itoa(received.Invitations[0].ID)+"/accept", `{}`, 200)
	wantHidden("joined by invitation", member)
	wantHidden("the other user keeps the choice", admin, mine.ID)
}

func loginOf(t *testing.T, h http.Handler, admin string, userID int64) string {
	t.Helper()
	var users []User
	res := requestWithCookie(h, "GET", "/api/users", "", admin)
	if err := json.Unmarshal(res.Body.Bytes(), &users); err != nil {
		t.Fatalf("%v: %s", err, res.Body)
	}
	for _, u := range users {
		if u.ID == userID {
			return u.LoginName
		}
	}
	t.Fatalf("no user %d in %s", userID, res.Body)
	return ""
}

func TestHiddenProjectRowsGoWithUserAndProjectMySQL(t *testing.T) {
	db := mysqlTestDB(t, "")
	r := MySQLRepository{DB: db}
	p, err := r.CreateProject(t.Context(), "gone")
	if err != nil {
		t.Fatal(err)
	}
	u := joinProjects(t, r, apiKeyTestUser(t, r, "hider", RoleMember), 1, p.ID)
	ctx := withUser(t.Context(), u)
	for _, id := range []int64{1, p.ID} {
		if err := r.SetProjectHidden(ctx, id, true); err != nil {
			t.Fatal(err)
		}
	}
	want := func(name string, n int) {
		t.Helper()
		var got int
		if err := db.QueryRow(`SELECT COUNT(*) FROM user_hidden_projects`).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != n {
			t.Errorf("%s: %d rows, want %d", name, got, n)
		}
	}
	want("both hidden", 2)
	mustExec(t, db, `DELETE FROM projects WHERE id=?`, p.ID)
	want("project deleted", 1)
	mustExec(t, db, `DELETE FROM users WHERE id=?`, u.ID)
	want("user deleted", 0)
}

func TestInitializeUserHiddenProjectsMySQL(t *testing.T) {
	db := mysqlTestDB(t, "")
	want := tableShape(t, db, "user_hidden_projects")
	mustExec(t, db, `DROP TABLE user_hidden_projects`)
	for range 2 {
		if err := (MySQLRepository{DB: db}).InitializeUserHiddenProjects(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if got := tableShape(t, db, "user_hidden_projects"); got != want {
		t.Errorf("got\n%s\nwant (001_schema.sql)\n%s", got, want)
	}
}
````

- [ ] **Step 2: コンパイルできずに落ちることを確かめる**

Run: `cd backend && go vet ./internal/kanban`
Expected: `undefined: ... InitializeUserHiddenProjects`

- [ ] **Step 3: 実装する**

`backend/internal/kanban/user_hidden_project_migrate.go`（新規）

````go
package kanban

import (
	"context"
	"fmt"
)

// Keep in sync with database/init/001_schema.sql (user_hidden_projects).
const userHiddenProjectsDDL = `CREATE TABLE IF NOT EXISTS user_hidden_projects (
 user_id BIGINT NOT NULL,
 project_id BIGINT NOT NULL,
 PRIMARY KEY (user_id, project_id),
 INDEX user_hidden_projects_project_id (project_id),
 CONSTRAINT fk_user_hidden_projects_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
 CONSTRAINT fk_user_hidden_projects_project FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci`

func (r MySQLRepository) InitializeUserHiddenProjects(ctx context.Context) error {
	if _, err := r.DB.ExecContext(ctx, userHiddenProjectsDDL); err != nil {
		return fmt.Errorf("create user_hidden_projects: %w", err)
	}
	return nil
}
````

`backend/internal/kanban/user_hidden_project.go`（新規）

````go
package kanban

import (
	"context"
	"errors"
	"fmt"

	"github.com/go-sql-driver/mysql"
)

// ListHiddenProjectIDs returns the projects the user of ctx took out of the project menu, by id.
// It may name projects the user can no longer use.
func (r MySQLRepository) ListHiddenProjectIDs(ctx context.Context) ([]int64, error) {
	user, ok := CurrentUser(ctx)
	if !ok {
		return nil, nil
	}
	ids, err := queryIDs(ctx, r.DB, `SELECT project_id FROM user_hidden_projects WHERE user_id=? ORDER BY project_id`, user.ID)
	if err != nil {
		return nil, fmt.Errorf("list hidden projects of user %d: %w", user.ID, err)
	}
	return ids, nil
}

// SetProjectHidden takes the project out of the project menu of the user of ctx, or puts it back.
func (r MySQLRepository) SetProjectHidden(ctx context.Context, projectID int64, hidden bool) error {
	user, ok := CurrentUser(ctx)
	if !ok {
		return errViewSettingsUser
	}
	exists, err := r.ProjectExists(ctx, projectID)
	if err != nil {
		return err
	}
	if !exists {
		return ErrNotFound
	}
	if !hidden {
		return showProject(ctx, r.DB, projectID, user.ID)
	}
	_, err = r.DB.ExecContext(ctx, `
INSERT INTO user_hidden_projects(user_id, project_id) VALUES(?, ?)
ON DUPLICATE KEY UPDATE project_id=VALUES(project_id)`, user.ID, projectID)
	var m *mysql.MySQLError
	if errors.As(err, &m) && m.Number == 1452 {
		return ErrNotFound // the project was deleted after the check
	}
	if err != nil {
		return fmt.Errorf("hide project %d from user %d: %w", projectID, user.ID, err)
	}
	return nil
}

func showProject(ctx context.Context, e sqlExecer, projectID, userID int64) error {
	if _, err := e.ExecContext(ctx, `DELETE FROM user_hidden_projects WHERE user_id=? AND project_id=?`, userID, projectID); err != nil {
		return fmt.Errorf("show project %d to user %d: %w", projectID, userID, err)
	}
	return nil
}
````

`backend/internal/kanban/user_hidden_project_handler.go`（新規）

````go
package kanban

import (
	"net/http"
	"slices"
)

// hiddenAmong returns which of projects the caller of r took out of the project menu.
func (h handler) hiddenAmong(r *http.Request, projects []Project) ([]int64, error) {
	ids, err := h.repo.ListHiddenProjectIDs(r.Context())
	if err != nil {
		return nil, err
	}
	out := []int64{}
	for _, id := range ids {
		if slices.ContainsFunc(projects, func(p Project) bool { return p.ID == id }) {
			out = append(out, id)
		}
	}
	return out, nil
}

func (h handler) putProjectHidden(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireUser(w, r); !ok {
		return
	}
	n, ok := projectPathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Hidden *bool `json:"hidden"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Hidden == nil {
		invalid(w, "hidden を true か false で指定してください。")
		return
	}
	if err := h.repo.SetProjectHidden(r.Context(), n, *in.Hidden); err != nil {
		failProject(w, err)
		return
	}
	reply(w, 200, map[string]bool{"hidden": *in.Hidden})
}
````

`database/init/001_schema.sql`

変更前:

````sql
 CONSTRAINT fk_user_active_projects_project FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
````

変更後:

````sql
 CONSTRAINT fk_user_active_projects_project FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
CREATE TABLE IF NOT EXISTS user_hidden_projects (
 user_id BIGINT NOT NULL,
 project_id BIGINT NOT NULL,
 PRIMARY KEY (user_id, project_id),
 INDEX user_hidden_projects_project_id (project_id),
 CONSTRAINT fk_user_hidden_projects_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
 CONSTRAINT fk_user_hidden_projects_project FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
````

`backend/cmd/server/migrations.go`

変更前:

````go
		{"InitializeUserActiveProjects", repo.InitializeUserActiveProjects},
````

変更後:

````go
		{"InitializeUserActiveProjects", repo.InitializeUserActiveProjects},
		{"InitializeUserHiddenProjects", repo.InitializeUserHiddenProjects},
````

`backend/cmd/server/migrations_test.go`

変更前:

````go
	"InitializeUserActiveProjects",
````

変更後:

````go
	"InitializeUserActiveProjects",
	"InitializeUserHiddenProjects",
````

`backend/internal/kanban/project_member_repo.go`

変更前:

````go
	n, err := res.RowsAffected()
	return n > 0, err
}
````

変更後:

````go
	n, err := res.RowsAffected()
	if err != nil || n == 0 {
		return false, err
	}
	// Hidden before leaving: without this the project just joined would not be in the menu.
	return true, showProject(ctx, tx, projectID, userID)
}
````

`backend/internal/kanban/project_handler.go`

変更前:

````go
	reply(w, 200, map[string][]Project{"projects": projectsFor(r, projects)})
}

// projectsFor
````

変更後:

````go
	hidden, err := h.hiddenAmong(r, projects)
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, map[string]any{"projects": projectsFor(r, projects), "hiddenProjectIds": hidden})
}

// projectsFor
````

変更前:

````go
	mux.HandleFunc("PUT /api/projects/order", h.reorderProjects)
````

変更後:

````go
	mux.HandleFunc("PUT /api/projects/order", h.reorderProjects)
	mux.HandleFunc("PUT /api/projects/{id}/hidden", h.putProjectHidden)
````

`backend/internal/kanban/model.go`

変更前:

````go
	DeleteProject(context.Context, int64) error
````

変更後:

````go
	DeleteProject(context.Context, int64) error
	// ListHiddenProjectIDs returns the projects the user of ctx took out of the project menu, by id.
	// It may name projects the user can no longer use.
	ListHiddenProjectIDs(context.Context) ([]int64, error)
	// SetProjectHidden: ErrNotFound when the user of ctx cannot use the project.
	SetProjectHidden(ctx context.Context, projectID int64, hidden bool) error
````

`backend/internal/kanban/handler_test.go`

変更前:

````go
	userActive           map[int64]int64        // user_active_projects
````

変更後:

````go
	userActive           map[int64]int64        // user_active_projects
	hiddenProjects       map[viewKey]bool       // user_hidden_projects
````

変更前:

````go
	members[userID] = append(members[userID], projectID)
	return true, nil
}
````

変更後:

````go
	members[userID] = append(members[userID], projectID)
	delete(m.hiddenProjects, viewKey{userID, projectID})
	return true, nil
}

func (m *memoryRepo) ListHiddenProjectIDs(ctx context.Context) ([]int64, error) {
	user, ok := CurrentUser(ctx)
	if !ok {
		return nil, nil
	}
	var ids []int64
	for key := range m.hiddenProjects {
		if key.userID == user.ID {
			ids = append(ids, key.projectID)
		}
	}
	slices.Sort(ids)
	return ids, nil
}

func (m *memoryRepo) SetProjectHidden(ctx context.Context, projectID int64, hidden bool) error {
	user, ok := CurrentUser(ctx)
	if !ok {
		return errViewSettingsUser
	}
	if !m.usableProject(ctx, projectID) {
		return ErrNotFound
	}
	if !hidden {
		delete(m.hiddenProjects, viewKey{user.ID, projectID})
		return nil
	}
	if m.hiddenProjects == nil {
		m.hiddenProjects = map[viewKey]bool{}
	}
	m.hiddenProjects[viewKey{user.ID, projectID}] = true
	return nil
}
````

`backend/internal/kanban/revision_bump.go`

変更前:

````go
	"PUT /api/header-menu", "PUT /api/list-filter", "PUT /api/weekly-reports",
````

変更後:

````go
	"PUT /api/header-menu", "PUT /api/list-filter", "PUT /api/weekly-reports", "PUT /api/projects/{id}/hidden",
````

`backend/internal/kanban/route_access_test.go`

変更前:

````go
		"PUT /api/projects/order",
````

変更後:

````go
		"PUT /api/projects/order",
		"PUT /api/projects/{id}/hidden",
````

`backend/internal/kanban/trial_gate_test.go`

変更前:

````go
	"PUT /api/projects/order",
````

変更後:

````go
	"PUT /api/projects/order",
	"PUT /api/projects/{id}/hidden",
````

`backend/internal/kanban/mysql_test.go`

変更前:

````go
"user_active_projects", "user_ai_daily_usage"
````

変更後:

````go
"user_active_projects", "user_hidden_projects", "user_ai_daily_usage"
````

変更前:

````go
InitializeUserActiveProjects, InitializeUserAIDailyUsage
````

変更後:

````go
InitializeUserActiveProjects, InitializeUserHiddenProjects, InitializeUserAIDailyUsage
````

`backend/internal/kanban/project_integration_test.go`

変更前:

````go
`DROP TABLE IF EXISTS user_active_projects`
````

変更後:

````go
`DROP TABLE IF EXISTS user_active_projects, user_hidden_projects`
````

`backend/internal/kanban/users_migrate_test.go`

変更前:

````go
`DROP TABLE IF EXISTS user_active_projects`
````

変更後:

````go
`DROP TABLE IF EXISTS user_active_projects, user_hidden_projects`
````

`backend/internal/kanban/trial_purge_integration_test.go`

変更前:

````go
	insert(`INSERT INTO user_ai_daily_usage(
````

変更後:

````go
	insert(`INSERT INTO user_hidden_projects(user_id, project_id) VALUES(?, ?)`, userID, projectID)
	insert(`INSERT INTO user_ai_daily_usage(
````

`backend/internal/kanban/project_outsider_routes_test.go`

変更前:

````go
	"PUT /api/projects/order": 
````

変更後:

````go
	"PUT /api/projects/{id}/hidden":                                      {path: "/api/projects/{P}/hidden", body: `{"hidden":true}`},
	"PUT /api/projects/order": 
````

`backend/internal/kanban/revision_bump_routes_test.go`

変更前:

````go
	check("list-filter", http.MethodPut,
````

変更後:

````go
	check("hidden project", http.MethodPut, "/api/projects/1/hidden", `{"hidden":true}`, http.StatusOK)
	check("list-filter", http.MethodPut,
````

`backend/internal/kanban/project_key_scope_test.go`

変更前:

````go
	check("GET", "/api/board?projectId=2&projectId=1", "", 400)
````

変更後:

````go
	check("PUT", "/api/projects/2/hidden", `{"hidden":true}`, 403)
	check("GET", "/api/board?projectId=2&projectId=1", "", 400)
````

- [ ] **Step 4: 通ることを確かめる**

Run: `cd backend && go test ./...`（`KANBAN_TEST_DSN` なしと、ありの両方で全件）
Expected: PASS

- [ ] **Step 5: 文書**

`README.md`

変更前:

````text
`user_active_projects`（利用者ごとの使用中のプロジェクト）、
````

変更後:

````text
`user_active_projects`（利用者ごとの使用中のプロジェクト）、`user_hidden_projects`（利用者ごとの、選択の一覧から隠したプロジェクト）、
````

変更前:

````text
project_members, user_active_projects, user_ai_daily_usage
````

変更後:

````text
project_members, user_active_projects, user_hidden_projects, user_ai_daily_usage
````

変更前:

````text
  workspace-setting-sync.ts  上の 1 プロジェクト分の読み込みと保存
````

変更後:

````text
  workspace-setting-sync.ts  上の 1 プロジェクト分の読み込みと保存
  project-visibility.ts      ヘッダーの選択の一覧から隠したプロジェクトと、その保存
````

`docs/api.md`

変更前:

````text
できます（作成者と管理者）。
````

変更後:

````text
できます（作成者と管理者）。`hiddenProjectIds` は、呼んだ人が画面の選択の一覧から隠したプロジェクトの id です。`projects` からは除きません。
- `PUT /api/projects/{id}/hidden` に `{"hidden": true}` を送ると、画面のヘッダーの選択の一覧から、そのプロジェクトを隠します（`false` で戻します）。自分だけの設定で、ほかの参加者には影響しません。プロジェクト限定の API キーでは使えません。新しく参加すると、表示に戻ります。
````

`docs/openapi.yaml`

変更前:

````yaml
        参加しているプロジェクトだけを返す（管理者は全件）。各項目の `canManage` は、参加者の管理とプロジェクトの削除ができるか（作成者と管理者が true）。
````

変更後:

````yaml
        参加しているプロジェクトだけを返す（管理者は全件）。各項目の `canManage` は、参加者の管理とプロジェクトの削除ができるか（作成者と管理者が true）。
        `hiddenProjectIds` は、呼んだ人が画面の選択の一覧から隠したプロジェクトの ID（昇順。無ければ空の配列）。`projects` には隠したものも入る。
````

変更前:

````yaml
  /api/projects:
    get:
````

変更後:

````yaml
  /api/projects/{id}/hidden:
    put:
      summary: 選択の一覧からプロジェクトを隠す・戻す
      operationId: put_api_projects_id_hidden
      description: 画面のヘッダーの選択の一覧に、そのプロジェクトを出すかどうか。呼んだ人だけの設定で、権限やほかの API の応答は変わらない。同じ値をもう一度送っても 200。新しく参加者になると、表示に戻る。プロジェクト限定の API キーでは 403。
      parameters:
      - name: id
        in: path
        required: true
        schema:
          type: integer
          minimum: 1
      requestBody:
        required: true
        content:
          application/json:
            schema:
              type: object
              additionalProperties: false
              required: [hidden]
              properties:
                hidden:
                  type: boolean
      responses:
        '200':
          description: 保存した値
          content:
            application/json:
              schema:
                type: object
                required: [hidden]
                properties:
                  hidden:
                    type: boolean
        '400':
          description: 不正な入力
          content:
            application/json:
              schema:
                $ref: '#/components/schemas/Error'
        '401':
          description: 未認証
          content:
            application/json:
              schema:
                $ref: '#/components/schemas/Error'
        '403':
          description: プロジェクト限定の API キー
          content:
            application/json:
              schema:
                $ref: '#/components/schemas/Error'
        '404':
          description: プロジェクトが無い、または使えない
          content:
            application/json:
              schema:
                $ref: '#/components/schemas/Error'
      security:
      - cookieAuth: []
      - apiKeyAuth: []
  /api/projects:
    get:
````

Run: `python3 scripts/check-openapi-routes.py` / Expected: 差が無い

## Task 2: 画面の値と保存

**Interfaces:**
- Consumes: Task 1 の API。
- Produces: `ProjectVisibility`（`hiddenIds: Signal<ReadonlySet<number>>`、`failure: WritableSignal<{ name, message } | null>`、`adopt(ids)`、`setHidden(project, hidden)`、`clear()`）。

- [ ] **Step 1: テストを書く**

`frontend/src/app/project-visibility.spec.ts`（新規）

````ts
import { TestBed } from '@angular/core/testing';
import { Subject } from 'rxjs';
import { describe, expect, it, vi } from 'vitest';
import { Api } from './api';
import { ProjectVisibility } from './project-visibility';

const project = (id: number) => ({ id, name: `P${id}` });

function setup() {
  const answers: Subject<unknown>[] = [];
  const setProjectHidden = vi.fn((_id: number, _hidden: boolean) => {
    const answer = new Subject<unknown>();
    answers.push(answer);
    return answer;
  });
  TestBed.configureTestingModule({
    providers: [{ provide: Api, useValue: { setProjectHidden } }],
  });
  const visibility = TestBed.inject(ProjectVisibility);
  const hidden = () => [...visibility.hiddenIds()].sort((a, b) => a - b);
  const succeed = (i: number) => {
    answers[i].next({});
    answers[i].complete();
  };
  const fail = (i: number) => answers[i].error(new Error('保存できません'));
  return { visibility, hidden, setProjectHidden, succeed, fail };
}

describe('ProjectVisibility', () => {
  it('shows a change at once and keeps it after the save', () => {
    const { visibility, hidden, setProjectHidden, succeed } = setup();
    visibility.adopt([3]);
    visibility.setHidden(project(2), true);
    expect(hidden()).toEqual([2, 3]);
    expect(setProjectHidden).toHaveBeenCalledWith(2, true);
    succeed(0);
    expect(hidden()).toEqual([2, 3]);
    visibility.setHidden(project(3), false);
    succeed(1);
    expect(hidden()).toEqual([2]);
  });

  it('takes back only the change that failed', () => {
    const { visibility, hidden, succeed, fail } = setup();
    visibility.adopt([3]);
    visibility.setHidden(project(2), true);
    visibility.setHidden(project(3), false);
    fail(0);
    expect(hidden()).toEqual([]);
    expect(visibility.failure()).toEqual({ name: 'P2', message: '保存できません' });
    succeed(1);
    expect(hidden()).toEqual([]);
  });

  it('sends the changes one after the other, so that the last one stays', () => {
    const { visibility, hidden, setProjectHidden, succeed, fail } = setup();
    visibility.setHidden(project(2), true);
    visibility.setHidden(project(2), false);
    expect(setProjectHidden).toHaveBeenCalledTimes(1);
    expect(hidden()).toEqual([]);
    succeed(0);
    expect(setProjectHidden).toHaveBeenLastCalledWith(2, false);
    expect(hidden()).toEqual([]);
    fail(1);
    // The server still has the first change.
    expect(hidden()).toEqual([2]);
  });

  it('drops the message with the next change', () => {
    const { visibility, fail } = setup();
    visibility.setHidden(project(2), true);
    fail(0);
    visibility.setHidden(project(2), true);
    expect(visibility.failure()).toBeNull();
  });

  it('keeps an unsaved change over a list loaded meanwhile', () => {
    const { visibility, hidden } = setup();
    visibility.setHidden(project(2), true);
    visibility.adopt([3]);
    expect(hidden()).toEqual([2, 3]);
  });

  it('forgets the user: sends nothing that waits and ignores a late answer', () => {
    const { visibility, hidden, setProjectHidden, succeed } = setup();
    visibility.adopt([3]);
    visibility.setHidden(project(2), true);
    visibility.setHidden(project(4), true);
    visibility.clear();
    expect(hidden()).toEqual([]);
    expect(setProjectHidden).toHaveBeenCalledTimes(1);
    // The next user does not have to wait for the old request.
    visibility.setHidden(project(5), true);
    expect(setProjectHidden).toHaveBeenLastCalledWith(5, true);
    succeed(0);
    expect(hidden()).toEqual([5]);
    succeed(1);
    expect(hidden()).toEqual([5]);
  });

  it('shows no message of the former user', () => {
    const { visibility, fail } = setup();
    visibility.setHidden(project(2), true);
    fail(0);
    visibility.clear();
    expect(visibility.failure()).toBeNull();
  });
});
````

- [ ] **Step 2: 落ちることを確かめる**

Run: `cd frontend && npx ng test --watch=false --include='src/app/project-visibility.spec.ts'` / Expected: 読み込めずに FAIL

- [ ] **Step 3: 実装する**

`frontend/src/app/project-visibility.ts`（新規）

````ts
import { Injectable, computed, inject, signal } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { EMPTY, Observable, Subject, catchError, concatMap, defer, takeUntil, tap } from 'rxjs';
import { Api } from './api';
import { errorMessage } from './api-error';
import { Project } from './models';

type Change = { project: Pick<Project, 'id' | 'name'>; hidden: boolean };

function apply(ids: ReadonlySet<number>, { project, hidden }: Change): ReadonlySet<number> {
  const next = new Set(ids);
  if (hidden) next.add(project.id);
  else next.delete(project.id);
  return next;
}

/**
 * Which projects the user took out of the project menu. A change shows at once and is saved in the
 * background, one after the other, so that the last choice for a project is the one that stays.
 */
@Injectable({ providedIn: 'root' })
export class ProjectVisibility {
  private readonly api = inject(Api);
  /** What the server said last. */
  private readonly confirmed = signal<ReadonlySet<number>>(new Set());
  /** The changes the server has not answered yet, oldest first. */
  private readonly changes = signal<readonly Change[]>([]);
  private readonly queue = new Subject<Change>();
  private readonly cleared = new Subject<void>();

  /** A new set after every change, save and load. */
  readonly hiddenIds = computed(() => this.changes().reduce(apply, this.confirmed()));
  /**
   * The last change that could not be saved, until the next one. It has the name because the project
   * may be gone from the list by the time the message is read.
   */
  readonly failure = signal<{ name: string; message: string } | null>(null);

  constructor() {
    this.queue
      .pipe(
        concatMap((change) => this.save(change)),
        takeUntilDestroyed(),
      )
      .subscribe();
  }

  /** Take over what a load of the project list brought. */
  adopt(ids: readonly number[]): void {
    this.confirmed.set(new Set(ids));
  }

  setHidden(project: Change['project'], hidden: boolean): void {
    const change = { project, hidden };
    this.failure.set(null);
    this.changes.update((list) => [...list, change]);
    this.queue.next(change);
  }

  /** Forget the user: nothing that waits is sent, and no answer on its way counts. */
  clear(): void {
    this.changes.set([]);
    this.confirmed.set(new Set());
    this.failure.set(null);
    this.cleared.next();
  }

  private save(change: Change): Observable<unknown> {
    return defer(() => {
      if (!this.changes().includes(change)) return EMPTY;
      return this.api.setProjectHidden(change.project.id, change.hidden).pipe(
        tap(() => {
          this.confirmed.update((ids) => apply(ids, change));
          this.settle(change);
        }),
        catchError((e) => {
          this.settle(change);
          this.failure.set({ name: change.project.name, message: errorMessage(e) });
          return EMPTY;
        }),
        takeUntil(this.cleared),
      );
    });
  }

  private settle(change: Change): void {
    this.changes.update((list) => list.filter((c) => c !== change));
  }
}
````

`frontend/src/app/api-board.ts`

変更前:

````ts
      return http.get<{ projects: Project[] }>('/api/projects');
    },
````

変更後:

````ts
      return http.get<{ projects: Project[]; hiddenProjectIds?: number[] }>('/api/projects');
    },
    setProjectHidden(id: number, hidden: boolean) {
      return http.put<{ hidden: boolean }>(`/api/projects/${id}/hidden`, { hidden });
    },
````

`frontend/src/app/api.ts`

変更前:

````ts
  readonly listProjects = this.boardArea.listProjects;
````

変更後:

````ts
  readonly listProjects = this.boardArea.listProjects;
  readonly setProjectHidden = this.boardArea.setProjectHidden;
````

`frontend/src/app/project-session.ts`

変更前:

````ts
import { ProjectBoardCache } from './project-board-cache';
````

変更後:

````ts
import { ProjectBoardCache } from './project-board-cache';
import { ProjectVisibility } from './project-visibility';
````

変更前:

````ts
  private readonly boardCache = inject(ProjectBoardCache);
````

変更後:

````ts
  private readonly boardCache = inject(ProjectBoardCache);
  private readonly visibility = inject(ProjectVisibility);
````

変更前:

````ts
    this.ephemeralActiveView.set(false);
    this.subjectClearedSubject.next();
````

変更後:

````ts
    this.ephemeralActiveView.set(false);
    this.visibility.clear();
    this.subjectClearedSubject.next();
````

変更前:

````ts
        const list = sortProjects(projects.projects ?? []);
````

変更後:

````ts
        this.visibility.adopt(projects.hiddenProjectIds ?? []);
        const list = sortProjects(projects.projects ?? []);
````

変更前:

````ts
  /** Everything a change by the user replaces; `projects` is a new array after each one. */
  private workspaceState(): readonly unknown[] {
    return [this.projects(), this.activeId(), this.ephemeralActiveView(), this.switching()];
  }
````

変更後:

````ts
  /** Everything a change by the user replaces; `projects` and `hiddenIds` are new after each one. */
  private workspaceState(): readonly unknown[] {
    return [
      this.projects(),
      this.activeId(),
      this.ephemeralActiveView(),
      this.switching(),
      this.visibility.hiddenIds(),
    ];
  }
````

`frontend/src/app/project-session.spec.ts`

変更前:

````ts
  it('sets activeId before projects on load', () => {
````

変更後:

````ts
  describe('hidden projects', () => {
    const visibility = () => TestBed.inject(ProjectVisibility);
    const hidden = () => [...visibility().hiddenIds()];

    it('come with the project list and go with the user', () => {
      session.load();
      flushLoad(1, [2]);
      expect(hidden()).toEqual([2]);
      session.clearSubjectState();
      expect(hidden()).toEqual([]);
    });

    it('are none when the answer does not name them', () => {
      session.load();
      flushLoad();
      expect(hidden()).toEqual([]);
    });

    it.each([
      ['before', true],
      ['after', false],
    ])('are loaded again when a change made %s the load is saved during it', (_name, first) => {
      session.load();
      flushLoad();
      if (first) visibility().setHidden(next, true);
      session.recheck();
      const old = http.expectOne('/api/projects');
      if (!first) visibility().setHidden(next, true);
      http.expectOne('/api/projects/2/hidden').flush({ hidden: true });
      old.flush({ projects: [main, next], hiddenProjectIds: [] });
      http.expectOne('/api/board/meta').flush({ columns: [], settings: { activeProjectId: 1 } });
      expect(hidden()).toEqual([2]);
      flushLoad(1, [2]);
      expect(hidden()).toEqual([2]);
    });
  });

  it('sets activeId before projects on load', () => {
````

変更前:

````ts
  function flushLoad(activeProjectId = 1) {
    http.expectOne('/api/projects').flush({ projects: [main, next] });
````

変更後:

````ts
  function flushLoad(activeProjectId = 1, hiddenProjectIds?: number[]) {
    http.expectOne('/api/projects').flush({ projects: [main, next], hiddenProjectIds });
````

変更前:

````ts
import { ProjectBoardCache } from './project-board-cache';
````

変更後:

````ts
import { ProjectBoardCache } from './project-board-cache';
import { ProjectVisibility } from './project-visibility';
````

- [ ] **Step 4: 通ることを確かめる**

Run: `npx ng test --watch=false --include='src/app/project-{visibility,session}.spec.ts'` / Expected: PASS

## Task 3: 選択の一覧とパネル

**Interfaces:**
- Consumes: Task 2 の `ProjectVisibility`。
- Produces: `ProjectVisibilityPanel`（`closed` の出力）、`projectsForSelectDisplay(projects, activeId, hiddenIds)`。

- [ ] **Step 1: テストを書く**（既存のテストの変更は下の Step 3 の `*.spec.ts`）

`frontend/src/app/project-visibility-panel.spec.ts`（新規）

````ts
import { TestBed } from '@angular/core/testing';
import { Subject, of, throwError } from 'rxjs';
import { describe, expect, it, vi } from 'vitest';
import { Api } from './api';
import { ProjectSession } from './project-session';
import { ProjectVisibility } from './project-visibility';
import { ProjectVisibilityPanel } from './project-visibility-panel';

function setup(setProjectHidden = vi.fn((_id: number, _hidden: boolean): unknown => of({}))) {
  TestBed.configureTestingModule({
    imports: [ProjectVisibilityPanel],
    providers: [{ provide: Api, useValue: { setProjectHidden } }],
  });
  TestBed.inject(ProjectSession).projects.set([
    { id: 1, name: 'メイン', position: 0 },
    { id: 2, name: '次', position: 1 },
  ]);
  const visibility = TestBed.inject(ProjectVisibility);
  visibility.adopt([2]);
  const f = TestBed.createComponent(ProjectVisibilityPanel);
  document.body.appendChild(f.nativeElement);
  f.detectChanges();
  const el = f.nativeElement as HTMLElement;
  const boxes = () => Array.from(el.querySelectorAll('input'));
  return { f, el, boxes, visibility, setProjectHidden };
}

describe('ProjectVisibilityPanel', () => {
  it('checks the projects that are listed, and starts at the first box', () => {
    const { el, boxes } = setup();
    expect(Array.from(el.querySelectorAll('label')).map((l) => l.textContent?.trim())).toEqual([
      'メイン',
      '次',
    ]);
    expect(boxes().map((b) => b.checked)).toEqual([true, false]);
    expect(document.activeElement).toBe(boxes()[0]);
  });

  it('has a heading and a note, and does not move the open project to the top', () => {
    const { f, el } = setup();
    TestBed.inject(ProjectSession).activeId.set(2);
    f.detectChanges();
    expect(Array.from(el.querySelectorAll('label')).map((l) => l.textContent?.trim())).toEqual([
      'メイン',
      '次',
    ]);
    const group = el.querySelector('[role="group"]')!;
    const text = (attribute: string) =>
      el.querySelector(`#${group.getAttribute(attribute)}`)?.textContent;
    expect(text('aria-labelledby')).toContain('表示するプロジェクト');
    expect(text('aria-describedby')).toContain('外しても一覧に出ます');
  });

  it('saves each change', () => {
    const { f, boxes, setProjectHidden } = setup();
    boxes()[0].click();
    boxes()[1].click();
    f.detectChanges();
    expect(setProjectHidden.mock.calls).toEqual([
      [1, true],
      [2, false],
    ]);
    expect(boxes().map((b) => b.checked)).toEqual([false, true]);
  });

  it('puts the box back and tells why when the save fails, also when the project is gone', () => {
    const answer = new Subject<unknown>();
    const { f, el, boxes } = setup(vi.fn(() => answer));
    boxes()[0].click();
    f.detectChanges();
    expect(boxes()[0].checked).toBe(false);
    answer.error(new Error('保存できません'));
    f.detectChanges();
    expect(boxes()[0].checked).toBe(true);
    const message = () => el.querySelector('[role="alert"]')?.textContent?.trim();
    expect(message()).toBe('「メイン」を変更できませんでした。保存できません');
    TestBed.inject(ProjectSession).projects.update((list) => list.slice(1));
    f.detectChanges();
    expect(message()).toContain('「メイン」');
  });

  it('shows the message once, also when the save fails after closing', () => {
    const answer = new Subject<unknown>();
    const { f, boxes } = setup(vi.fn(() => answer));
    const alertAgain = () => {
      const again = TestBed.createComponent(ProjectVisibilityPanel);
      again.detectChanges();
      const text = again.nativeElement.querySelector('[role="alert"]')?.textContent ?? '';
      again.destroy();
      return text;
    };
    boxes()[0].click();
    f.destroy();
    answer.error(new Error('保存できません'));
    expect(alertAgain()).toContain('保存できません');
    expect(alertAgain()).toBe('');
  });

  it('loads the list again when it opens and when a save fails', () => {
    const recheck = vi.spyOn(ProjectSession.prototype, 'recheck');
    const { f, boxes } = setup(vi.fn(() => throwError(() => new Error('保存できません'))));
    expect(recheck).toHaveBeenCalledTimes(1);
    boxes()[0].click();
    f.detectChanges();
    expect(recheck).toHaveBeenCalledTimes(2);
    recheck.mockRestore();
  });

  it('asks to be closed with the button', () => {
    const { f, el } = setup();
    const closed = vi.fn();
    f.componentInstance.closed.subscribe(closed);
    el.querySelector('button')!.click();
    expect(closed).toHaveBeenCalledTimes(1);
  });
});
````

- [ ] **Step 2: 落ちることを確かめる**

Run: `npx ng test --watch=false --include='src/app/project-*.spec.ts'` / Expected: FAIL

- [ ] **Step 3: 実装する**

`frontend/src/app/project-visibility-panel.ts`（新規）

````ts
import {
  ChangeDetectionStrategy,
  Component,
  DestroyRef,
  ElementRef,
  afterNextRender,
  effect,
  inject,
  output,
  untracked,
} from '@angular/core';
import { ProjectSession } from './project-session';
import { ProjectVisibility } from './project-visibility';

/** Check boxes for the projects that the project menu in the header lists. Each change is saved at once. */
@Component({
  selector: 'app-project-visibility-panel',
  templateUrl: './project-visibility-panel.html',
  styleUrl: './project-visibility-panel.css',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ProjectVisibilityPanel {
  private readonly session = inject(ProjectSession);
  readonly projects = this.session.projects;
  readonly visibility = inject(ProjectVisibility);
  readonly closed = output<void>();

  constructor() {
    const host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
    // Another tab or device may have changed the choice, and a refused save may mean that the user
    // was removed from the project.
    this.session.recheck();
    effect(() => {
      if (this.visibility.failure()) untracked(() => this.session.recheck());
    });
    // Seen now. One that comes after closing waits for the next time.
    inject(DestroyRef).onDestroy(() => this.visibility.failure.set(null));
    afterNextRender(() => host.querySelector('input')?.focus());
  }
}
````

`frontend/src/app/project-visibility-panel.html`（新規）

````html
<div role="group" aria-labelledby="project-visibility-title" aria-describedby="project-visibility-note">
  <p id="project-visibility-title" class="title">表示するプロジェクト</p>
  <p id="project-visibility-note" class="note">
    外したプロジェクトも、URL からは開けます。開いているプロジェクトは、外しても一覧に出ます。
  </p>
  @for (project of projects(); track project.id) {
    <label>
      <input
        #box
        type="checkbox"
        [checked]="!visibility.hiddenIds().has(project.id)"
        (change)="visibility.setHidden(project, !box.checked)"
      />
      <span>{{ project.name }}</span>
    </label>
  }
</div>
<div class="footer">
  @if (visibility.failure(); as failure) {
    <p class="error" role="alert">
      「{{ failure.name }}」を変更できませんでした。{{ failure.message }}
    </p>
  }
  <button type="button" (click)="closed.emit()">閉じる</button>
</div>
````

`frontend/src/app/project-visibility-panel.css`（新規）

````css
:host {
  display: flex;
  flex-direction: column;
  min-height: 0;
  max-width: 420px;
}
[role='group'] {
  min-height: 0;
  overflow-y: auto;
  padding: 12px 16px;
}
p {
  margin: 0;
}
.title {
  font-weight: 650;
}
.note {
  margin: 4px 0 8px;
  font-size: 13px;
  color: var(--muted);
}
label {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 0;
  padding: 8px 0;
  font-size: 16px;
  font-weight: 400;
  cursor: pointer;
}
label span {
  min-width: 0;
  overflow-wrap: anywhere;
}
label input {
  /* The global input { width: 100% } would stretch the box. */
  flex: none;
  width: auto;
  margin: 0;
}
label input:focus-visible {
  outline: 2px solid var(--accent);
  outline-offset: 2px;
}
.footer {
  padding: 8px 16px;
  border-top: 1px solid var(--line);
}
.error {
  margin-bottom: 8px;
  color: var(--feedback-error-ink);
  overflow-wrap: anywhere;
}
````

`frontend/src/app/project-select-display.ts`

変更前:

````ts
/** Display order for the header project listbox: active first, then position order. */
export function projectsForSelectDisplay(
  projects: Project[],
  activeId: number | null,
): Project[] {
  const sorted = sortByPosition(projects);
````

変更後:

````ts
/**
 * What the header project listbox shows: the active project first, then the others in position order
 * without the hidden ones. The active project is listed even when it is hidden.
 */
export function projectsForSelectDisplay(
  projects: Project[],
  activeId: number | null,
  hiddenIds: ReadonlySet<number>,
): Project[] {
  const sorted = sortByPosition(projects).filter((p) => p.id === activeId || !hiddenIds.has(p.id));
````

`frontend/src/app/project-switcher.ts`

変更前:

````ts
  HostListener,
  inject,
````

変更後:

````ts
  HostListener,
  Injector,
  afterNextRender,
  inject,
````

変更前:

````ts
import { projectStatus } from './project-status-dots';
````

変更後:

````ts
import { projectStatus } from './project-status-dots';
import { ProjectVisibility } from './project-visibility';
import { ProjectVisibilityPanel } from './project-visibility-panel';
````

変更前:

````ts
 * 開閉はローカル state。NavigationStart で閉じる（?project= の replaceUrl 含む）。
 */
@Component({
  selector: 'app-project-switcher',
````

変更後:

````ts
 * 開閉はローカル state。NavigationStart で閉じる（?project= の replaceUrl 含む）。
 * 一覧に出すプロジェクトを選ぶパネルは、一覧と同じ場所に、一覧の代わりに開く。
 */
@Component({
  selector: 'app-project-switcher',
  imports: [ProjectVisibilityPanel],
````

変更前:

````ts
  private readonly destroyRef = inject(DestroyRef);
````

変更後:

````ts
  private readonly destroyRef = inject(DestroyRef);
  private readonly injector = inject(Injector);
  private readonly visibility = inject(ProjectVisibility);
````

変更前:

````ts
  private readonly projectSelectListRef = viewChild<ElementRef<HTMLElement>>('projectSelectList');

  readonly projectMenuOpen = signal(false);
````

変更後:

````ts
  private readonly projectSelectListRef = viewChild<ElementRef<HTMLElement>>('projectSelectList');
  private readonly dropdownRef = viewChild<ElementRef<HTMLElement>>('dropdown');

  readonly projectMenuOpen = signal(false);
  readonly visibilityPanelOpen = signal(false);
  /** With one project there is nothing to choose. */
  readonly canChooseVisible = computed(() => this.projectSession.projects().length > 1);
````

変更前:

````ts
    projectsForSelectDisplay(this.projectSession.projects(), this.projectSession.activeId()),
````

変更後:

````ts
    projectsForSelectDisplay(
      this.projectSession.projects(),
      this.projectSession.activeId(),
      this.visibility.hiddenIds(),
    ),
````

変更前:

````ts
    this.registerCloseOnNavigationStart();
  }
````

変更後:

````ts
    effect(() => {
      const usable = this.canChooseVisible() && this.projectSession.activeId() != null;
      if (!usable) this.visibilityPanelOpen.set(false);
    });

    this.registerCloseOnNavigationStart();
  }
````

変更前:

````ts
  /** ヘッダー単一インスタンス: 任意の NavigationStart（?project= replace 含む）で listbox を閉じる。 */
````

変更後:

````ts
  /** ヘッダー単一インスタンス: 任意の NavigationStart（?project= replace 含む）で listbox とパネルを閉じる。 */
````

変更前:

````ts
        if (this.projectMenuOpen()) this.closeProjectMenu(false);
      });
````

変更後:

````ts
        this.closeProjectMenu(false);
      });
````

変更前:

````ts
    event.preventDefault();
    if (this.projectMenuOpen()) {
      this.closeProjectMenu(false);
      return;
    }
    this.openProjectMenu();
````

変更後:

````ts
    event.preventDefault();
    if (this.projectMenuOpen() || this.visibilityPanelOpen()) {
      this.closeProjectMenu(false);
      return;
    }
    this.openProjectMenu();
````

変更前:

````ts
      this.onProjectListKeydown(event);
      return;
    }
````

変更後:

````ts
      this.onProjectListKeydown(event);
      return;
    }
    // Enter and Space come as a click, which closes the panel.
    if (this.visibilityPanelOpen()) return;
````

変更前:

````ts
    this.projectMenuOpen.set(true);
    this.onProjectSelectWarmup();
    queueMicrotask(() => this.applyProjectListMaxHeight());
  }

  private applyProjectListMaxHeight() {
    const trigger = this.projectSelectTriggerRef()?.nativeElement;
    const panel = this.projectSelectListRef()?.nativeElement;
    if (!trigger || !panel) return;
    const room = Math.max(80, window.innerHeight - trigger.getBoundingClientRect().bottom - 8);
    panel.style.maxHeight = `${Math.min(360, room)}px`;
  }

  closeProjectMenu(restoreFocus: boolean) {
    if (!this.projectMenuOpen()) return;
    this.projectMenuOpen.set(false);
````

変更後:

````ts
    this.projectMenuOpen.set(true);
    this.onProjectSelectWarmup();
    this.fitDropdown();
  }

  openVisibilityPanel() {
    this.projectMenuOpen.set(false);
    this.highlightedProjectId.set(null);
    this.visibilityPanelOpen.set(true);
    this.fitDropdown();
  }

  /** Keeps the open list or panel inside the window. */
  private fitDropdown() {
    afterNextRender(
      () => {
        const trigger = this.projectSelectTriggerRef()?.nativeElement;
        const dropdown = this.dropdownRef()?.nativeElement;
        if (!trigger || !dropdown) return;
        const room = Math.max(80, window.innerHeight - trigger.getBoundingClientRect().bottom - 8);
        dropdown.style.maxHeight = `${Math.min(400, room)}px`;
      },
      { injector: this.injector },
    );
  }

  /** Tab out of the list or the panel closes it. A press elsewhere, or a removed element, names no target. */
  onFocusOut(event: FocusEvent) {
    const to = event.relatedTarget;
    if (to instanceof Node && !this.projectSwitcherRef()?.nativeElement.contains(to)) {
      this.closeProjectMenu(false);
    }
  }

  /** Closes the list, or the panel that is open in its place. */
  closeProjectMenu(restoreFocus: boolean) {
    if (!this.projectMenuOpen() && !this.visibilityPanelOpen()) return;
    this.projectMenuOpen.set(false);
    this.visibilityPanelOpen.set(false);
````

変更前:

````ts
    if (this.projectMenuOpen()) this.closeProjectMenu(true);
````

変更後:

````ts
    this.closeProjectMenu(true);
````

変更前:

````ts
    if (!this.projectMenuOpen()) return;
    const root =
````

変更後:

````ts
    if (!this.projectMenuOpen() && !this.visibilityPanelOpen()) return;
    const root =
````

変更前:

````ts
      activeId,
      this.projectSession.projects().map((p) => p.id),
````

変更後:

````ts
      activeId,
      this.displayProjects().map((p) => p.id),
````

変更前:

````ts
    for (const id of this.projectSession.projects().map((p) => p.id)) {
````

変更後:

````ts
    for (const { id } of this.displayProjects()) {
````

`frontend/src/app/project-switcher.html`

変更前:

````html
<div class="project-switcher" #projectSwitcher>
````

変更後:

````html
<div class="project-switcher" #projectSwitcher (focusout)="onFocusOut($event)">
````

変更前:

````html
[attr.aria-expanded]="projectMenuOpen() ? 'true' : 'false'"
        aria-controls="project-select-list"
````

変更後:

````html
[attr.aria-expanded]="projectMenuOpen() || visibilityPanelOpen() ? 'true' : 'false'"
        [attr.aria-controls]="
          visibilityPanelOpen() ? 'project-visibility-panel' : 'project-select-list'
        "
````

変更前:

````html
        <ul
          #projectSelectList
````

変更後:

````html
        <div #dropdown class="project-dropdown">
        <ul
          #projectSelectList
````

変更前:

````html
        </ul>
      }
    } @else {
````

変更後:

````html
        </ul>
        @if (canChooseVisible()) {
          <button type="button" class="project-visibility-open" (click)="openVisibilityPanel()">
            表示するプロジェクトを選ぶ
          </button>
        }
        </div>
      } @else if (visibilityPanelOpen()) {
        <div #dropdown class="project-dropdown">
          <app-project-visibility-panel
            id="project-visibility-panel"
            (closed)="closeProjectMenu(true)"
          />
        </div>
      }
    } @else {
````

`frontend/src/app/project-switcher.css`

変更前:

````css
.project-select-list {
  position: absolute;
````

変更後:

````css
.project-dropdown {
  position: absolute;
````

変更前:

````css
  margin: 4px 0 0;
  padding: 4px 0;
  width: max-content;
````

変更後:

````css
  display: flex;
  flex-direction: column;
  margin: 4px 0 0;
  width: max-content;
````

変更前:

````css
  max-height: min(360px, 55vh);
  overflow-y: auto;
  list-style: none;
````

変更後:

````css
  max-height: min(400px, 60vh);
````

変更前:

````css
  box-shadow: 0 8px 24px rgba(0, 0, 0, 0.08);
}
````

変更後:

````css
  box-shadow: 0 8px 24px rgba(0, 0, 0, 0.08);
}
.project-select-list {
  /* Only the list scrolls: the button below it stays in sight. */
  min-height: 0;
  overflow-y: auto;
  margin: 0;
  padding: 4px 0;
  list-style: none;
}
.project-visibility-open {
  flex: none;
  border: 0;
  border-top: 1px solid var(--line);
  border-radius: 0 0 6px 6px;
  padding: 10px 16px;
  font-size: 14px;
  text-align: left;
  color: var(--accent);
  background: none;
  cursor: pointer;
}
.project-visibility-open:hover {
  background: #eef1ea;
}
````

変更前:

````css
  .project-select-list {
    min-width: min(320px, 90vw);
````

変更後:

````css
  .project-dropdown {
    min-width: min(320px, 90vw);
````

`frontend/src/app/app.css`

変更前:

````css
.app-header:has(.header-menu-popover, .project-select-list)
````

変更後:

````css
.app-header:has(.header-menu-popover, .project-dropdown)
````

`frontend/src/app/project-select-display.spec.ts`

変更前:

````ts
projectsForSelectDisplay([main, next, third], 3)
````

変更後:

````ts
projectsForSelectDisplay([main, next, third], 3, none)
````

変更前:

````ts
projectsForSelectDisplay([third, main, next], null)
````

変更後:

````ts
projectsForSelectDisplay([third, main, next], null, none)
````

変更前:

````ts
projectsForSelectDisplay([main, next], 99).map((p) => p.id)).toEqual([1, 2]);
  });
````

変更後:

````ts
projectsForSelectDisplay([main, next], 99, none).map((p) => p.id)).toEqual([1, 2]);
  });

  it('leaves out the hidden projects, but never the active one', () => {
    const hidden = new Set([2, 3]);
    expect(projectsForSelectDisplay([main, next, third], 1, hidden).map((p) => p.id)).toEqual([1]);
    expect(projectsForSelectDisplay([main, next, third], 3, hidden).map((p) => p.id)).toEqual([
      3, 1,
    ]);
  });
````

変更前:

````ts
const third = { id: 3, name: '三', position: 2 };
````

変更後:

````ts
const third = { id: 3, name: '三', position: 2 };
const none = new Set<number>();
````

`frontend/src/app/project-switcher.spec.ts`

変更前:

````ts
    const panel = f.nativeElement.querySelector('#project-select-list') as HTMLElement;
    expect(panel).toBeTruthy();
    expect(getComputedStyle(panel).top)
````

変更後:

````ts
    const panel = f.nativeElement.querySelector('.project-dropdown') as HTMLElement;
    expect(panel.querySelector('#project-select-list')).toBeTruthy();
    expect(getComputedStyle(panel).top)
````

変更前:

````ts
    expect(maxHeightPx).toBeLessThanOrEqual(360);
  });
````

変更後:

````ts
    expect(maxHeightPx).toBeLessThanOrEqual(400);
  });

  describe('choosing the projects to list', () => {
    const three = [...projects, { id: 3, name: '三', position: 2 }];

    function setupHidden(hiddenProjectIds: number[], extra: Record<string, unknown> = {}) {
      const made = setup({
        listProjects: vi.fn(() => of({ projects: three, hiddenProjectIds })),
        setProjectHidden: vi.fn(() => of({})),
        ...extra,
      });
      document.body.appendChild(made.f.nativeElement);
      return made;
    }
    const openButton = (f: { nativeElement: HTMLElement }) =>
      f.nativeElement.querySelector<HTMLButtonElement>('.project-visibility-open');
    const panel = (f: { nativeElement: HTMLElement }) =>
      f.nativeElement.querySelector<HTMLElement>('#project-visibility-panel');
    function openPanel(f: { detectChanges: () => void; nativeElement: HTMLElement }) {
      openProjectMenu(f);
      openButton(f)!.click();
      f.detectChanges();
    }

    it('lists neither the hidden projects nor loads their boards', () => {
      const { f } = setupHidden([2]);
      const refresh = vi.spyOn(TestBed.inject(ProjectBoardCache), 'refreshOthers');
      openProjectMenu(f);
      expect(projectOptionLabels(f)).toEqual(['メイン', '三']);
      expect(refresh.mock.lastCall?.[3]).toEqual([1, 3]);
    });

    it('lists the open project even when it is hidden, and the button when all are', () => {
      const { f } = setupHidden([1, 2, 3]);
      openProjectMenu(f);
      expect(projectOptionLabels(f)).toEqual(['メイン']);
      expect(openButton(f)).toBeTruthy();
    });

    it('has no button with a single project', () => {
      const { f } = setupHidden([], { listProjects: vi.fn(() => of({ projects: [three[0]] })) });
      openProjectMenu(f);
      expect(projectOptionLabels(f)).toEqual(['メイン']);
      expect(openButton(f)).toBeNull();
    });

    it('opens the panel in place of the list, and the list shows the choice', () => {
      const { f, api } = setupHidden([]);
      openPanel(f);
      expect(f.nativeElement.querySelector('#project-select-list')).toBeNull();
      expect(projectTrigger(f).getAttribute('aria-expanded')).toBe('true');
      expect(projectTrigger(f).getAttribute('aria-controls')).toBe('project-visibility-panel');
      const boxes = panel(f)!.querySelectorAll('input');
      expect(document.activeElement).toBe(boxes[0]);
      boxes[1].click();
      expect((api as unknown as { setProjectHidden: unknown }).setProjectHidden).toHaveBeenCalledWith(
        2,
        true,
      );
      projectTrigger(f).click();
      f.detectChanges();
      expect(panel(f)).toBeNull();
      openProjectMenu(f);
      expect(projectOptionLabels(f)).toEqual(['メイン', '三']);
    });

    it.each([
      ['the button', (f: { nativeElement: HTMLElement }) => panel(f)!.querySelector('button')!.click()],
      [
        'Escape',
        () => document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true })),
      ],
    ])('closes with %s and goes back to the trigger', async (_name, close) => {
      const { f } = setupHidden([]);
      openPanel(f);
      close(f);
      f.detectChanges();
      await Promise.resolve();
      expect(panel(f)).toBeNull();
      expect(document.activeElement).toBe(projectTrigger(f));
    });

    it('stays open for a press inside, and closes for one outside', () => {
      const { f } = setupHidden([]);
      openPanel(f);
      panel(f)!.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
      f.detectChanges();
      expect(panel(f)).toBeTruthy();
      document.body.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
      f.detectChanges();
      expect(panel(f)).toBeNull();
    });

    it('closes the list when the focus leaves, not when it moves to the button', () => {
      const { f } = setupHidden([]);
      const outside = document.body.appendChild(document.createElement('button'));
      projectTrigger(f).focus();
      openProjectMenu(f);
      openButton(f)!.focus();
      f.detectChanges();
      expect(openButton(f)).toBeTruthy();
      outside.focus();
      f.detectChanges();
      expect(openButton(f)).toBeNull();
      outside.remove();
    });

    it('does not prefetch the backlog of a hidden project', async () => {
      const backlog = vi.fn(() => of({ items: [], columns: [] }));
      const { f } = setupHidden([2], { backlog });
      TestBed.inject(Router).resetConfig([{ path: 'backlog', component: SpecStubPage }]);
      await TestBed.inject(Router).navigateByUrl('/backlog');
      const prefetch = vi.spyOn(TestBed.inject(ProjectBoardCache), 'prefetchBacklog');
      openProjectMenu(f);
      expect(prefetch.mock.calls.map((call) => call[1])).toEqual([3]);
    });

    it('closes when no project is open, and does not come back by itself', () => {
      const { f, session } = setupHidden([]);
      openPanel(f);
      session.activeId.set(null);
      f.detectChanges();
      session.activeId.set(1);
      f.detectChanges();
      expect(panel(f)).toBeNull();
    });

    it('closes when the focus leaves, not when it moves inside or nowhere', () => {
      const { f } = setupHidden([]);
      const outside = document.body.appendChild(document.createElement('button'));
      openPanel(f);
      panel(f)!.querySelector('button')!.focus();
      f.detectChanges();
      expect(panel(f)).toBeTruthy();
      panel(f)!.querySelector('button')!.blur();
      f.detectChanges();
      expect(panel(f)).toBeTruthy();
      panel(f)!.querySelector('button')!.focus();
      outside.focus();
      f.detectChanges();
      expect(panel(f)).toBeNull();
      expect(document.activeElement).toBe(outside);
      outside.remove();
    });

    it('does not switch projects with Enter on the trigger while the panel is open', () => {
      const { f, api } = setupHidden([]);
      openPanel(f);
      for (const key of ['ArrowDown', 'Enter', ' ']) {
        const event = new KeyboardEvent('keydown', { key, cancelable: true });
        projectTrigger(f).dispatchEvent(event);
        // The browser turns Enter and Space into the click that closes the panel.
        expect(event.defaultPrevented).toBe(false);
      }
      f.detectChanges();
      expect(panel(f)).toBeTruthy();
      expect(api.patchBoardSettings).not.toHaveBeenCalled();
    });

    it('closes when the page changes', async () => {
      const { f } = setupHidden([]);
      openPanel(f);
      await TestBed.inject(Router).navigateByUrl('/?project=2').catch(() => undefined);
      f.detectChanges();
      expect(panel(f)).toBeNull();
    });

    it('closes when only one project is left, and does not come back by itself', () => {
      const { f, session } = setupHidden([]);
      openPanel(f);
      session.projects.set([three[0]]);
      f.detectChanges();
      expect(panel(f)).toBeNull();
      session.projects.set(three);
      f.detectChanges();
      expect(panel(f)).toBeNull();
    });
  });
````

`frontend/src/app/api-requests.spec.ts`

変更前:

````ts
  listProjects: one((a) => a.listProjects()),
````

変更後:

````ts
  listProjects: one((a) => a.listProjects()),
  setProjectHidden: one((a) => a.setProjectHidden(2, true)),
````

変更前:

````ts
  listProjects: ['GET /api/projects'],
````

変更後:

````ts
  listProjects: ['GET /api/projects'],
  setProjectHidden: ['PUT /api/projects/2/hidden {"hidden":true}'],
````

- [ ] **Step 4: 全件を確かめる**

Run: 画面の全件、`npx ng build`、`npx prettier --check` を変えたファイルに、`scripts/check-*.sh`
Expected: PASS

- [ ] **Step 5: 実ブラウザーで確かめ、`docs/verification.md` に書く**

キーボードだけの操作、長い名前、多いプロジェクト、狭い幅、再読み込みの後と別の利用者。見ていない物も書く。

## 実装後の変更

レビューと実ブラウザの確認で、次を変えた。上のコードには反映していない。今の形はソースを見る。

- 保存に失敗した後の読み直しは、パネルでなく `ProjectSession` が行う（`saveFailed$`）。閉じた後の失敗と、読み込み中の失敗でも読み直す。
- 失敗の文は読み取り専用で公開し、`dismissFailure()` で消す。
- フォーカスが外れたかは、プロジェクトのボタンと枠を包む要素で判定する（リポジトリのリンクは外）。
- 「閉じる」に共通の見た目（`secondary`）を付けた。
