package kanban

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

// memberFixture has project 1 (no creator, admin only) and project 2, created by user 2 and shared
// with user 3. User 4 is in no project. The sessions are by user id.
func memberFixture(t *testing.T, opts ...Option) (*memoryRepo, http.Handler, map[int64]string) {
	t.Helper()
	m := fresh()
	sessions := map[int64]string{1: HandlerTestSessionID}
	now := time.Now().UTC()
	for id, name := range map[int64]string{2: "creator", 3: "member", 4: "stranger"} {
		sessions[id] = name + "-session"
		m.putSession(Session{ID: sessions[id], UserID: id, ExpiresAt: now.Add(time.Hour)})
	}
	for id, name := range []string{2: "creator", 3: "member", 4: "stranger"} {
		if name != "" {
			m.users = append(m.users, User{ID: int64(id), LoginName: name, DisplayName: strings.ToUpper(name), Role: RoleMember, PasswordChangedAt: now})
		}
	}
	creator := int64(2)
	m.projects = append(m.projects, Project{ID: 2, Name: "shared", Position: 1, CreatedByUserID: &creator})
	m.nextProject = 3
	m.members = map[int64][]int64{2: {2}, 3: {2}}
	return m, NewHandler(m, opts...), sessions
}

func TestProjectMembersAPI(t *testing.T) {
	t.Parallel()
	const members = "/api/projects/2/members"
	const both = `{"members":[{"id":2,"loginName":"creator","displayName":"CREATOR","isCreator":true},{"id":3,"loginName":"member","displayName":"MEMBER","isCreator":false}]}`
	for _, tc := range []struct {
		name         string
		as           int64
		method, path string
		body         string
		want         int
		wantBody     string // when not empty
	}{
		{"creator lists", 2, "GET", members, "", 200, both},
		{"member lists", 3, "GET", members, "", 200, both},
		{"admin lists", 1, "GET", members, "", 200, both},
		{"stranger lists", 4, "GET", members, "", 404, ""},
		{"creator adds", 2, "POST", members, `{"loginName":"stranger"}`, 403, `{"message":"参加者の追加は、招待に変わりました。画面を再読み込みしてください。"}`},
		{"admin adds", 1, "POST", members, `{"loginName":" stranger "}`, 201, `{"id":4,"loginName":"stranger","displayName":"STRANGER","isCreator":false}`},
		{"already a member", 1, "POST", members, `{"loginName":"member"}`, 200, ""},
		{"unknown login name", 1, "POST", members, `{"loginName":"nobody"}`, 404, ""},
		{"no login name", 1, "POST", members, `{"loginName":" "}`, 400, ""},
		{"member adds", 3, "POST", members, `{"loginName":"stranger"}`, 403, ""},
		{"stranger adds themself", 4, "POST", members, `{"loginName":"stranger"}`, 404, ""},
		{"creator removes", 2, "DELETE", members + "/3", "", 204, ""},
		{"admin removes", 1, "DELETE", members + "/3", "", 204, ""},
		{"member leaves", 3, "DELETE", members + "/3", "", 204, ""},
		{"member removes the creator", 3, "DELETE", members + "/2", "", 403, ""},
		{"creator leaves", 2, "DELETE", members + "/2", "", 400, ""},
		{"admin removes the creator", 1, "DELETE", members + "/2", "", 400, ""},
		{"not a member", 2, "DELETE", members + "/4", "", 404, ""},
		{"stranger leaves", 4, "DELETE", members + "/4", "", 404, ""},
		{"member deletes the project", 3, "DELETE", "/api/projects/2", "", 403, ""},
		{"stranger deletes the project", 4, "DELETE", "/api/projects/2", "", 404, ""},
		{"creator deletes the project", 2, "DELETE", "/api/projects/2", "", 204, ""},
		{"admin deletes the project", 1, "DELETE", "/api/projects/2", "", 204, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			m, h, sessions := memberFixture(t)
			before := fmt.Sprint(m.members)
			res := requestWithCookie(h, tc.method, tc.path, tc.body, sessions[tc.as])
			if res.Code != tc.want || tc.wantBody != "" && strings.TrimSpace(res.Body.String()) != tc.wantBody {
				t.Fatalf("= %d %s, want %d %s", res.Code, res.Body, tc.want, tc.wantBody)
			}
			changed := fmt.Sprint(m.members) != before || len(m.projects) != 2
			if want := tc.method != "GET" && (tc.want == 201 || tc.want == 204); changed != want {
				t.Errorf("changed = %v, want %v: members %s -> %v", changed, want, before, m.members)
			}
		})
	}
}

func TestProjectMemberChangesAreAudited(t *testing.T) { // not parallel: it replaces the default logger
	_, h, sessions := memberFixture(t)
	log := withAuditLog(t)
	const members = "/api/projects/2/members"
	for _, body := range []string{`{"loginName":"stranger"}`, `{"loginName":"stranger"}`, `{"loginName":"nobody"}`} {
		requestWithCookie(h, "POST", members, body, sessions[1])
	}
	requestWithCookie(h, "DELETE", members+"/3", "", sessions[2])
	requestWithCookie(h, "DELETE", members+"/3", "", sessions[2])
	for _, event := range []string{"project.member.add", "project.member.remove"} {
		if n := countAuditEvent(log.String(), event, "success"); n != 1 {
			t.Errorf("%s logged %d times, want once: %s", event, n, log)
		}
	}
	for _, attr := range []string{`"actor_user_id":1`, `"actor_user_id":2`, `"project_id":2`, `"target_user_id":4`, `"target_user_id":3`} {
		if !strings.Contains(log.String(), attr) {
			t.Errorf("no %s in %s", attr, log)
		}
	}
}

// A user without any project gets empty lists, and cannot create anything.
func TestNoProjectAtAll(t *testing.T) {
	t.Parallel()
	_, h, sessions := memberFixture(t)
	for _, tc := range []struct {
		method, path, body string
		want               int
	}{
		{"GET", "/api/board", "", 200},
		{"GET", "/api/backlog", "", 200},
		{"GET", "/api/archive", "", 200},
		{"GET", "/api/trash", "", 200},
		{"GET", "/api/items/by-number/1", "", 404},
		{"POST", "/api/items", `{"title":"x","columnId":1}`, 400},
	} {
		if res := requestWithCookie(h, tc.method, tc.path, tc.body, sessions[4]); res.Code != tc.want {
			t.Errorf("%s %s = %d %s, want %d", tc.method, tc.path, res.Code, res.Body, tc.want)
		}
	}
}

// The project someone works in follows the projects they still have.
func TestActiveProjectAfterLeaving(t *testing.T) {
	t.Parallel()
	m, h, sessions := memberFixture(t)
	m.members[3] = []int64{1, 2}
	active := func() string {
		var body struct {
			Settings struct{ ActiveProjectID int64 }
		}
		res := requestWithCookie(h, "GET", "/api/board/meta", "", sessions[3])
		if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		return fmt.Sprint(body.Settings.ActiveProjectID)
	}
	requestWithCookie(h, "PATCH", "/api/board/settings", `{"activeProjectId":2}`, sessions[3])
	got := active()
	for _, project := range []string{"2", "1"} {
		if res := requestWithCookie(h, "DELETE", "/api/projects/"+project+"/members/3", "", sessions[1]); res.Code != 204 {
			t.Fatalf("removing from %s = %d %s", project, res.Code, res.Body)
		}
		got += " " + active()
	}
	if got != "2 1 0" {
		t.Errorf("active projects = %q, want \"2 1 0\"", got)
	}
}

func TestProjectCanManage(t *testing.T) {
	t.Parallel()
	_, h, sessions := memberFixture(t)
	for user, want := range map[int64]map[int64]bool{1: {1: true, 2: true}, 2: {2: true}, 3: {2: false}, 4: {}} {
		var body struct{ Projects []Project }
		res := requestWithCookie(h, "GET", "/api/projects", "", sessions[user])
		if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		got := map[int64]bool{}
		for _, p := range body.Projects {
			got[p.ID] = p.CanManage
		}
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("user %d: canManage by project = %v, want %v", user, got, want)
		}
	}
	res := requestWithCookie(h, "POST", "/api/projects", `{"name":"mine"}`, sessions[4])
	if res.Code != 201 || !strings.Contains(res.Body.String(), `"canManage":true`) {
		t.Errorf("creating a project = %d %s, want canManage", res.Code, res.Body)
	}
}

// Tries that add nobody count too, and adding and inviting count together.
func TestAddProjectMemberIsLimited(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	m, h, sessions := memberFixture(t, WithClock(func() time.Time { return now }))
	m.putSession(Session{ID: sessions[1], UserID: 1, ExpiresAt: now.Add(24 * time.Hour)})
	m.putSession(Session{ID: sessions[2], UserID: 2, ExpiresAt: now.Add(24 * time.Hour)})
	request := func(user int64, route string) int {
		return requestWithCookie(h, "POST", "/api/projects/2/"+route, `{"loginName":"nobody"}`, sessions[user]).Code
	}
	add := func(user int64) int { return request(user, "members") }
	invite := func(user int64) int { return request(user, "invitations") }
	if code := invite(1); code != 201 {
		t.Fatalf("inviting = %d, want 201", code)
	}
	for i := range memberAddsPerHour - 1 {
		if code := add(1); code != 404 {
			t.Fatalf("try %d = %d, want 404", i+1, code)
		}
	}
	for _, code := range []int{add(1), invite(1)} {
		if code != http.StatusTooManyRequests {
			t.Errorf("one more = %d, want 429", code)
		}
	}
	if code := invite(2); code != 200 {
		t.Errorf("someone else = %d, want 200", code)
	}
	now = now.Add(time.Hour + time.Second)
	if code := add(1); code != 404 {
		t.Errorf("an hour later = %d, want 404", code)
	}
}

func TestUsersListShowsOnlyCoMembers(t *testing.T) {
	t.Parallel()
	_, h, sessions := memberFixture(t)
	for user, want := range map[int64]string{
		1: "admin:admin creator:member member:member stranger:member",
		2: "creator:member member:",
		4: "stranger:member",
	} {
		var users []UserPublic
		res := requestWithCookie(h, "GET", "/api/users", "", sessions[user])
		if err := json.Unmarshal(res.Body.Bytes(), &users); err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, u := range users {
			got = append(got, u.LoginName+":"+u.Role)
		}
		if strings.Join(got, " ") != want {
			t.Errorf("user %d sees %q, want %q", user, got, want)
		}
	}
}

func TestItemACLNamesOnlyVisibleUsers(t *testing.T) {
	t.Parallel()
	m, h, sessions := memberFixture(t)
	creator := int64(2)
	m.cards[1] = Item{ID: 1, Number: 1, ColumnID: 1, ProjectID: 2, ViewAccess: ViewAccessRestricted, EditAccess: EditAccessRestricted, CreatedByUserID: &creator}
	m.aclEntries[1] = ItemACL{ViewUserIDs: []int64{1}} // the admin shares no project with the creator
	patch := func(ids string) int {
		body := `{"viewAccess":"restricted","editAccess":"restricted","viewUserIds":[` + ids + `],"editUserIds":[]}`
		return requestWithCookie(h, "PATCH", "/api/items/1/acl", body, sessions[2]).Code
	}
	for ids, want := range map[string]int{"3": 200, "4": 400, "9999": 400} {
		m.aclEntries[1] = ItemACL{ViewUserIDs: []int64{1}}
		if code := patch(ids); code != want {
			t.Errorf("naming user %s = %d, want %d", ids, code, want)
		}
	}
	m.aclEntries[1] = ItemACL{ViewUserIDs: []int64{1}}
	if code := patch("1,3"); code != 200 {
		t.Errorf("leaving someone on the list = %d, want 200", code)
	}
}

func TestMergeProjectOrder(t *testing.T) {
	t.Parallel()
	existing := []Project{{ID: 5}, {ID: 2}, {ID: 9}, {ID: 4}}
	for _, tc := range []struct {
		requested, usable []int64
		want              string
	}{
		{[]int64{4, 2}, []int64{2, 4}, "[5 4 9 2] true"},
		{[]int64{9, 5, 4, 2}, []int64{2, 4, 5, 9}, "[9 5 4 2] true"},
		{nil, nil, "[5 2 9 4] true"},
		{[]int64{2}, []int64{2, 4}, "[] false"},
		{[]int64{4, 2, 5}, []int64{2, 4}, "[] false"},
	} {
		order, ok := mergeProjectOrder(existing, tc.requested, someProjects(tc.usable))
		if got := fmt.Sprint(order, ok); got != tc.want {
			t.Errorf("mergeProjectOrder(%v, usable %v) = %s, want %s", tc.requested, tc.usable, got, tc.want)
		}
	}
}
