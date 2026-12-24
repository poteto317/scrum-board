package kanban

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// adminContext is the admin of seedHandlerTestAuth and a context of that user.
func adminContext(t *testing.T, r MySQLRepository) (User, context.Context) {
	t.Helper()
	u := User{Role: RoleAdmin}
	if err := r.DB.QueryRow(`SELECT id FROM users WHERE login_name='admin'`).Scan(&u.ID); err != nil {
		t.Fatal(err)
	}
	return u, withUser(t.Context(), u)
}

// handOutSharedSettings runs the first start after the shared rows were split, whatever happened before.
func handOutSharedSettings(t *testing.T, r MySQLRepository) {
	t.Helper()
	forgetSplit(t, r.DB)
	if err := r.InitializeUserViewSettings(t.Context()); err != nil {
		t.Fatal(err)
	}
}

// forgetSplit puts the database back to before InitializeUserViewSettings.
func forgetSplit(t *testing.T, db *sql.DB) {
	t.Helper()
	mustExec(t, db, `DROP TABLE IF EXISTS user_list_filters, user_header_menus`)
	mustExec(t, db, `DELETE FROM board_settings WHERE setting_key IN ('list_filter_split', 'header_menu_split')`)
}

// saveSharedSettings fills the rows everybody used to share.
func saveSharedSettings(t *testing.T, db *sql.DB) {
	t.Helper()
	mustExec(t, db, `UPDATE workspace_list_filter SET board_query_text='bq', board_status_ids='[1]', board_label_ids='[2]',
 backlog_query_text='lq', backlog_status_ids='[3]', backlog_label_ids='[4]'`)
	mustExec(t, db, `REPLACE INTO workspace_header_menu(id, payload) VALUES(1, '{"board": {"hiddenIds": ["open_trash"]}}')`)
}

// userSettingRows lists a table as "user/project: values", in order.
func userSettingRows(t *testing.T, db *sql.DB, table, values string) []string {
	t.Helper()
	rows, err := db.Query(`SELECT CONCAT(user_id, '/', project_id, ': ', ` + values + `) FROM ` + table + ` ORDER BY user_id, project_id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	got := []string{}
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		got = append(got, s)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return got
}

func filterRows(t *testing.T, db *sql.DB) []string {
	return userSettingRows(t, db, "user_list_filters",
		`CONCAT_WS(' ', board_query_text, board_status_ids, board_label_ids, backlog_query_text, backlog_status_ids, backlog_label_ids)`)
}

func menuRows(t *testing.T, db *sql.DB) []string {
	return userSettingRows(t, db, "user_header_menus", `payload`)
}

// farProject is a project whose id no user has, so swapped arguments cannot go unnoticed.
func farProject(t *testing.T, db *sql.DB, name string) int64 {
	t.Helper()
	res, err := db.Exec(`INSERT INTO projects(id, name) SELECT GREATEST(MAX(id)+1, 1000), ? FROM projects`, name)
	if err != nil {
		t.Fatal(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if err := insertDefaultColumns(t.Context(), tx, id); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestInitializeUserViewSettingsHandsOutTheSharedRowsOnceMySQL(t *testing.T) {
	db := mysqlTestDB(t, "")
	r := MySQLRepository{DB: db}
	wantFilters, wantMenus := tableShape(t, db, "user_list_filters"), tableShape(t, db, "user_header_menus")
	admin, _ := adminContext(t, r)
	one, two := farProject(t, db, "one"), farProject(t, db, "two")
	member := joinProjects(t, r, apiKeyTestUser(t, r, "member", RoleMember), one)
	outsider := apiKeyTestUser(t, r, "outsider", RoleMember)
	if n := scalar[int](t, db, fmt.Sprintf(`SELECT COUNT(*) FROM project_members WHERE user_id=%d`, admin.ID)); n != 0 {
		t.Fatalf("the admin is in %d projects, want none: the role alone must be enough", n)
	}
	saveSharedSettings(t, db)
	forgetSplit(t, db)

	errs := make([]error, 4)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Go(func() { errs[i] = r.InitializeUserViewSettings(t.Context()) })
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Errorf("start %d: %v", i, err)
		}
	}
	if got := tableShape(t, db, "user_list_filters"); got != wantFilters {
		t.Errorf("user_list_filters =\n%s\nwant (001_schema.sql)\n%s", got, wantFilters)
	}
	if got := tableShape(t, db, "user_header_menus"); got != wantMenus {
		t.Errorf("user_header_menus =\n%s\nwant (001_schema.sql)\n%s", got, wantMenus)
	}
	pairs := []string{
		fmt.Sprintf("%d/1: ", admin.ID), fmt.Sprintf("%d/%d: ", admin.ID, one), fmt.Sprintf("%d/%d: ", admin.ID, two),
		fmt.Sprintf("%d/%d: ", member.ID, one),
	}
	check := func(when string) {
		t.Helper()
		var filters, menus []string
		for _, p := range pairs {
			filters = append(filters, p+"bq [1] [2] lq [3] [4]")
			menus = append(menus, p+`{"board": {"hiddenIds": ["open_trash"]}}`)
		}
		if got := filterRows(t, db); !slices.Equal(got, filters) {
			t.Errorf("%s: filters = %q, want %q", when, got, filters)
		}
		if got := menuRows(t, db); !slices.Equal(got, menus) {
			t.Errorf("%s: menus = %q, want %q", when, got, menus)
		}
	}
	check("first start")

	// The shared search words go to nobody else, and a user's own value is not overwritten.
	joinProjects(t, r, outsider, one)
	farProject(t, db, "three")
	mustExec(t, db, `UPDATE workspace_list_filter SET board_query_text='newer'`)
	if err := r.InitializeUserViewSettings(t.Context()); err != nil {
		t.Fatal(err)
	}
	check("later start")
}

func TestInitializeUserViewSettingsKeepsNothingWhenItFailsMySQL(t *testing.T) {
	db := mysqlTestDB(t, "")
	r := MySQLRepository{DB: db}
	saveSharedSettings(t, db)
	handOutSharedSettings(t, r)
	want := filterRows(t, db)
	if len(want) == 0 {
		t.Fatal("nothing was handed out")
	}
	// The last row is already there, so the copy fails after it wrote the others.
	mustExec(t, db, `DELETE FROM board_settings WHERE setting_key='list_filter_split'`)
	farProject(t, db, "late")
	mustExec(t, db, `DELETE FROM user_list_filters`)
	admin, _ := adminContext(t, r)
	last := scalar[int64](t, db, `SELECT MAX(id) FROM projects`)
	mustExec(t, db, `INSERT INTO user_list_filters(user_id, project_id, board_status_ids, board_label_ids, backlog_status_ids, backlog_label_ids)
 VALUES(?, ?, '[]', '[]', '[]', '[]')`, admin.ID, last)
	if err := r.InitializeUserViewSettings(t.Context()); err == nil {
		t.Fatal("the copy did not fail")
	}
	if got := filterRows(t, db); len(got) != 1 {
		t.Errorf("rows after the failure = %q, want only the one from before", got)
	}
	if n := scalar[int](t, db, `SELECT COUNT(*) FROM board_settings WHERE setting_key='list_filter_split'`); n != 0 {
		t.Error("the failed start is marked as done")
	}
}

// A start that stopped between the two settings goes on with the one that is left.
func TestInitializeUserViewSettingsGoesOnAfterTheFirstSettingMySQL(t *testing.T) {
	db := mysqlTestDB(t, "")
	r := MySQLRepository{DB: db}
	saveSharedSettings(t, db)
	handOutSharedSettings(t, r)
	want := menuRows(t, db)
	if len(want) == 0 {
		t.Fatal("nothing was handed out")
	}
	mustExec(t, db, `DELETE FROM user_list_filters`)
	mustExec(t, db, `DELETE FROM user_header_menus`)
	mustExec(t, db, `DELETE FROM board_settings WHERE setting_key='header_menu_split'`)
	if err := r.InitializeUserViewSettings(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := menuRows(t, db); !slices.Equal(got, want) {
		t.Errorf("menus = %q, want %q", got, want)
	}
	if got := filterRows(t, db); len(got) != 0 {
		t.Errorf("filters = %q, want none: they were handed out before", got)
	}
}

// Without a shared row there is nothing to hand out, and a row that appears later stays unused.
func TestInitializeUserViewSettingsWithoutSharedRowsMySQL(t *testing.T) {
	db := mysqlTestDB(t, "")
	r := MySQLRepository{DB: db}
	mustExec(t, db, `DELETE FROM workspace_list_filter`)
	mustExec(t, db, `DELETE FROM workspace_header_menu`)
	handOutSharedSettings(t, r)
	if n := scalar[int](t, db, `SELECT COUNT(*) FROM board_settings WHERE setting_key IN ('list_filter_split', 'header_menu_split')`); n != 2 {
		t.Errorf("%d settings are marked as handed out, want 2", n)
	}
	mustExec(t, db, `INSERT INTO workspace_header_menu(id, payload) VALUES(1, '{"board": {"hiddenIds": ["open_trash"]}}')`)
	if err := r.InitializeUserViewSettings(t.Context()); err != nil {
		t.Fatal(err)
	}
	if f, m := filterRows(t, db), menuRows(t, db); len(f)+len(m) != 0 {
		t.Errorf("filters = %q, menus = %q, want none", f, m)
	}
}

func TestInitializeUserViewSettingsWaitsForItsLockMySQL(t *testing.T) {
	db := mysqlTestDB(t, "")
	conn, err := db.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	release, err := acquireNamedLock(t.Context(), conn, userViewSettingsMigrateLock, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	if err := (MySQLRepository{DB: db}).InitializeUserViewSettings(ctx); err == nil {
		t.Error("ran while another instance held the lock")
	}
}

// Two users and two projects each keep their own values, and saving again replaces all of them.
func TestViewSettingsAreKeptPerUserAndProjectMySQL(t *testing.T) {
	db := mysqlTestDB(t, "")
	r := MySQLRepository{DB: db}
	one, two := farProject(t, db, "one"), farProject(t, db, "two")
	a := joinProjects(t, r, apiKeyTestUser(t, r, "a", RoleMember), one, two)
	b := joinProjects(t, r, apiKeyTestUser(t, r, "b", RoleMember), one, two)
	type key struct{ user, project int64 }
	filters, menus := map[key]WorkspaceListFilters{}, map[key]WorkspaceHeaderMenu{}
	var wantFilters, wantMenus []string
	n := 0
	for _, u := range []User{a, b} {
		ctx := withUser(t.Context(), u)
		for _, p := range []int64{one, two} {
			for range 2 {
				n++
				labels := make([]int64, 2)
				for i := range labels {
					l, err := r.CreateLabel(ctx, p, LabelInput{Name: fmt.Sprintf("l%d-%d", n, i), Color: "#ef4444"})
					if err != nil {
						t.Fatal(err)
					}
					labels[i] = l.ID
				}
				f := WorkspaceListFilters{
					Board:   ListFilter{Query: fmt.Sprintf("b%d", n), StatusIDs: []int64{columnIn(t, r, p, defaultColumnNames[n%2])}, LabelIDs: labels[:1]},
					Backlog: ListFilter{Query: fmt.Sprintf("l%d", n), StatusIDs: []int64{columnIn(t, r, p, defaultColumnNames[n%2+2])}, LabelIDs: labels[1:]},
				}
				if _, err := r.PutListFilter(ctx, p, f); err != nil {
					t.Fatal(err)
				}
				hidden := [][]string{{"open_trash"}, {"open_item_templates"}}[n%2]
				m := WorkspaceHeaderMenu{Board: PageHeaderMenu{hidden}, Backlog: PageHeaderMenu{[]string{}}, ItemDetail: PageHeaderMenu{[]string{}}}
				if u.ID == b.ID {
					m.Board, m.Backlog = m.Backlog, m.Board
				}
				if p == two {
					m.ItemDetail = PageHeaderMenu{[]string{"item_favorite"}}
				}
				if _, err := r.PutHeaderMenu(ctx, p, m); err != nil {
					t.Fatal(err)
				}
				filters[key{u.ID, p}], menus[key{u.ID, p}] = f, m
			}
			f := filters[key{u.ID, p}]
			wantFilters = append(wantFilters, fmt.Sprintf("%d/%d: %s %v %v %s %v %v", u.ID, p,
				f.Board.Query, f.Board.StatusIDs, f.Board.LabelIDs, f.Backlog.Query, f.Backlog.StatusIDs, f.Backlog.LabelIDs))
			wantMenus = append(wantMenus, fmt.Sprintf("%d/%d: ", u.ID, p))
		}
	}
	if got := filterRows(t, db); !slices.Equal(got, wantFilters) {
		t.Errorf("filters = %q, want %q", got, wantFilters)
	}
	if got := menuRows(t, db); len(got) != len(wantMenus) {
		t.Errorf("menus = %q, want one for each of %q", got, wantMenus)
	}
	for k, want := range filters {
		ctx := withUser(t.Context(), User{ID: k.user, Role: RoleMember})
		if got, err := r.GetListFilter(ctx, k.project); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("filter of %v = %+v, %v, want %+v", k, got, err, want)
		}
		if got, err := r.GetHeaderMenu(ctx, k.project); err != nil || !reflect.DeepEqual(got, menus[k]) {
			t.Errorf("menu of %v = %+v, %v, want %+v", k, got, err, menus[k])
		}
	}

	if err := r.DeleteProject(t.Context(), one); err != nil {
		t.Fatal(err)
	}
	mustExec(t, db, `DELETE FROM users WHERE id=?`, a.ID)
	left := fmt.Sprintf("%d/%d: ", b.ID, two)
	for _, got := range [][]string{filterRows(t, db), menuRows(t, db)} {
		if len(got) != 1 || !strings.HasPrefix(got[0], left) {
			t.Errorf("after deleting a project and a user: %q, want only %s", got, left)
		}
	}
}

// Columns and labels of another project are dropped both when saving and when reading.
func TestListFilterDropsWhatAnotherProjectOwnsMySQL(t *testing.T) {
	db := mysqlTestDB(t, "")
	r := MySQLRepository{DB: db}
	admin, ctx := adminContext(t, r)
	one, two := farProject(t, db, "one"), farProject(t, db, "two")
	hidden, err := r.CreateColumn(ctx, two, "OnlyTwo")
	if err != nil {
		t.Fatal(err)
	}
	mine, err := r.CreateLabel(ctx, one, LabelInput{Name: "mine", Color: "#ef4444"})
	if err != nil {
		t.Fatal(err)
	}
	theirs, err := r.CreateLabel(ctx, two, LabelInput{Name: "theirs", Color: "#ef4444"})
	if err != nil {
		t.Fatal(err)
	}
	todo := columnIn(t, r, one, "Todo")
	in := ListFilter{StatusIDs: []int64{todo, hidden.ID}, LabelIDs: []int64{mine.ID, theirs.ID}}
	want := ListFilter{StatusIDs: []int64{todo}, LabelIDs: []int64{mine.ID}}
	put, err := r.PutListFilter(ctx, one, WorkspaceListFilters{Board: in, Backlog: in})
	if err != nil || !reflect.DeepEqual(put, WorkspaceListFilters{Board: want, Backlog: want}) {
		t.Errorf("PUT = %+v, %v, want %+v for both", put, err, want)
	}
	mustExec(t, db, `UPDATE user_list_filters SET board_status_ids=JSON_ARRAY(?, ?), board_label_ids=JSON_ARRAY(?, ?) WHERE user_id=?`,
		todo, hidden.ID, mine.ID, theirs.ID, admin.ID)
	if got, err := r.GetListFilter(ctx, one); err != nil || !reflect.DeepEqual(got.Board, want) {
		t.Errorf("GET = %+v, %v, want %+v", got.Board, err, want)
	}
}

const (
	filterBody = `{"board":{"query":"%s","statusIds":[],"labelIds":[]},"backlog":{"query":"","statusIds":[],"labelIds":[]}}`
	menuBody   = `{"board":{"hiddenIds":["%s"]},"backlog":{"hiddenIds":[]},"itemDetail":{"hiddenIds":[]}}`
)

// viewSettingsRepo has two projects, and a member who is in the second one only.
func viewSettingsRepo(t *testing.T) (h http.Handler, member string) {
	t.Helper()
	m := fresh()
	m.projects = append(m.projects, Project{ID: 2, Name: "second"})
	member = memberSession(t, m)
	m.members = map[int64][]int64{2: {2}}
	return NewHandler(m), member
}

func TestViewSettingsHandlersKeepUsersAndProjectsApart(t *testing.T) {
	h, member := viewSettingsRepo(t)
	for _, tc := range []struct{ path, body, first, second, third string }{
		{"/api/list-filter", filterBody, "one", "two", "three"},
		{"/api/header-menu", menuBody, "open_trash", "open_item_templates", "open_projects"},
	} {
		send := func(method, session, project, value string) string {
			t.Helper()
			body := ""
			if value != "" {
				body = fmt.Sprintf(tc.body, value)
			}
			res := requestWithCookie(h, method, tc.path+"?projectId="+project, body, session)
			if res.Code != http.StatusOK {
				t.Fatalf("%s %s = %d %s", method, tc.path, res.Code, res.Body)
			}
			return res.Body.String()
		}
		for _, s := range []struct{ session, project, value string }{
			{HandlerTestSessionID, "1", tc.first}, {HandlerTestSessionID, "2", tc.second}, {member, "2", tc.third},
		} {
			send("PUT", s.session, s.project, s.value)
		}
		for _, s := range []struct{ session, project, value string }{
			{HandlerTestSessionID, "1", tc.first}, {HandlerTestSessionID, "2", tc.second}, {member, "2", tc.third},
		} {
			got := send("GET", s.session, s.project, "")
			for _, v := range []string{tc.first, tc.second, tc.third} {
				if strings.Contains(got, `"`+v+`"`) != (v == s.value) {
					t.Errorf("%s project %s = %s, want only %q", tc.path, s.project, got, s.value)
				}
			}
		}
	}
}

func TestViewSettingsHandlersCheckTheProjectAndTheUser(t *testing.T) {
	h, member := viewSettingsRepo(t)
	m := fresh()
	alone := memberSession(t, m)
	m.members = map[int64][]int64{}
	noProject := NewHandler(m)
	for path, body := range map[string]string{
		"/api/list-filter": fmt.Sprintf(filterBody, "x"), "/api/header-menu": fmt.Sprintf(menuBody, "open_trash"),
	} {
		for _, q := range []string{"?projectId=1", "?projectId=99", "?projectId=0", "?projectId=x"} {
			for _, method := range []string{"GET", "PUT"} {
				if res := requestWithCookie(h, method, path+q, body, member); res.Code != http.StatusBadRequest {
					t.Errorf("%s %s%s = %d %s, want 400", method, path, q, res.Code, res.Body)
				}
			}
		}
		notMine := requestWithCookie(h, "GET", path+"?projectId=1", "", member).Body.String()
		if missing := requestWithCookie(h, "GET", path+"?projectId=99", "", member).Body.String(); notMine != missing {
			t.Errorf("%s tells a project of others (%s) from one that does not exist (%s)", path, notMine, missing)
		}
		if res := requestWithCookie(noProject, "GET", path, "", alone); res.Code != http.StatusOK || !json.Valid(res.Body.Bytes()) {
			t.Errorf("GET %s without any project = %d %s, want 200", path, res.Code, res.Body)
		}
		if res := requestWithCookie(noProject, "PUT", path, body, alone); res.Code != http.StatusBadRequest {
			t.Errorf("PUT %s without any project = %d %s, want 400", path, res.Code, res.Body)
		}
		if res := requestAnon(h, "PUT", path, body); res.Code != http.StatusUnauthorized {
			t.Errorf("PUT %s without a login = %d, want 401", path, res.Code)
		}
	}
}
