package kanban

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestProjectTechDoc(t *testing.T) {
	t.Parallel()
	m := fresh()
	memberSession(t, m)
	m.members = map[int64][]int64{1: {1}, 2: {1}}
	m.projects = append(m.projects, Project{ID: 2, Name: "other", Position: 1})
	checkProjectTechDoc(t, NewHandler(m), HandlerTestSessionID, "mem-sess", 2)
}

func TestProjectTechDocMySQL(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	admin := apiKeyTestUser(t, r, "tech-admin", RoleAdmin)
	member := joinProjects(t, r, apiKeyTestUser(t, r, "tech-member", RoleMember), 1)
	other, err := r.CreateProject(t.Context(), "other")
	if err != nil {
		t.Fatal(err)
	}
	var sessions [2]string
	for i, u := range []User{admin, member} {
		s, err := r.CreateSession(t.Context(), u.ID, time.Now().UTC())
		if err != nil {
			t.Fatal(err)
		}
		sessions[i] = s.ID
	}
	checkProjectTechDoc(t, NewHandler(r), sessions[0], sessions[1], other.ID)
}

// member is in project 1 and not in other.
func checkProjectTechDoc(t *testing.T, h http.Handler, admin, member string, other int64) {
	t.Helper()
	const path = "/api/projects/1/tech-doc"
	call := func(session, method, path, body string, want int) string {
		t.Helper()
		res := requestWithCookie(h, method, path, body, session)
		if res.Code != want {
			t.Fatalf("%s %s = %d %.300s, want %d", method, path, res.Code, res.Body, want)
		}
		return res.Body.String()
	}
	parse := func(body string) ProjectTechDoc {
		t.Helper()
		var d ProjectTechDoc
		if err := json.Unmarshal([]byte(body), &d); err != nil {
			t.Fatal(err)
		}
		return d
	}
	body := func(d ProjectTechDoc) string {
		b, err := json.Marshal(map[string]any{
			"techStack": d.TechStack, "infrastructure": d.Infrastructure,
			"environments": d.Environments, "notes": d.Notes, "version": d.Version,
		})
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	same := func(name string, got, want ProjectTechDoc) {
		t.Helper()
		if (got.UpdatedAt == nil) != (want.Version == 0) {
			t.Errorf("%s: updatedAt = %v at version %d", name, got.UpdatedAt, got.Version)
		}
		got.UpdatedAt, want.UpdatedAt = nil, nil
		if got != want {
			t.Errorf("%s: got %+v, want %+v", name, got, want)
		}
	}

	if got, want := strings.TrimSpace(call(member, "GET", path, "", 200)), `{"techStack":"","infrastructure":"","environments":"","notes":"","version":0,"updatedAt":null}`; got != want {
		t.Errorf("nothing written: %s", got)
	}
	doc := ProjectTechDoc{TechStack: "- Go\n- Angular", Infrastructure: "Cloud Run", Environments: "本番 😀", Notes: "メモ"}
	saved := parse(call(member, "PUT", path, body(doc), 200))
	doc.Version = 1
	same("first save", saved, doc)
	same("read back", parse(call(admin, "GET", path, "", 200)), doc)

	// Someone else saves from the same version, or as if nothing had been written.
	for _, version := range []int64{0, 2} {
		stale := ProjectTechDoc{TechStack: "stale", Version: version}
		var conflict struct {
			Code    string
			Message string
			Current ProjectTechDoc
		}
		if err := json.Unmarshal([]byte(call(admin, "PUT", path, body(stale), 409)), &conflict); err != nil {
			t.Fatal(err)
		}
		if conflict.Code != "tech_doc_conflict" || conflict.Message != msgTechDocConflict {
			t.Errorf("conflict = %+v", conflict)
		}
		same("current in the conflict", conflict.Current, doc)
		same("unchanged by the conflict", parse(call(admin, "GET", path, "", 200)), doc)
	}
	doc.Notes = ""
	saved = parse(call(admin, "PUT", path, body(doc), 200))
	doc.Version = 2
	same("saved from the current version", saved, doc)
	// The same text again is a save too.
	saved = parse(call(admin, "PUT", path, body(doc), 200))
	doc.Version = 3
	same("same text", saved, doc)

	full := strings.Repeat("😀", maxTechDocFieldLen)
	doc = ProjectTechDoc{TechStack: full, Infrastructure: full, Environments: full, Notes: full, Version: 3}
	call(member, "PUT", path, body(doc), 200)
	doc.Version = 4
	same("full", parse(call(member, "GET", path, "", 200)), doc)

	for _, bad := range []string{
		`{}`,
		`{"infrastructure":"","environments":"","notes":"","version":4}`,
		`{"techStack":"","environments":"","notes":"","version":4}`,
		`{"techStack":"","infrastructure":"","notes":"","version":4}`,
		`{"techStack":"","infrastructure":"","environments":"","version":4}`,
		`{"techStack":"","infrastructure":"","environments":"","notes":""}`,
		`{"techStack":null,"infrastructure":"","environments":"","notes":"","version":4}`,
		`{"techStack":"","infrastructure":"","environments":"","notes":"","version":-1}`,
		`{"techStack":"","infrastructure":"","environments":"","notes":"","version":4,"x":1}`,
		body(ProjectTechDoc{TechStack: full + "a", Version: 4}),
		body(ProjectTechDoc{Infrastructure: full + "a", Version: 4}),
		body(ProjectTechDoc{Environments: full + "a", Version: 4}),
		body(ProjectTechDoc{Notes: full + "a", Version: 4}),
	} {
		call(member, "PUT", path, bad, 400)
	}
	same("unchanged by bad input", parse(call(member, "GET", path, "", 200)), doc)

	ok := body(ProjectTechDoc{TechStack: "x"})
	missing := call(admin, "GET", "/api/projects/999999/tech-doc", "", 404)
	for name, got := range map[string]string{
		"PUT to a missing project": call(admin, "PUT", "/api/projects/999999/tech-doc", ok, 404),
		"GET as an outsider":       call(member, "GET", "/api/projects/"+itoa(other)+"/tech-doc", "", 404),
		"PUT as an outsider":       call(member, "PUT", "/api/projects/"+itoa(other)+"/tech-doc", ok, 404),
	} {
		if got != missing {
			t.Errorf("%s: %s, want %s", name, got, missing)
		}
	}
	call(admin, "GET", "/api/projects/0/tech-doc", "", 400)
	call("", "GET", path, "", 401)
	call("", "PUT", path, ok, 401)
	// Each project has its own. The admin is not a member of the other one in the MySQL test.
	same("other project", parse(call(admin, "GET", "/api/projects/"+itoa(other)+"/tech-doc", "", 200)), ProjectTechDoc{})
}

func TestConcurrentTechDocSavesMySQL(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	for version := range int64(2) { // the insert, then the update
		const writers = 4
		var errs [writers]error
		var wg sync.WaitGroup
		for i := range writers {
			wg.Go(func() {
				_, errs[i] = r.PutProjectTechDoc(t.Context(), 1, ProjectTechDoc{TechStack: itoa(int64(i)), Version: version})
			})
		}
		wg.Wait()
		saved := 0
		for _, err := range errs {
			if err == nil {
				saved++
			} else if !errors.Is(err, ErrTechDocConflict) {
				t.Errorf("version %d: %v", version, err)
			}
		}
		if saved != 1 {
			t.Errorf("version %d: %d saves went through, want 1", version, saved)
		}
	}
}

func TestTechDocGoesWithTheProjectMySQL(t *testing.T) {
	db := mysqlTestDB(t, "")
	r := MySQLRepository{DB: db}
	p, err := r.CreateProject(t.Context(), "gone")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.PutProjectTechDoc(t.Context(), p.ID, ProjectTechDoc{TechStack: "x"}); err != nil {
		t.Fatal(err)
	}
	if err := r.DeleteProject(t.Context(), p.ID); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM project_tech_docs`).Scan(&n); err != nil || n != 0 {
		t.Errorf("%d rows left, %v", n, err)
	}
}

func TestInitializeProjectTechDocsMySQL(t *testing.T) {
	db := mysqlTestDB(t, "")
	want := tableShape(t, db, "project_tech_docs")
	mustExec(t, db, `DROP TABLE project_tech_docs`)
	for range 2 {
		if err := (MySQLRepository{DB: db}).InitializeProjectTechDocs(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if got := tableShape(t, db, "project_tech_docs"); got != want {
		t.Errorf("got\n%s\nwant (001_schema.sql)\n%s", got, want)
	}
}
