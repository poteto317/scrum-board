package kanban

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

// checkProjectLimitOf is what both the MySQL repository and the in-memory one of the tests must do.
func checkProjectLimitOf(t *testing.T, r Repository, member, other, admin User) {
	n := 0
	create := func(ctx context.Context) (Project, error) {
		n++
		return r.CreateProject(ctx, fmt.Sprintf("limit %d", n))
	}
	ctx := withUser(t.Context(), member)
	joined, err := create(withUser(t.Context(), other))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.AddProjectMember(t.Context(), joined.ID, member.ID); err != nil {
		t.Fatal(err)
	}
	var last Project
	for range maxProjectsPerMember {
		if last, err = create(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := create(ctx); !errors.Is(err, ErrProjectLimit) {
		t.Fatalf("one too many: %v", err)
	}
	if err := r.DeleteProject(t.Context(), last.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := create(ctx); err != nil {
		t.Fatalf("after deleting one: %v", err)
	}
	for who, ctx := range map[string]context.Context{"admin": withUser(t.Context(), admin), "nobody": t.Context()} {
		for range maxProjectsPerMember + 1 {
			if _, err := create(ctx); err != nil {
				t.Fatalf("%s: %v", who, err)
			}
		}
	}
}

func TestProjectLimitMemory(t *testing.T) {
	m := fresh()
	m.members = map[int64][]int64{}
	user := func(name, role string) User {
		u, err := m.CreateUser(t.Context(), UserCreateInput{LoginName: name, DisplayName: name, Password: "correct horse", Role: role})
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	checkProjectLimitOf(t, m, user("alice", RoleMember), user("bob", RoleMember), user("carol", RoleAdmin))
}

func TestProjectLimitMySQL(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	checkProjectLimitOf(t, r, apiKeyTestUser(t, r, "alice", RoleMember), apiKeyTestUser(t, r, "bob", RoleMember), apiKeyTestUser(t, r, "carol", RoleAdmin))
}

func TestProjectLimitConcurrentMySQL(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	ctx := withUser(t.Context(), apiKeyTestUser(t, r, "alice", RoleMember))
	for i := range maxProjectsPerMember - 1 {
		if _, err := r.CreateProject(ctx, fmt.Sprintf("before %d", i)); err != nil {
			t.Fatal(err)
		}
	}
	var wg sync.WaitGroup
	results := make([]error, 5)
	for i := range results {
		wg.Go(func() { _, results[i] = r.CreateProject(ctx, fmt.Sprintf("race %d", i)) })
	}
	wg.Wait()
	created := 0
	for _, err := range results {
		if err == nil {
			created++
		} else if !errors.Is(err, ErrProjectLimit) {
			t.Error(err)
		}
	}
	if created != 1 {
		t.Fatalf("created %d, want 1", created)
	}
}

func TestProjectLimitDoesNotWaitForTheLockMySQL(t *testing.T) {
	db := mysqlTestDB(t, "")
	r := MySQLRepository{DB: db}
	ctx := withUser(t.Context(), apiKeyTestUser(t, r, "alice", RoleMember))
	for i := range maxProjectsPerMember {
		if _, err := r.CreateProject(ctx, fmt.Sprintf("p%d", i)); err != nil {
			t.Fatal(err)
		}
	}
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := lockColumnRows(t.Context(), tx); err != nil {
		t.Fatal(err)
	}
	short, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if _, err := r.CreateProject(short, "one more"); !errors.Is(err, ErrProjectLimit) {
		t.Fatalf("got %v", err)
	}
}

func TestProjectLimitAnswer(t *testing.T) {
	m := fresh()
	m.users[0].Role = RoleMember
	h := NewHandler(m)
	for i := range maxProjectsPerMember {
		if w := request(h, "POST", "/api/projects", fmt.Sprintf(`{"name":"p%d"}`, i)); w.Code != 201 {
			t.Fatal(w.Code, w.Body)
		}
	}
	w := request(h, "POST", "/api/projects", `{"name":"one more"}`)
	if w.Code != 409 || !strings.Contains(w.Body.String(), `"code":"project_limit"`) || !strings.Contains(w.Body.String(), msgProjectLimit) {
		t.Fatal(w.Code, w.Body)
	}
}
