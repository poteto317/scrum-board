package kanban

import (
	"sync"
	"testing"
)

func reserveAIDaily(t *testing.T, r Repository, user int64, kind AIDailyKind, day string, limit int) bool {
	t.Helper()
	ok, err := r.ReserveAIDailyUse(t.Context(), user, kind, day, limit)
	if err != nil {
		t.Fatalf("reserve %d %s %s: %v", user, kind, day, err)
	}
	return ok
}

func aiDailyUses(t *testing.T, r Repository, user int64, day string) map[AIDailyKind]int {
	t.Helper()
	uses, err := r.AIDailyUses(t.Context(), user, day)
	if err != nil {
		t.Fatal(err)
	}
	return uses
}

// checkAIDailyUsage is what both the MySQL repository and the in-memory one of the tests must do.
func checkAIDailyUsage(t *testing.T, r Repository, alice, bob int64) {
	const day, next = "2026-12-24", "2026-12-25"
	for i := range 3 {
		if !reserveAIDaily(t, r, alice, AIDailyChat, day, 3) {
			t.Fatalf("use %d refused", i+1)
		}
	}
	if reserveAIDaily(t, r, alice, AIDailyChat, day, 3) {
		t.Fatal("fourth use allowed")
	}
	if !reserveAIDaily(t, r, alice, AIDailyFormat, day, 3) || !reserveAIDaily(t, r, bob, AIDailyChat, day, 3) {
		t.Fatal("another kind or user is refused")
	}
	if uses := aiDailyUses(t, r, alice, day); uses[AIDailyChat] != 3 || uses[AIDailyFormat] != 1 {
		t.Fatalf("uses: %v", uses)
	}
	if uses := aiDailyUses(t, r, alice, next); len(uses) != 0 {
		t.Fatalf("the day before counts: %v", uses)
	}

	release := func(user int64, kind AIDailyKind, day string, want int) {
		t.Helper()
		if err := r.ReleaseAIDailyUse(t.Context(), user, kind, day); err != nil {
			t.Fatal(err)
		}
		if got := aiDailyUses(t, r, user, "2026-12-24")[kind]; got != want {
			t.Fatalf("after release: %d, want %d", got, want)
		}
	}
	release(alice, AIDailyChat, next, 3) // reserved on another day
	release(alice, AIDailyChat, day, 2)
	release(alice, AIDailyFormat, day, 0)
	release(alice, AIDailyFormat, day, 0) // never below zero
	release(bob, AIDailyFormat, day, 0)   // no row

	// A new day starts from one, and a clock that is behind adds to it instead of going back.
	if !reserveAIDaily(t, r, alice, AIDailyChat, next, 2) || !reserveAIDaily(t, r, alice, AIDailyChat, day, 2) {
		t.Fatal("new day refused")
	}
	if reserveAIDaily(t, r, alice, AIDailyChat, day, 2) || reserveAIDaily(t, r, alice, AIDailyChat, next, 2) {
		t.Fatal("over the limit of the new day")
	}
	if got := aiDailyUses(t, r, alice, next)[AIDailyChat]; got != 2 {
		t.Fatalf("new day: %d", got)
	}
}

func TestAIDailyUsageMemory(t *testing.T) { checkAIDailyUsage(t, fresh(), 101, 102) }

func TestAIDailyUsageMySQL(t *testing.T) {
	db := mysqlTestDB(t, "")
	r := MySQLRepository{DB: db}
	alice, bob := apiKeyTestUser(t, r, "alice", RoleMember), apiKeyTestUser(t, r, "bob", RoleMember)
	checkAIDailyUsage(t, r, alice.ID, bob.ID)

	mustExec(t, db, `DELETE FROM users WHERE id = ?`, alice.ID)
	var left int
	if err := db.QueryRow(`SELECT COUNT(*) FROM user_ai_daily_usage WHERE user_id = ?`, alice.ID).Scan(&left); err != nil || left != 0 {
		t.Fatalf("rows of a deleted user: %d %v", left, err)
	}
}

func TestAIDailyUsageConcurrentMySQL(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	user := apiKeyTestUser(t, r, "alice", RoleMember)
	const limit = 20
	var wg sync.WaitGroup
	var mu sync.Mutex
	allowed := 0
	start := make(chan struct{})
	for range limit + 10 {
		wg.Go(func() {
			<-start
			ok, err := r.ReserveAIDailyUse(t.Context(), user.ID, AIDailyChat, "2026-12-24", limit)
			if err != nil {
				t.Error(err)
			}
			if ok {
				mu.Lock()
				allowed++
				mu.Unlock()
			}
		})
	}
	close(start)
	wg.Wait()
	if allowed != limit {
		t.Fatalf("allowed %d, want %d", allowed, limit)
	}
}

func TestInitializeUserAIDailyUsageMySQL(t *testing.T) {
	db := mysqlTestDB(t, "")
	want := tableShape(t, db, "user_ai_daily_usage")
	mustExec(t, db, `DROP TABLE user_ai_daily_usage`)
	for range 2 {
		if err := (MySQLRepository{DB: db}).InitializeUserAIDailyUsage(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if got := tableShape(t, db, "user_ai_daily_usage"); got != want {
		t.Errorf("got\n%s\nwant (001_schema.sql)\n%s", got, want)
	}
}
