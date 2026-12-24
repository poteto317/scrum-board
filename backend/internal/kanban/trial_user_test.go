package kanban

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// checkStartTrial is what both the MySQL repository and the in-memory one of the tests must do.
func checkStartTrial(t *testing.T, r Repository) {
	quota := AccountQuota{PerNetwork: 5, PerDay: 7}
	now := signUpTestNow
	names := map[string]bool{}
	expect := func(network string, now time.Time, want error) {
		t.Helper()
		u, err := r.StartTrial(t.Context(), network, quota, now)
		if !errors.Is(err, want) {
			t.Fatalf("from %s: %v, want %v", network, err, want)
		}
		if want != nil {
			return
		}
		if u.ID == 0 || u.Role != RoleMember || u.DisplayName != "お試し" || names[u.LoginName] || len(u.LoginName) != len("trial-")+16 ||
			CheckPassword(u.PasswordHash, "") || CheckPassword(u.PasswordHash, "!") {
			t.Fatalf("created %+v", u)
		}
		if u.Trial == nil || !u.Trial.StartedAt.Equal(now) || !u.Trial.EndsAt.Equal(now.Add(24*time.Hour)) {
			t.Fatalf("trial %+v", u.Trial)
		}
		names[u.LoginName] = true
	}
	for range 5 {
		expect("a", now, nil)
	}
	expect("a", now, ErrTrialNetworkLimit)
	expect("b", now, nil)
	expect("b", now, nil)
	expect("c", now, ErrTrialDailyLimit)
	expect("a", now.Add(24*time.Hour-time.Second), ErrTrialNetworkLimit)
	expect("a", now.Add(24*time.Hour), nil) // exactly 24 hours later they no longer count
}

func TestStartTrialMemory(t *testing.T) { checkStartTrial(t, fresh()) }

func TestStartTrialMySQL(t *testing.T) {
	db := mysqlTestDB(t, "")
	r := MySQLRepository{DB: db}
	checkStartTrial(t, r)
	if kept, cleared := scalar[int](t, db, `SELECT SUM(ip_bucket <> '') FROM trial_users`), scalar[int](t, db, `SELECT SUM(ip_bucket = '') FROM trial_users`); kept != 1 || cleared != 7 {
		t.Errorf("networks: %d kept, %d cleared", kept, cleared)
	}
	if _, err := r.StartTrial(t.Context(), strings.Repeat("x", 65), AccountQuota{50, 50}, signUpTestNow); err == nil {
		t.Error("a network that does not fit the column was saved")
	}
	if users, trials := scalar[int](t, db, `SELECT COUNT(*) FROM users WHERE login_name LIKE 'trial-%'`), scalar[int](t, db, `SELECT COUNT(*) FROM trial_users`); users != trials {
		t.Errorf("%d users, %d trials", users, trials)
	}
}

// together calls f n times at once and counts the calls that succeed; the others must fail with refused.
func together(t *testing.T, n int, refused error, f func(i int) error) int {
	t.Helper()
	var wg sync.WaitGroup
	var done atomic.Int64
	start := make(chan struct{})
	for i := range n {
		wg.Go(func() {
			<-start
			if err := f(i); err == nil {
				done.Add(1)
			} else if !errors.Is(err, refused) {
				t.Errorf("call %d: %v", i, err)
			}
		})
	}
	close(start)
	wg.Wait()
	return int(done.Load())
}

func TestTrialLimitsHoldForConcurrentCallsMySQL(t *testing.T) {
	db := mysqlTestDB(t, "")
	r := MySQLRepository{DB: db}
	begin := func(network func(i int) string, quota AccountQuota) func(int) error {
		return func(i int) error {
			_, err := r.StartTrial(context.Background(), network(i), quota, signUpTestNow)
			return err
		}
	}
	if n := together(t, 10, ErrTrialNetworkLimit, begin(func(int) string { return "a" }, AccountQuota{5, 100})); n != 5 {
		t.Errorf("%d trials of one network, want 5", n)
	}
	if n := together(t, 10, ErrTrialDailyLimit, begin(func(i int) string { return fmt.Sprint("n", i) }, AccountQuota{5, 9})); n != 4 {
		t.Errorf("%d more trials, want 4", n)
	}

	id := scalar[int64](t, db, `SELECT MIN(user_id) FROM trial_users`)
	mustExec(t, db, `UPDATE trial_users SET writes = 490 WHERE user_id = ?`, id)
	if n := together(t, 20, ErrTrialWriteLimit, func(int) error { return r.CountTrialWrite(context.Background(), id) }); n != 10 {
		t.Errorf("%d writes counted, want 10", n)
	}
	if n := scalar[int](t, db, `SELECT writes FROM trial_users WHERE user_id = ?`, id); n != 500 {
		t.Errorf("%d writes", n)
	}
}

func TestStartTrialBusyMySQL(t *testing.T) {
	db := mysqlTestDB(t, "")
	conn, err := db.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	release, err := acquireNamedLock(t.Context(), conn, trialLockName, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if _, err := (MySQLRepository{DB: db}).StartTrial(t.Context(), "a", AccountQuota{5, 5}, signUpTestNow); !errors.Is(err, ErrTrialBusy) {
		t.Fatalf("got %v", err)
	}
}

func TestTrialSessionMySQL(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	u, err := r.StartTrial(t.Context(), "a", AccountQuota{5, 5}, signUpTestNow)
	if err != nil {
		t.Fatal(err)
	}
	member := apiKeyTestUser(t, r, "member", RoleMember)
	ends := signUpTestNow.Add(24 * time.Hour)
	lookup := func(id int64, at time.Time) (User, error) {
		t.Helper()
		s, err := r.CreateSession(t.Context(), id, signUpTestNow)
		if err != nil {
			t.Fatal(err)
		}
		return r.UserBySessionID(t.Context(), s.ID, at)
	}
	if got, err := lookup(u.ID, ends.Add(-time.Microsecond)); err != nil || got.Trial == nil || !got.Trial.StartedAt.Equal(signUpTestNow) || !got.Trial.EndsAt.Equal(ends) {
		t.Errorf("before the end: %+v %v", got.Trial, err)
	}
	if _, err := lookup(u.ID, ends); !errors.Is(err, ErrUnauthorized) {
		t.Errorf("at the end: %v", err)
	}
	if got, err := lookup(member.ID, ends); err != nil || got.Trial != nil {
		t.Errorf("a member: %+v %v", got.Trial, err)
	}
}

func TestInitializeTrialUsersMySQL(t *testing.T) {
	db := mysqlTestDB(t, "")
	r := MySQLRepository{DB: db}
	want := tableShape(t, db, "trial_users")
	mustExec(t, db, `DROP TABLE trial_users`)
	if err := r.InitializeTrialUsers(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := tableShape(t, db, "trial_users"); got != want {
		t.Errorf("got\n%s\nwant (001_schema.sql)\n%s", got, want)
	}
	for _, at := range []time.Time{time.Now().Add(-25 * time.Hour), time.Now()} {
		if _, err := r.StartTrial(t.Context(), "net", AccountQuota{5, 5}, at); err != nil {
			t.Fatal(err)
		}
	}
	mustExec(t, db, `UPDATE trial_users SET ip_bucket = 'net'`) // the second start may already have cleared the first
	if err := r.InitializeTrialUsers(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := scalar[string](t, db, `SELECT GROUP_CONCAT(ip_bucket ORDER BY created_at) FROM trial_users`); got != ",net" {
		t.Errorf("networks %q", got)
	}
}

// The page asks whether the trial ended at the time it was told, which has no fractions of a second.
func TestTrialEndsWhenThePageIsTold(t *testing.T) {
	trial := newTrial(time.Date(2026, 12, 25, 5, 5, 40, 987654321, time.UTC))
	told, err := time.Parse(time.RFC3339, User{Trial: &trial}.Public().TrialEndsAt)
	if err != nil || !trial.ended(told) {
		t.Fatalf("told %v, ends %v (%v)", told, trial.EndsAt, err)
	}
}
