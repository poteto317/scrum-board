package kanban

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
)

func TestGitHubAccountMemory(t *testing.T) {
	m := &memoryRepo{users: []User{{ID: 1}, {ID: 2}}}
	checkGitHubAccount(t, m, 1, 2, func(id int64) { m.users[id-1].Disabled = true })
}

func TestGitHubAccountMySQL(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	mustInit(t, r)
	mustInit(t, r)
	a := apiKeyTestUser(t, r, "github-a", RoleMember)
	b := apiKeyTestUser(t, r, "github-b", RoleMember)
	checkGitHubAccount(t, r, a.ID, b.ID, func(id int64) {
		if _, err := r.DB.Exec("UPDATE users SET disabled=1 WHERE id=?", id); err != nil {
			t.Fatal(err)
		}
	})
}

func TestGitHubAccountsDDLMatchesSchemaSQL(t *testing.T) {
	schema, err := os.ReadFile("../../../database/init/001_schema.sql")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(squashSQL(string(schema)), squashSQL(githubAccountsDDL)) {
		t.Fatal("database/init/001_schema.sql must contain the same user_github_accounts DDL as githubAccountsDDL")
	}
}

func checkGitHubAccount(t *testing.T, r Repository, a, b int64, disable func(int64)) {
	t.Helper()
	ctx := context.Background()
	if linked, err := r.GitHubLinked(ctx, a); err != nil || linked {
		t.Fatal(linked, err)
	}
	if _, err := r.UserByGitHubID(ctx, 42); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if err := r.LinkGitHub(ctx, -1, 42); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if err := r.LinkGitHub(ctx, a, 0); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	results := make(chan error, 2)
	for _, id := range []int64{a, b} {
		go func(id int64) { results <- r.LinkGitHub(ctx, id, 42) }(id)
	}
	first, second := <-results, <-results
	if first != nil {
		first, second = second, first
	}
	if first != nil || !errors.Is(second, ErrGitHubLinkConflict) {
		t.Fatal(first, second)
	}
	u, err := r.UserByGitHubID(ctx, 42)
	if err != nil || (u.ID != a && u.ID != b) {
		t.Fatal(u.ID, err)
	}
	if linked, err := r.GitHubLinked(ctx, u.ID); err != nil || !linked {
		t.Fatal(linked, err)
	}
	if err := r.LinkGitHub(ctx, u.ID, 43); !errors.Is(err, ErrGitHubLinkConflict) {
		t.Fatal(err)
	}
	disable(u.ID)
	if _, err := r.UserByGitHubID(ctx, 42); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if _, err := r.GitHubLinked(ctx, u.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	other := a + b - u.ID
	if err := r.LinkGitHub(ctx, other, 42); !errors.Is(err, ErrGitHubLinkConflict) {
		t.Fatal(err)
	}
	disable(other)
	if err := r.LinkGitHub(ctx, other, 44); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
}
