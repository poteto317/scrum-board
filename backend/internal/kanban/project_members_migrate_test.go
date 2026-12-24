package kanban

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"slices"
	"sync"
	"testing"
	"time"
)

// A database from before this migration, a half migrated one and a new one (001_schema.sql) all end
// up with the same tables, and running it again changes nothing.
func TestInitializeProjectMembersMySQL(t *testing.T) {
	db := mysqlTestDB(t, "")
	r := MySQLRepository{DB: db}
	wantProjects, wantMembers := tableShape(t, db, "projects"), tableShape(t, db, "project_members")

	for _, tc := range []struct {
		name string
		undo []string
	}{
		{"already migrated", nil},
		{"before the migration", []string{
			`DROP TABLE project_members`,
			`ALTER TABLE projects DROP FOREIGN KEY fk_projects_created_by`,
			`ALTER TABLE projects DROP COLUMN created_by_user_id`,
		}},
		{"stopped after the column", []string{
			`DROP TABLE project_members`,
			`ALTER TABLE projects DROP FOREIGN KEY fk_projects_created_by`,
			`ALTER TABLE projects DROP INDEX fk_projects_created_by`,
		}},
		{"stopped before the table", []string{`DROP TABLE project_members`}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, q := range tc.undo {
				mustExec(t, db, q)
			}
			if err := r.InitializeProjectMembers(t.Context()); err != nil {
				t.Fatal(err)
			}
			if got := tableShape(t, db, "projects"); got != wantProjects {
				t.Errorf("projects =\n%s\nwant\n%s", got, wantProjects)
			}
			if got := tableShape(t, db, "project_members"); got != wantMembers {
				t.Errorf("project_members =\n%s\nwant\n%s", got, wantMembers)
			}
		})
	}
}

func TestInitializeProjectMembersConcurrentStartsMySQL(t *testing.T) {
	db := mysqlTestDB(t, "")
	r := MySQLRepository{DB: db}
	mustExec(t, db, `DROP TABLE project_members`)
	mustExec(t, db, `ALTER TABLE projects DROP FOREIGN KEY fk_projects_created_by`)
	mustExec(t, db, `ALTER TABLE projects DROP COLUMN created_by_user_id`)

	errs := make([]error, 4)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Go(func() { errs[i] = r.InitializeProjectMembers(t.Context()) })
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Errorf("start %d: %v", i, err)
		}
	}
}

func creatorAndMembers(t *testing.T, db *sql.DB, projectID int64) (creator sql.NullInt64, members []int64) {
	t.Helper()
	if err := db.QueryRow(`SELECT created_by_user_id FROM projects WHERE id=?`, projectID).Scan(&creator); err != nil {
		t.Fatal(err)
	}
	rows, err := db.Query(`SELECT user_id FROM project_members WHERE project_id=?`, projectID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var m int64
		if err := rows.Scan(&m); err != nil {
			t.Fatal(err)
		}
		members = append(members, m)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return creator, members
}

func TestCreateProjectRecordsCreatorMySQL(t *testing.T) {
	db := mysqlTestDB(t, "")
	r := MySQLRepository{DB: db}
	u := apiKeyTestUser(t, r, "creator", RoleMember)
	session, err := r.CreateSession(t.Context(), u.ID, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	res := requestWithCookie(NewHandler(r), http.MethodPost, "/api/projects", `{"name":"mine"}`, session.ID)
	var p Project
	if err := json.Unmarshal(res.Body.Bytes(), &p); err != nil || res.Code != http.StatusCreated {
		t.Fatalf("POST /api/projects = %d %s, %v", res.Code, res.Body, err)
	}
	if creator, members := creatorAndMembers(t, db, p.ID); creator.Int64 != u.ID || !slices.Equal(members, []int64{u.ID}) {
		t.Errorf("creator = %v, members = %v, want %d for both", creator, members, u.ID)
	}

	withoutUser, err := r.CreateProject(context.Background(), "nobody's")
	if err != nil {
		t.Fatal(err)
	}
	if creator, members := creatorAndMembers(t, db, withoutUser.ID); creator.Valid || len(members) != 0 {
		t.Errorf("without a user: creator = %v, members = %v, want none", creator, members)
	}
}

func TestCreateProjectLeavesNothingWhenTheMemberCannotBeAddedMySQL(t *testing.T) {
	db := mysqlTestDB(t, "")
	r := MySQLRepository{DB: db}
	u := apiKeyTestUser(t, r, "creator", RoleMember)
	before := scalar[int](t, db, `SELECT COUNT(*) FROM projects`)
	mustExec(t, db, `DROP TABLE project_members`)
	if _, err := r.CreateProject(withUser(t.Context(), u), "half"); err == nil {
		t.Error("CreateProject succeeded without recording the member")
	}
	if after := scalar[int](t, db, `SELECT COUNT(*) FROM projects`); after != before {
		t.Errorf("projects = %d, want %d: the project stayed without its member", after, before)
	}
}

func TestProjectMembersFollowDeletesMySQL(t *testing.T) {
	db := mysqlTestDB(t, "")
	r := MySQLRepository{DB: db}
	creator, other := apiKeyTestUser(t, r, "creator", RoleMember), apiKeyTestUser(t, r, "other", RoleMember)
	p, err := r.CreateProject(withUser(t.Context(), creator), "shared")
	if err != nil {
		t.Fatal(err)
	}
	mustExec(t, db, `INSERT INTO project_members(project_id, user_id) VALUES(?, ?)`, p.ID, other.ID)

	mustExec(t, db, `DELETE FROM users WHERE id=?`, creator.ID)
	if got, members := creatorAndMembers(t, db, p.ID); got.Valid || !slices.Equal(members, []int64{other.ID}) {
		t.Errorf("after deleting the creator: creator = %v, members = %v, want none and [%d]", got, members, other.ID)
	}
	if err := r.DeleteProject(t.Context(), p.ID); err != nil {
		t.Fatal(err)
	}
	if left := scalar[int](t, db, `SELECT COUNT(*) FROM project_members WHERE project_id=?`, p.ID); left != 0 {
		t.Errorf("members left after deleting the project = %d", left)
	}
}

// The first start with membership keeps what everyone could do before; later ones add nobody.
func TestProjectMembersAreSeededOnceMySQL(t *testing.T) {
	db := mysqlTestDB(t, "")
	r := MySQLRepository{DB: db}
	a, b := apiKeyTestUser(t, r, "a", RoleMember), apiKeyTestUser(t, r, "b", RoleMember)
	p, err := r.CreateProject(t.Context(), "second")
	if err != nil {
		t.Fatal(err)
	}
	mustExec(t, db, `DELETE FROM project_members`)
	mustExec(t, db, `DELETE FROM board_settings WHERE setting_key=?`, settingKeyProjectMembersSeeded)
	mustExec(t, db, `INSERT INTO project_members(project_id, user_id) VALUES(?, ?)`, p.ID, a.ID) // from an older start

	errs := make([]error, 4)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Go(func() { errs[i] = r.InitializeProjectMembers(t.Context()) })
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Errorf("start %d: %v", i, err)
		}
	}
	const pairs = `SELECT COUNT(*) FROM project_members`
	if got := scalar[int](t, db, pairs); got != 6 { // admin, a and b in both projects
		t.Fatalf("members = %d, want 6", got)
	}
	for _, u := range []User{a, b} {
		u, err := r.withMemberProjects(t.Context(), u)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := r.ListProjects(withUser(t.Context(), u)); err != nil || len(got) != 2 {
			t.Errorf("%s sees %d projects after the first start, %v, want both", u.LoginName, len(got), err)
		}
	}

	mustExec(t, db, `DELETE FROM project_members WHERE user_id=?`, b.ID)
	apiKeyTestUser(t, r, "later", RoleMember)
	if err := r.InitializeProjectMembers(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := scalar[int](t, db, pairs); got != 4 {
		t.Errorf("members after another start = %d, want 4: it must not add anyone again", got)
	}
}

// Without the rows there must be no marker, or everyone would stay locked out.
func TestProjectMembersSeedIsAllOrNothingMySQL(t *testing.T) {
	db := mysqlTestDB(t, "")
	r := MySQLRepository{DB: db}
	mustExec(t, db, `DELETE FROM board_settings WHERE setting_key=?`, settingKeyProjectMembersSeeded)
	mustExec(t, db, `ALTER TABLE project_members RENAME COLUMN user_id TO x`)
	if err := r.InitializeProjectMembers(t.Context()); err == nil {
		t.Fatal("the seed succeeded without the column it writes")
	}
	if n := scalar[int](t, db, `SELECT COUNT(*) FROM board_settings WHERE setting_key=?`, settingKeyProjectMembersSeeded); n != 0 {
		t.Error("the marker stayed although nobody was added")
	}
}
