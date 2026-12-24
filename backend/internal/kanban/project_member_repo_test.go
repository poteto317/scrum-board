package kanban

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"
)

// joinProjects makes u a member of the projects and returns u the way a request would load it.
func joinProjects(t *testing.T, r MySQLRepository, u User, projects ...int64) User {
	t.Helper()
	for _, id := range projects {
		if _, err := r.AddProjectMember(t.Context(), id, u.ID); err != nil {
			t.Fatal(err)
		}
	}
	u, err := r.withMemberProjects(t.Context(), u)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func userIDs(users []User) (ids []int64) {
	for _, u := range users {
		ids = append(ids, u.ID)
	}
	return ids
}

func TestProjectMemberRepositoryMySQL(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	ctx := t.Context()
	creator, other, alone := apiKeyTestUser(t, r, "creator", RoleMember), apiKeyTestUser(t, r, "other", RoleMember), apiKeyTestUser(t, r, "alone", RoleMember)
	p, err := r.CreateProject(withUser(ctx, creator), "shared")
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []bool{true, false} {
		if added, err := r.AddProjectMember(ctx, p.ID, other.ID); err != nil || added != want {
			t.Errorf("AddProjectMember %d = %v, %v, want %v", i+1, added, err, want)
		}
	}
	for name, ids := range map[string][2]int64{"project": {9999, other.ID}, "user": {p.ID, 9999}} {
		if added, err := r.AddProjectMember(ctx, ids[0], ids[1]); added || !errors.Is(err, ErrNotFound) {
			t.Errorf("unknown %s = %v, %v, want ErrNotFound", name, added, err)
		}
	}
	if users, err := r.ListProjectMembers(ctx, p.ID); err != nil || !slices.Equal(userIDs(users), []int64{creator.ID, other.ID}) {
		t.Errorf("members = %v, %v, want %d and %d", userIDs(users), err, creator.ID, other.ID)
	}
	if users, err := r.ListCoMembers(ctx, other.ID); err != nil || !slices.Equal(userIDs(users), []int64{creator.ID}) {
		t.Errorf("co-members = %v, %v, want %d", userIDs(users), err, creator.ID)
	}
	if users, err := r.ListCoMembers(ctx, alone.ID); err != nil || len(users) != 0 {
		t.Errorf("co-members of someone without a project = %v, %v, want none", userIDs(users), err)
	}
	for i, want := range []error{nil, ErrNotFound} {
		if err := r.RemoveProjectMember(ctx, p.ID, other.ID); !errors.Is(err, want) {
			t.Errorf("RemoveProjectMember %d = %v, want %v", i+1, err, want)
		}
	}
}

// The handler refuses these first; the repository must do so on its own for any other caller.
func TestProjectRepositoryRefusesOtherProjectsMySQL(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	p, err := r.CreateProject(t.Context(), "closed")
	if err != nil {
		t.Fatal(err)
	}
	name := "renamed"
	for _, tt := range []struct {
		what string
		call func(context.Context) error
	}{
		{"GetProjectDrawMyMapEmbedURL", func(ctx context.Context) error {
			_, err := r.GetProjectDrawMyMapEmbedURL(ctx, p.ID)
			return err
		}},
		{"PatchProject", func(ctx context.Context) error {
			_, err := r.PatchProject(ctx, p.ID, ProjectPatch{Name: &name})
			return err
		}},
		{"DeleteProject", func(ctx context.Context) error { return r.DeleteProject(ctx, p.ID) }},
	} {
		if err := tt.call(withProjectAccess(t.Context(), someProjects(nil))); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s = %v, want ErrNotFound", tt.what, err)
		}
	}
	if got, err := r.GetProject(t.Context(), p.ID); err != nil || got.Name != "closed" {
		t.Errorf("project = %+v, %v, want it unchanged", got, err)
	}
}

// A member may be added while the project is being deleted: one of them wins, without a deadlock.
func TestAddProjectMemberDuringDeleteMySQL(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	mustInit(t, r)
	ctx := t.Context()
	u := apiKeyTestUser(t, r, "u", RoleMember)
	for range 20 {
		p, err := r.CreateProject(ctx, "short-lived")
		if err != nil {
			t.Fatal(err)
		}
		var addErr, deleteErr error
		var wg sync.WaitGroup
		wg.Go(func() { _, addErr = r.AddProjectMember(ctx, p.ID, u.ID) })
		wg.Go(func() { deleteErr = r.DeleteProject(ctx, p.ID) })
		wg.Wait()
		if deleteErr != nil || addErr != nil && !errors.Is(addErr, ErrNotFound) {
			t.Fatalf("delete = %v, add = %v; want nil, and nil or ErrNotFound", deleteErr, addErr)
		}
	}
	if n := scalar[int](t, r.DB, `SELECT COUNT(*) FROM project_members WHERE user_id=?`, u.ID); n != 0 {
		t.Errorf("%d memberships outlived their project", n)
	}
}

func TestProjectAPIKeyStopsWithTheMembershipMySQL(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	mustInit(t, r)
	ctx := t.Context()
	creator, member := apiKeyTestUser(t, r, "creator", RoleMember), apiKeyTestUser(t, r, "member", RoleMember)
	p, err := r.CreateProject(withUser(ctx, creator), "shared")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.AddProjectMember(ctx, p.ID, member.ID); err != nil {
		t.Fatal(err)
	}
	key, err := r.CreateProjectAPIKey(ctx, member.ID, p.ID, "k")
	if err != nil {
		t.Fatal(err)
	}
	session, err := r.CreateSession(ctx, creator.ID, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	h := NewHandler(r)
	board := func() int {
		req := httptest.NewRequest(http.MethodGet, "/api/board", nil)
		req.Header.Set("Authorization", "Bearer "+key.APIKey)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w.Code
	}
	if code := board(); code != 200 {
		t.Fatalf("as a member = %d, want 200", code)
	}
	if w := requestWithCookie(h, "DELETE", "/api/projects/"+itoa(p.ID)+"/members/"+itoa(member.ID), "", session.ID); w.Code != 204 {
		t.Fatalf("remove = %d %s", w.Code, w.Body)
	}
	if code := board(); code != http.StatusUnauthorized {
		t.Errorf("after leaving = %d, want 401", code)
	}
}

func TestReorderProjectsKeepsTheOthersInPlaceMySQL(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	u := apiKeyTestUser(t, r, "u", RoleMember)
	mine := withUser(t.Context(), u)
	var ids []int64
	for i, isMine := range []bool{true, false, true} {
		ctx := t.Context()
		if isMine {
			ctx = mine
		}
		p, err := r.CreateProject(ctx, "p"+itoa(int64(i)))
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, p.ID)
	}
	ctx := withProjectAccess(mine, someProjects([]int64{ids[0], ids[2]}))
	got, err := r.ReorderProjects(ctx, []int64{ids[2], ids[0]})
	if err != nil || len(got) != 2 || got[0].ID != ids[2] || got[1].ID != ids[0] {
		t.Fatalf("ReorderProjects = %+v, %v", got, err)
	}
	all, err := listAllProjects(t.Context(), r.DB)
	if err != nil {
		t.Fatal(err)
	}
	var order []int64
	for _, p := range all {
		order = append(order, p.ID)
	}
	if want := []int64{1, ids[2], ids[1], ids[0]}; !slices.Equal(order, want) {
		t.Errorf("order of all projects = %v, want %v", order, want)
	}
	if _, err := r.ReorderProjects(ctx, ids); !errors.Is(err, ErrProjectMismatch) {
		t.Errorf("naming a project of someone else = %v, want ErrProjectMismatch", err)
	}
}
