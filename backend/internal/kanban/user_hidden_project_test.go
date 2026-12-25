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
	m.memberIDs() // from now on a new project has only its creator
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
	if err := r.DeleteProject(ctx, p.ID); err != nil {
		t.Fatal(err)
	}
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
