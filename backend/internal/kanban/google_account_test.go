package kanban

import (
	"context"
	"errors"
	"testing"
)

func TestGoogleAccountMemory(t *testing.T) {
	m := &memoryRepo{users: []User{{ID: 1}, {ID: 2}}}
	checkGoogleAccount(t, m, 1, 2, func(id int64) { m.users[id-1].Disabled = true })
}

func TestGoogleAccountMySQL(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	mustInit(t, r)
	a := apiKeyTestUser(t, r, "google-a", RoleMember)
	b := apiKeyTestUser(t, r, "google-b", RoleMember)
	checkGoogleAccount(t, r, a.ID, b.ID, func(id int64) {
		if _, err := r.DB.Exec("UPDATE users SET disabled=1 WHERE id=?", id); err != nil {
			t.Fatal(err)
		}
	})
}

func checkGoogleAccount(t *testing.T, r Repository, a, b int64, disable func(int64)) {
	t.Helper()
	ctx := context.Background()
	if linked, err := r.GoogleLinked(ctx, a); err != nil || linked {
		t.Fatal(linked, err)
	}
	if _, err := r.UserByGoogleSubject(ctx, "Sub"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if err := r.LinkGoogle(ctx, -1, "Sub"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	results := make(chan error, 2)
	for _, id := range []int64{a, b} {
		go func(id int64) { results <- r.LinkGoogle(ctx, id, "Sub") }(id)
	}
	first, second := <-results, <-results
	if first != nil {
		first, second = second, first
	}
	if first != nil || !errors.Is(second, ErrGoogleLinkConflict) {
		t.Fatal(first, second)
	}
	u, err := r.UserByGoogleSubject(ctx, "Sub")
	if err != nil || (u.ID != a && u.ID != b) {
		t.Fatal(u.ID, err)
	}
	if linked, err := r.GoogleLinked(ctx, u.ID); err != nil || !linked {
		t.Fatal(linked, err)
	}
	if err := r.LinkGoogle(ctx, u.ID, "sub"); !errors.Is(err, ErrGoogleLinkConflict) {
		t.Fatal(err)
	}
	if _, err := r.UserByGoogleSubject(ctx, "sub"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	disable(u.ID)
	if _, err := r.UserByGoogleSubject(ctx, "Sub"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	other := a + b - u.ID
	if err := r.LinkGoogle(ctx, other, "Sub"); !errors.Is(err, ErrGoogleLinkConflict) {
		t.Fatal(err)
	}
	disable(other)
	if err := r.LinkGoogle(ctx, other, "new"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
}
