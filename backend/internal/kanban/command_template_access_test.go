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

// templateWorld has one shared template, "deploy", which is also the default of new items. Its item is in a
// project of a member, which everyone without admin rights joins to reach it: that alone shows no templates.
type templateWorld struct {
	limitsWorld
	h        http.Handler
	template int64
	item     Item
}

func newTemplateWorld(t *testing.T, w limitsWorld) templateWorld {
	t.Helper()
	tmpl, err := w.r.CreateCommandTemplate(t.Context(), CommandTemplateInput{Name: "deploy", Template: "deploy {{url}}"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = w.r.ReplaceCommandTemplateDefaults(t.Context(), []int64{tmpl.ID}); err != nil {
		t.Fatal(err)
	}
	host := templatePerson(t, w.r, "host", RoleMember)
	return templateWorld{w, NewHandler(w.r), tmpl.ID, w.item(t, w.project(t, host, "of a host", w.alice, w.bob))}
}

func templatePerson(t *testing.T, r Repository, name, role string) User {
	t.Helper()
	u, err := r.CreateUser(t.Context(), UserCreateInput{LoginName: name, DisplayName: name, Password: "correct horse", Role: role})
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func (w templateWorld) member(t *testing.T, name string) User {
	t.Helper()
	u := templatePerson(t, w.r, name, RoleMember)
	if _, err := w.r.AddProjectMember(t.Context(), w.item.ProjectID, u.ID); err != nil {
		t.Fatal(err)
	}
	return u
}

func (w templateWorld) session(t *testing.T, u User) string {
	t.Helper()
	s, err := w.r.CreateSession(t.Context(), u.ID, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	return s.ID
}

func (w templateWorld) sees(t *testing.T, name string, u User, want bool) {
	t.Helper()
	session := w.session(t, u)
	w.seesWith(t, name, want, func(method, path, body string) *httptest.ResponseRecorder {
		return requestWithCookie(w.h, method, path, body, session)
	})
}

func (w templateWorld) seesWith(t *testing.T, name string, want bool, send func(method, path, body string) *httptest.ResponseRecorder) {
	t.Helper()
	for path, empty := range map[string]string{
		"/api/command-templates":         `{"templates":[]}`,
		"/api/command-template-defaults": `{"templateIds":[]}`,
		itemTemplatesPath(w.item):        `{"templates":[]}`,
	} {
		got := send("GET", path, "")
		if body := strings.TrimSpace(got.Body.String()); got.Code != 200 || (body != empty) != want {
			t.Errorf("%s: %s = %d %s, sees them: %v", name, path, got.Code, body, want)
		}
	}
	code := 403
	if want {
		code = 200
	}
	if got := send("PUT", itemTemplatesPath(w.item), `{"templateIds":[`+itoa(w.template)+`]}`); got.Code != code {
		t.Errorf("%s: PUT = %d %s, want %d", name, got.Code, got.Body, code)
	}
}

func itemTemplatesPath(it Item) string {
	return fmt.Sprintf("/api/items/by-number/%d/command-templates?projectId=%d", it.Number, it.ProjectID)
}

func TestCommandTemplatesAreForAdminsAndTheirProjects(t *testing.T) {
	eachLimitsWorld(t, func(t *testing.T, limits limitsWorld) {
		w := newTemplateWorld(t, limits)
		team, both, guest, left := w.member(t, "team"), w.member(t, "both"), w.member(t, "guest"), w.member(t, "left")

		byAdmin := w.project(t, w.admin, "of an admin", team, both, left)
		w.project(t, both, "of a team member")
		w.project(t, w.alice, "of alice", guest)
		if err := w.r.RemoveProjectMember(t.Context(), byAdmin, left.ID); err != nil {
			t.Fatal(err)
		}
		idle := templatePerson(t, w.r, "idle", RoleAdmin)

		w.sees(t, "an admin without a project", idle, true)
		w.sees(t, "a member of an admin's project", team, true)
		w.sees(t, "a member of an admin's project with an own one", both, true)
		w.sees(t, "someone with only an own project", w.alice, false)
		w.sees(t, "a guest of a member's project", guest, false)
		w.sees(t, "someone taken out of an admin's project", left, false)
		w.sees(t, "someone without an own project", w.bob, false)

		role := func(u User, role string) {
			t.Helper()
			if _, err := w.r.UpdateUser(t.Context(), u.ID, UserPatch{Role: &role}, w.admin.ID); err != nil {
				t.Fatal(err)
			}
		}
		role(w.alice, RoleAdmin)
		w.sees(t, "a guest of someone who became an admin", guest, true)
		role(w.alice, RoleMember)
		w.sees(t, "a guest of someone who was an admin", guest, false)

		if err := w.r.DeleteProject(t.Context(), byAdmin); err != nil {
			t.Fatal(err)
		}
		w.sees(t, "a member of a deleted project", team, false)
	})
}

// A project without a creator is older than members, when only admins had projects.
func TestCommandTemplatesInAProjectWithoutACreator(t *testing.T) {
	eachLimitsWorld(t, func(t *testing.T, limits limitsWorld) {
		w := newTemplateWorld(t, limits)
		if _, err := w.r.AddProjectMember(t.Context(), 1, w.bob.ID); err != nil {
			t.Fatal(err)
		}
		w.sees(t, "a member of the first project", w.bob, true)
	})
}

// The person decides, not the project of the item.
func TestCommandTemplatesOfAnItem(t *testing.T) {
	eachLimitsWorld(t, func(t *testing.T, limits limitsWorld) {
		w := newTemplateWorld(t, limits)
		byAdmin := w.project(t, w.admin, "of an admin", w.bob)
		project := w.project(t, w.alice, "of alice", w.bob)
		item, err := w.createItem(t, asUser(t.Context(), w.alice), project)
		if err != nil {
			t.Fatal(err)
		}
		alice, bob := w.session(t, w.alice), w.session(t, w.bob)
		get := func(session string) string {
			t.Helper()
			got := requestWithCookie(w.h, "GET", itemTemplatesPath(item), "", session)
			if got.Code != 200 {
				t.Fatalf("%d %s", got.Code, got.Body)
			}
			return strings.TrimSpace(got.Body.String())
		}
		const none = `{"templates":[]}`
		if got := get(bob); !strings.Contains(got, "deploy {{url}}") {
			t.Errorf("a member of an admin's project gets %s", got)
		}
		if got := get(alice); got != none {
			t.Errorf("the creator of the item gets %s", got)
		}
		put := func(session, ids string) int {
			return requestWithCookie(w.h, "PUT", itemTemplatesPath(item), `{"templateIds":[`+ids+`]}`, session).Code
		}
		if code := put(alice, ""); code != 403 {
			t.Errorf("PUT of someone who does not see them: %d, want 403", code)
		}
		if got := get(bob); !strings.Contains(got, "deploy {{url}}") {
			t.Errorf("the refused PUT changed the choice: %s", got)
		}
		if code := put(bob, itoa(w.template)); code != 200 {
			t.Errorf("PUT of a member of an admin's project: %d", code)
		}

		if _, err := w.r.AddProjectMember(t.Context(), byAdmin, w.alice.ID); err != nil {
			t.Fatal(err)
		}
		if got := get(alice); !strings.Contains(got, "deploy {{url}}") {
			t.Errorf("after joining an admin's project: %s", got)
		}
	})
}

func TestCommandTemplatesWithAnAPIKey(t *testing.T) {
	eachLimitsWorld(t, func(t *testing.T, limits limitsWorld) {
		w := newTemplateWorld(t, limits)
		w.project(t, w.admin, "of an admin", w.bob)
		for _, tc := range []struct {
			u    User
			want bool
		}{{w.bob, true}, {w.alice, false}} {
			key, err := w.r.CreateAPIKey(t.Context(), tc.u.ID, "cli")
			if err != nil {
				t.Fatal(err)
			}
			w.seesWith(t, "the key of "+tc.u.LoginName, tc.want, func(method, path, body string) *httptest.ResponseRecorder {
				return requestWithAPIKey(w.h, method, path, body, key.APIKey)
			})
		}
	})
}

type brokenTemplateAccess struct{ *memoryRepo }

func (brokenTemplateAccess) UserInAdminProject(context.Context, int64) (bool, error) {
	return true, errors.New("no connection")
}

func TestCommandTemplatesStayHiddenWhenTheCheckFails(t *testing.T) {
	m := fresh()
	session := memberSession(t, m)
	it, err := m.CreateItem(t.Context(), ItemInput{ColumnID: 1, Title: "t"})
	if err != nil {
		t.Fatal(err)
	}
	m.templates = []CommandTemplate{{ID: 7, Name: "deploy", Template: "deploy"}}
	m.cardTemplateIDs[it.ID] = []int64{7}
	h := NewHandler(brokenTemplateAccess{m})
	path := fmt.Sprintf("/api/items/by-number/%d/command-templates", it.Number)
	for _, pattern := range []string{"GET /api/command-templates", "GET /api/command-template-defaults", "GET " + path, "PUT " + path} {
		method, target, _ := strings.Cut(pattern, " ")
		got := requestWithCookie(h, method, target, `{"templateIds":[]}`, session)
		if got.Code != 500 || strings.Contains(got.Body.String(), "deploy") {
			t.Errorf("%s: %d %s", pattern, got.Code, got.Body)
		}
	}
	if len(m.cardTemplateIDs[it.ID]) != 1 {
		t.Error("the choice changed")
	}
}
