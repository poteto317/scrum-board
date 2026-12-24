package kanban

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
)

func TestOAuthAccountMemory(t *testing.T) {
	m := &memoryRepo{users: []User{{ID: 1}, {ID: 2}}}
	checkOAuthAccounts(t, m, 1, 2, func(id int64) { m.users[id-1].Disabled = true })
}

func TestOAuthAccountMySQL(t *testing.T) {
	db := mysqlTestDB(t, "")
	r := MySQLRepository{DB: db}
	mustInit(t, r)
	// A database from before this table gets it at startup, in the shape of 001_schema.sql.
	want := tableShape(t, db, "user_oauth_accounts")
	mustExec(t, db, `DROP TABLE user_oauth_accounts`)
	for range 2 {
		if err := r.InitializeUsers(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if got := tableShape(t, db, "user_oauth_accounts"); got != want {
		t.Fatal(got, want)
	}
	a := apiKeyTestUser(t, r, "oauth-a", RoleMember)
	b := apiKeyTestUser(t, r, "oauth-b", RoleMember)
	checkOAuthAccounts(t, r, a.ID, b.ID, func(id int64) { mustExec(t, db, "UPDATE users SET disabled=1 WHERE id=?", id) })
}

func TestOAuthAccountsDDLMatchesSchemaSQL(t *testing.T) {
	schema, err := os.ReadFile("../../../database/init/001_schema.sql")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(squashSQL(string(schema)), squashSQL(oauthAccountsDDL)) {
		t.Fatal("database/init/001_schema.sql must contain the same user_oauth_accounts DDL as oauthAccountsDDL")
	}
}

// oneOf runs both at the same time: exactly one must succeed, the other must conflict.
func oneOf(t *testing.T, first, second func() error) {
	t.Helper()
	start, results := make(chan struct{}), make(chan error, 2)
	for _, run := range []func() error{first, second} {
		go func() {
			<-start
			results <- run()
		}()
	}
	close(start)
	x, y := <-results, <-results
	if x != nil {
		x, y = y, x
	}
	if x != nil || !errors.Is(y, errOAuthLinkConflict) {
		t.Fatal(x, y)
	}
}

func checkOAuthAccounts(t *testing.T, r Repository, a, b int64, disable func(int64)) {
	t.Helper()
	ctx := context.Background()
	link := func(provider string, id int64, subject string) error { return r.LinkOAuth(ctx, provider, id, subject) }
	owner := func(provider, subject string) int64 {
		t.Helper()
		u, err := r.UserByOAuthSubject(ctx, provider, subject)
		if err != nil && !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
		return u.ID // 0 when nobody is linked
	}
	if linked, err := r.OAuthLinked(ctx, "apple", a); err != nil || linked {
		t.Fatal(linked, err)
	}
	if owner("apple", "001.Abc") != 0 {
		t.Fatal("linked before linking")
	}
	for _, err := range []error{
		link("apple", -1, "001.Abc"), link("apple", a, ""), link("apple", a, strings.Repeat("s", 256)),
	} {
		if !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
	}

	// Two people and one account, then one person and two accounts.
	oneOf(t, func() error { return link("apple", a, "001.Abc") }, func() error { return link("apple", b, "001.Abc") })
	first := owner("apple", "001.Abc")
	other := a + b - first
	if first != a && first != b {
		t.Fatal(first)
	}
	long := strings.Repeat("s", 255)
	oneOf(t, func() error { return link("apple", other, long) }, func() error { return link("apple", other, "001.abc") })
	if owner("apple", long)+owner("apple", "001.abc") != other || owner("apple", "001.Abc") != first {
		t.Fatal("subjects are case sensitive")
	}
	if err := link("apple", first, "third"); !errors.Is(err, errOAuthLinkConflict) {
		t.Fatal(err)
	}

	// Providers do not see each other.
	if linked, err := r.OAuthLinked(ctx, "x", first); err != nil || linked || owner("x", "001.Abc") != 0 {
		t.Fatal(linked, err)
	}
	if err := link("x", other, "001.Abc"); err != nil {
		t.Fatal(err)
	}
	if owner("x", "001.Abc") != other || owner("apple", "001.Abc") != first {
		t.Fatal("providers mixed up")
	}

	disable(first)
	if owner("apple", "001.Abc") != 0 {
		t.Fatal("a disabled user can log in")
	}
	if _, err := r.OAuthLinked(ctx, "apple", first); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if err := link("x", other, "again"); !errors.Is(err, errOAuthLinkConflict) {
		t.Fatal(err)
	}
	if err := link("x", first, "new"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
}
