package kanban

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

// Two users switch projects over HTTP. Every request that leaves projectId out must follow the
// caller's own choice, on both repositories.
func TestActiveProjectBelongsToTheUser(t *testing.T) {
	t.Parallel()
	m := fresh()
	memberSession(t, m)
	checkActiveProjectBelongsToTheUser(t, NewHandler(m), HandlerTestSessionID, "mem-sess")
}

func TestActiveProjectBelongsToTheUserMySQL(t *testing.T) {
	db := mysqlTestDB(t, "")
	mustExec(t, db, `DELETE FROM items`) // the sample items of 001_schema.sql
	r := MySQLRepository{DB: db}
	var ids [2]string
	for i, name := range []string{"first", "second"} {
		u := joinProjects(t, r, apiKeyTestUser(t, r, name, RoleMember), 1)
		s, err := r.CreateSession(t.Context(), u.ID, time.Now().UTC())
		if err != nil {
			t.Fatal(err)
		}
		ids[i] = s.ID
	}
	checkActiveProjectBelongsToTheUser(t, NewHandler(r), ids[0], ids[1])
}

func checkActiveProjectBelongsToTheUser(t *testing.T, h http.Handler, switcher, other string) {
	call := func(session, method, path, body string, want int, out any) {
		t.Helper()
		res := requestWithCookie(h, method, path, body, session)
		if res.Code != want {
			t.Fatalf("%s %s = %d %s, want %d", method, path, res.Code, res.Body, want)
		}
		if out != nil {
			if err := json.Unmarshal(res.Body.Bytes(), out); err != nil {
				t.Fatal(err)
			}
		}
	}
	var before Board
	call(other, "GET", "/api/board", "", 200, &before)
	shared, column := before.Settings.ActiveProjectID, itoa(before.Columns[0].ID)
	var p Project
	call(switcher, "POST", "/api/projects", `{"name":"mine"}`, 201, &p)
	var patched struct{ Settings BoardSettings }
	call(switcher, "PATCH", "/api/board/settings", `{"activeProjectId":`+itoa(p.ID)+`}`, 200, &patched)
	if patched.Settings.ActiveProjectID != p.ID {
		t.Errorf("PATCH answered active %d, want %d", patched.Settings.ActiveProjectID, p.ID)
	}

	for _, c := range []struct {
		who, session string
		project      int64
	}{{"switcher", switcher, p.ID}, {"other", other, shared}} {
		var a, b Item
		call(c.session, "POST", "/api/items", `{"columnId":`+column+`,"title":"a"}`, 201, &a)
		call(c.session, "POST", "/api/items", `{"columnId":`+column+`,"title":"b"}`, 201, &b)
		if a.ProjectID != c.project {
			t.Errorf("%s: created in project %d, want %d", c.who, a.ProjectID, c.project)
		}
		// Both answer 409 when the ids are not the living items of the project in use.
		order := `[` + itoa(b.ID) + `,` + itoa(a.ID) + `]`
		call(c.session, "PUT", "/api/backlog/order", `{"itemIds":`+order+`}`, 200, nil)
		call(c.session, "PUT", "/api/items/order", `{"columns":[{"columnId":`+column+`,"itemIds":`+order+`}]}`, 200, nil)
		var got Item
		call(c.session, "GET", "/api/items/by-number/"+itoa(a.Number), "", 200, &got)
		if got.ID != a.ID {
			t.Errorf("%s: by-number gave item %d, want %d", c.who, got.ID, a.ID)
		}

		var board Board
		var meta BoardMeta
		var backlog struct{ Items []Item }
		call(c.session, "GET", "/api/board", "", 200, &board)
		call(c.session, "GET", "/api/board/meta", "", 200, &meta)
		call(c.session, "GET", "/api/backlog", "", 200, &backlog)
		if board.Settings.ActiveProjectID != c.project || meta.Settings.ActiveProjectID != c.project {
			t.Errorf("%s: active = %d (board), %d (meta), want %d", c.who, board.Settings.ActiveProjectID, meta.Settings.ActiveProjectID, c.project)
		}
		// Going back to pack answers the items of the project in use.
		var packed struct {
			Settings BoardSettings
			Items    []Item
		}
		call(c.session, "PATCH", "/api/board/settings", `{"cardLayout":"free"}`, 200, nil)
		call(c.session, "PATCH", "/api/board/settings", `{"cardLayout":"pack"}`, 200, &packed)
		if packed.Settings.ActiveProjectID != c.project {
			t.Errorf("%s: PATCH cardLayout answered active %d, want %d", c.who, packed.Settings.ActiveProjectID, c.project)
		}
		for name, items := range map[string][]Item{"board": board.Items, "backlog": backlog.Items, "pack": packed.Items} {
			if len(items) != 2 || items[0].ProjectID != c.project {
				t.Errorf("%s: %s = %+v, want the 2 items of project %d", c.who, name, items, c.project)
			}
		}
	}
}

func TestActiveProjectFallsBackToTheSharedValueMySQL(t *testing.T) {
	db := mysqlTestDB(t, "")
	r := MySQLRepository{DB: db}
	create := func(name string) int64 {
		t.Helper()
		p, err := r.CreateProject(context.Background(), name)
		if err != nil {
			t.Fatal(err)
		}
		return p.ID
	}
	shared, own := create("shared"), create("own")
	ctx := withUser(t.Context(), joinProjects(t, r, apiKeyTestUser(t, r, "user", RoleMember), 1, shared, own))
	want := func(when string, id int64) {
		t.Helper()
		if got, err := r.ActiveProjectID(ctx); err != nil || got != id {
			t.Errorf("%s: active = %d, %v, want %d", when, got, err, id)
		}
	}
	if _, _, err := r.PatchBoardSettings(context.Background(), BoardSettingsPatch{ActiveProjectID: &shared}); err != nil {
		t.Fatal(err)
	}
	want("never chose", shared)
	if _, _, err := r.PatchBoardSettings(ctx, BoardSettingsPatch{ActiveProjectID: &own}); err != nil {
		t.Fatal(err)
	}
	want("chose", own)
	if raw := settingValue(t, db, settingKeyActiveProjectID); raw != itoa(shared) {
		t.Errorf("shared value = %s, want %d: a user's choice must not move it", raw, shared)
	}
	if err := r.DeleteProject(ctx, own); err != nil {
		t.Fatal(err)
	}
	want("chosen project deleted", shared)
	if err := r.DeleteProject(ctx, shared); err != nil {
		t.Fatal(err)
	}
	want("shared project deleted too", 1)
}

func TestInitializeUserActiveProjectsMySQL(t *testing.T) {
	db := mysqlTestDB(t, "")
	want := tableShape(t, db, "user_active_projects")
	mustExec(t, db, `DROP TABLE user_active_projects`)
	for range 2 {
		if err := (MySQLRepository{DB: db}).InitializeUserActiveProjects(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if got := tableShape(t, db, "user_active_projects"); got != want {
		t.Errorf("got\n%s\nwant (001_schema.sql)\n%s", got, want)
	}
}

// Saving the choice locks its project row, and repacking the cards locks the projects of the cards.
// Another transaction that locks the projects in id order must not deadlock with the two together.
func TestSwitchWithRepackLocksProjectsInOrderMySQL(t *testing.T) {
	db := mysqlTestDB(t, "")
	r := MySQLRepository{DB: db}
	chosen, err := r.CreateProject(t.Context(), "chosen")
	if err != nil {
		t.Fatal(err)
	}
	ctx := withUser(t.Context(), joinProjects(t, r, apiKeyTestUser(t, r, "switcher", RoleMember), 1, chosen.ID))
	free, pack := CardLayoutFree, CardLayoutPack
	if _, _, err = r.PatchBoardSettings(ctx, BoardSettingsPatch{CardLayout: &free}); err != nil {
		t.Fatal(err)
	}
	// Make the repack rewrite the sample cards of project 1.
	if _, err = db.Exec(`UPDATE items SET position=position+7 WHERE project_id=1`); err != nil {
		t.Fatal(err)
	}
	other, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer other.Rollback()
	lock := func(id int64) {
		t.Helper()
		if err := other.QueryRow(`SELECT id FROM projects WHERE id=? FOR UPDATE`, id).Scan(new(int64)); err != nil {
			t.Fatalf("lock project %d: %v", id, err)
		}
	}
	lock(1)
	base := rowLockWaits(t, db)
	done := make(chan error, 1)
	go func() {
		_, _, err := r.PatchBoardSettings(ctx, BoardSettingsPatch{CardLayout: &pack, ActiveProjectID: &chosen.ID})
		done <- err
	}()
	waitForRowLockWait(t, db, base, done, "switch with repack", func() { other.Rollback() })
	lock(chosen.ID)
	if err = other.Commit(); err != nil {
		t.Fatal(err)
	}
	if err = <-done; err != nil {
		t.Fatalf("switch with repack: %v", err)
	}
}

func TestSwitchingAgainReplacesTheChoiceMySQL(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	second, err := r.CreateProject(t.Context(), "second")
	if err != nil {
		t.Fatal(err)
	}
	ctx := withUser(t.Context(), joinProjects(t, r, apiKeyTestUser(t, r, "switcher", RoleMember), 1, second.ID))
	for _, id := range []int64{second.ID, 1, second.ID} {
		if _, _, err := r.PatchBoardSettings(ctx, BoardSettingsPatch{ActiveProjectID: &id}); err != nil {
			t.Fatal(err)
		}
		if got, err := r.ActiveProjectID(ctx); err != nil || got != id {
			t.Fatalf("active = %d, want %d (err=%v)", got, id, err)
		}
	}
}
