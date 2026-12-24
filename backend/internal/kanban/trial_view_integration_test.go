package kanban

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type trialServer struct {
	r          MySQLRepository
	h          http.Handler
	admin      User
	adminLogin string // session
}

func newTrialServer(t *testing.T) trialServer {
	t.Helper()
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	mustInit(t, r)
	admin, err := r.GetUserByLoginName(t.Context(), "admin")
	if err != nil {
		t.Fatal(err)
	}
	s, err := r.CreateSession(t.Context(), admin.ID, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	return trialServer{r: r, h: openTrials(r), admin: admin, adminLogin: s.ID}
}

func (s trialServer) loggedIn(t *testing.T, session string) User {
	t.Helper()
	u, err := s.r.UserBySessionID(t.Context(), session, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestTrialSampleMySQL(t *testing.T) {
	s := newTrialServer(t)
	trial := mustStartTrial(t, s.h, "192.0.2.1")
	db := s.r.DB
	for query, want := range map[string]int{
		`SELECT COUNT(*) FROM items WHERE project_id = ? AND created_by_user_id = (SELECT MAX(user_id) FROM trial_users)`:                                   12,
		`SELECT COUNT(*) FROM items i JOIN projects p ON p.id = i.project_id JOIN item_comments c ON c.item_id = i.id WHERE p.id = ?`:                       3,
		`SELECT COUNT(*) FROM labels WHERE project_id = ?`:                                                                                                  4,
		`SELECT COUNT(*) FROM sprints s JOIN sprint_items i ON i.sprint_id = s.id WHERE s.project_id = ? AND s.status = 'active'`:                           6,
		`SELECT COUNT(*) FROM recurring_rules WHERE project_id = ? AND enabled = 0`:                                                                         1,
		`SELECT COUNT(DISTINCT i.column_id) FROM items i JOIN board_columns c ON c.id = i.column_id AND c.project_id = i.project_id WHERE i.project_id = ?`: 5,
		`SELECT COUNT(*) FROM items WHERE project_id = ? AND due_at > NOW()`:                                                                                3,
		`SELECT COUNT(*) FROM project_members WHERE project_id = ?`:                                                                                         1,
	} {
		if got := scalar[int](t, db, query, trial.project); got != want {
			t.Errorf("%d, want %d: %s", got, want, query)
		}
	}
}

func TestTrialGoesOnWithoutTheClientMySQL(t *testing.T) {
	s := newTrialServer(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	trialWith(ctx, s.h, "192.0.2.1", `{}`)
	if n := scalar[int](t, s.r.DB, `SELECT COUNT(*) FROM trial_users`); n != 1 {
		t.Errorf("%d trials counted", n)
	}
	if n := scalar[int](t, s.r.DB, `SELECT COUNT(*) FROM items i JOIN projects p ON p.id = i.project_id WHERE p.name = ?`, trialProjectName); n != 12 {
		t.Errorf("%d items", n)
	}
}

// What an admin reads stays the same when others start a trial, with a session as with an API key.
func TestAdminDoesNotSeeTrialsMySQL(t *testing.T) {
	s := newTrialServer(t)
	word := "材料名でレシピを検索"
	project := int64(1)
	if _, err := s.r.CreateItem(withUser(t.Context(), s.admin), ItemInput{ColumnID: columnIn(t, s.r, 1, todoColumnName), ProjectID: &project, Title: "管理者のもの"}); err != nil {
		t.Fatal(err)
	}
	key, err := s.r.CreateAPIKey(t.Context(), s.admin.ID, "k")
	if err != nil {
		t.Fatal(err)
	}
	reads := func(project int64) map[string][3]string {
		return map[string][3]string{
			"projects":    {"GET", "/api/projects", ""},
			"board":       {"GET", fmt.Sprint("/api/board?projectId=", project), ""},
			"meta":        {"GET", fmt.Sprint("/api/board/meta?projectId=", project), ""},
			"todo count":  {"GET", "/api/todo-count", ""},
			"item titles": {"GET", fmt.Sprint("/api/item-titles?numbers=1,2&projectId=", project), ""},
			"search":      {"POST", "/api/item-search", fmt.Sprintf(`{"projectId":%d,"query":%q}`, project, word)},
			"labels":      {"GET", fmt.Sprint("/api/labels?projectId=", project), ""},
			"users":       {"GET", "/api/users", ""},
		}
	}
	callers := map[string]func(method, path, body string) *httptest.ResponseRecorder{
		"session": func(m, p, b string) *httptest.ResponseRecorder { return requestWithCookie(s.h, m, p, b, s.adminLogin) },
		"API key": func(m, p, b string) *httptest.ResponseRecorder { return requestWithBearer(s.h, m, p, b, key.APIKey) },
	}
	before := map[string]string{}
	for who, send := range callers {
		for name, q := range reads(1) {
			w := send(q[0], q[1], q[2])
			if w.Code != 200 {
				t.Fatal(who, name, w.Code, w.Body)
			}
			before[who+name] = w.Body.String()
		}
	}
	trial := mustStartTrial(t, s.h, "192.0.2.1")
	it := scalar[int64](t, s.r.DB, `SELECT id FROM items WHERE project_id = ? AND title LIKE ?`, trial.project, word+"%")
	item, err := s.r.GetItem(t.Context(), it)
	if err != nil {
		t.Fatal(err)
	}
	for who, send := range callers {
		for name, q := range reads(1) {
			if w := send(q[0], q[1], q[2]); w.Body.String() != before[who+name] {
				t.Errorf("%s, %s changed from\n%s\nto\n%s", who, name, before[who+name], w.Body)
			}
		}
		for name, q := range map[string][3]string{
			"item":      {"GET", fmt.Sprint("/api/items/", it), ""},
			"by number": {"GET", fmt.Sprintf("/api/items/by-number/%d?projectId=%d", item.Number, trial.project), ""},
			"board":     {"GET", fmt.Sprint("/api/board?projectId=", trial.project), ""},
			"change":    {"PATCH", fmt.Sprint("/api/items/", it), `{"title":"x"}`},
			"rename":    {"PATCH", fmt.Sprint("/api/projects/", trial.project), `{"name":"x"}`},
			"members":   {"POST", fmt.Sprintf("/api/projects/%d/members", trial.project), `{"loginName":"admin"}`},
			"order":     {"PUT", "/api/projects/order", fmt.Sprintf(`{"projectIds":[%d,1]}`, trial.project)},
		} {
			if w := send(q[0], q[1], q[2]); w.Code < 400 || w.Code >= 500 || strings.Contains(w.Body.String(), word) {
				t.Errorf("%s, %s of a trial: %d %s", who, name, w.Code, w.Body)
			}
		}
		if w := send("POST", "/api/item-search", fmt.Sprintf(`{"projectId":%d,"query":%q}`, trial.project, word)); strings.Contains(w.Body.String(), word) {
			t.Errorf("%s finds an item of a trial: %s", who, w.Body)
		}
	}
	// The same requests find something for the trial itself.
	for name, q := range reads(trial.project) {
		w := requestWithCookie(s.h, q[0], q[1], q[2], trial.session)
		if w.Code != 200 {
			t.Errorf("the trial, %s: %d %s", name, w.Code, w.Body)
		}
		if name == "search" && !strings.Contains(w.Body.String(), word) {
			t.Errorf("the trial finds nothing: %s", w.Body)
		}
		if name == "todo count" && !strings.Contains(w.Body.String(), `"count":4`) {
			t.Errorf("the trial's count: %s", w.Body)
		}
	}
	// The search of the AI tools.
	found := func(session string) int {
		u := s.loggedIn(t, session)
		items, err := s.r.SearchProjectItems(t.Context(), trial.project, ItemSearch{Terms: []string{word}, Viewer: itemSearchViewer(&u)})
		if err != nil {
			t.Fatal(err)
		}
		return len(items)
	}
	if a, own := found(s.adminLogin), found(trial.session); a != 0 || own != 1 {
		t.Errorf("AI search: %d for an admin, %d for the trial", a, own)
	}
}

func TestTrialsAreStrangersMySQL(t *testing.T) {
	s := newTrialServer(t)
	a, b := mustStartTrial(t, s.h, "192.0.2.1"), mustStartTrial(t, s.h, "192.0.2.2")
	if a.project == b.project || a.user.ID == b.user.ID {
		t.Fatal("not separate")
	}
	it := scalar[int64](t, s.r.DB, `SELECT MIN(id) FROM items WHERE project_id = ?`, b.project)
	for _, path := range []string{fmt.Sprint("/api/items/", it), fmt.Sprint("/api/board?projectId=", b.project), "/api/board?projectId=1"} {
		if w := requestWithCookie(s.h, "GET", path, "", a.session); w.Code != 404 && w.Code != 400 { // as for a project that does not exist
			t.Errorf("%s: %d", path, w.Code)
		}
		if w := requestWithCookie(s.h, "GET", strings.Replace(path, "projectId=1", fmt.Sprint("projectId=", b.project), 1), "", b.session); w.Code != 200 {
			t.Errorf("its owner, %s: %d", path, w.Code)
		}
	}
	if w := requestWithCookie(s.h, "POST", "/api/item-search", fmt.Sprintf(`{"projectId":%d,"query":"レシピ"}`, b.project), a.session); strings.Contains(w.Body.String(), "レシピ") {
		t.Errorf("search: %s", w.Body)
	}
	if w := requestWithCookie(s.h, "GET", "/api/users", "", a.session); strings.Contains(w.Body.String(), b.user.LoginName) || !strings.Contains(w.Body.String(), a.user.LoginName) {
		t.Errorf("users: %s", w.Body)
	}
}

// To everyone else the account of a trial does not exist: the answers are those for nobody.
func TestTrialAccountIsNobodyMySQL(t *testing.T) {
	s := newTrialServer(t)
	trial := mustStartTrial(t, s.h, "192.0.2.1")
	same := func(name string, got, nobody *httptest.ResponseRecorder) {
		t.Helper()
		if got.Code != 404 || got.Code != nobody.Code || got.Body.String() != nobody.Body.String() {
			t.Errorf("%s: %d %s, for nobody %d %s", name, got.Code, got.Body, nobody.Code, nobody.Body)
		}
	}
	add := func(name string) *httptest.ResponseRecorder {
		return requestWithCookie(s.h, "POST", "/api/projects/1/members", `{"loginName":"`+name+`"}`, s.adminLogin)
	}
	same("member", add(trial.user.LoginName), add("nobody"))
	patch := func(id int64) *httptest.ResponseRecorder {
		return requestWithCookie(s.h, "PATCH", fmt.Sprint("/api/users/", id), `{"displayName":"x"}`, s.adminLogin)
	}
	same("change", patch(trial.user.ID), patch(99999))
	if n := scalar[int](t, s.r.DB, `SELECT COUNT(*) FROM security_audit_events WHERE target_user_id = ?`, trial.user.ID); n != 0 {
		t.Error("an audit event would keep the account from being deleted")
	}
}

func TestLastProjectBesideTrialsMySQL(t *testing.T) {
	s := newTrialServer(t)
	trial := mustStartTrial(t, s.h, "192.0.2.1")
	mustExec(t, s.r.DB, `DELETE FROM items WHERE project_id IN (1, ?)`, trial.project)
	if err := s.r.DeleteProject(withUser(t.Context(), s.loggedIn(t, s.adminLogin)), 1); !errors.Is(err, ErrProjectConflict) {
		t.Errorf("the last project an admin sees: %v", err)
	}
	if err := s.r.DeleteProject(withUser(t.Context(), s.loggedIn(t, trial.session)), trial.project); err != nil {
		t.Errorf("the trial's own: %v", err)
	}
}

// The jobs take a while for every rule, and what they create is not counted as a change of the trial.
func TestJobsLeaveTrialsOutMySQL(t *testing.T) {
	s := newTrialServer(t)
	trial := s.loggedIn(t, mustStartTrial(t, s.h, "192.0.2.1").session)
	db := s.r.DB
	theirs := scalar[int64](t, db, `SELECT id FROM projects WHERE created_by_user_id = ?`, trial.ID)
	for _, project := range []int64{1, theirs} {
		mustExec(t, db, `INSERT INTO recurring_rules(project_id, name, title, description, cron, timezone, column_id, enabled, created_at)
 VALUES(?, 'r', 'made by the job', '', '* * * * *', 'Asia/Tokyo', ?, 1, UTC_TIMESTAMP() - INTERVAL 1 HOUR)`,
			project, columnIn(t, s.r, project, todoColumnName))
		mustExec(t, db, `INSERT INTO sprint_weekly_rules(project_id, name, goal) VALUES(?, 'weekly', '')`, project)
	}
	saved := sprintWeeklyNow
	t.Cleanup(func() { sprintWeeklyNow = saved })
	sprintWeeklyNow = func() time.Time { return time.Date(2026, 12, 27, 3, 0, 0, 0, time.UTC) } // a Sunday

	if created, _, failed, err := s.r.RunRecurring(t.Context()); err != nil || created != 1 || failed != 0 {
		t.Errorf("recurring: %d created, %d failed, %v", created, failed, err)
	}
	if created, err := s.r.RunWeeklySprints(t.Context()); err != nil || created != 1 {
		t.Errorf("weekly: %d created, %v", created, err)
	}
	for _, table := range []string{"items WHERE title = 'made by the job'", "sprints WHERE name = 'weekly'"} {
		if project := scalar[int64](t, db, `SELECT MAX(project_id) FROM `+table); project != 1 {
			t.Errorf("%s: made in project %d", table, project)
		}
	}
}
