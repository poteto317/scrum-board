package kanban

import (
	"slices"
	"sync"
	"testing"
	"time"
)

// checkSharedAIUsage is what both the MySQL repository and the in-memory one of the tests must do.
func checkSharedAIUsage(t *testing.T, r Repository) {
	const day, next = "2026-12-24", "2026-12-25"
	reserve := func(day string, limit, want int) { // want 0: refused
		t.Helper()
		used, ok, err := r.ReserveSharedAIUse(t.Context(), day, limit)
		if err != nil || used != want || ok != (want > 0) {
			t.Fatalf("reserve on %s: %d %v %v, want %d", day, used, ok, err, want)
		}
	}
	uses := func(day string, want int) {
		t.Helper()
		if got, err := r.SharedAIUses(t.Context(), day); err != nil || got != want {
			t.Fatalf("uses on %s: %d %v, want %d", day, got, err, want)
		}
	}
	release := func(day string) {
		t.Helper()
		if err := r.ReleaseSharedAIUse(t.Context(), day); err != nil {
			t.Fatal(err)
		}
	}
	uses(day, 0)
	reserve(day, 3, 1)
	reserve(day, 3, 2)
	reserve(day, 3, 3)
	reserve(day, 3, 0)
	uses(day, 3)
	uses(next, 0)
	release(next) // reserved on another day
	uses(day, 3)
	release(day)
	reserve(day, 3, 3)
	for range 4 {
		release(day) // never below zero
	}
	uses(day, 0)

	// A new day starts from one, and a clock that is behind adds to it instead of going back.
	reserve(day, 3, 1)
	reserve(day, 3, 2)
	reserve(next, 2, 1)
	reserve(day, 2, 2)
	reserve(day, 2, 0)
	reserve(next, 2, 0)
	uses(next, 2)
	uses(day, 2)
}

func TestSharedAIUsageMemory(t *testing.T) { checkSharedAIUsage(t, fresh()) }

func TestSharedAIUsageMySQL(t *testing.T) {
	checkSharedAIUsage(t, MySQLRepository{DB: mysqlTestDB(t, "")})
}

func TestSharedAIUsageConcurrentMySQL(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	const limit = 20
	var wg sync.WaitGroup
	var mu sync.Mutex
	var got []int
	start := make(chan struct{})
	for range limit + 10 {
		wg.Go(func() {
			<-start
			used, ok, err := r.ReserveSharedAIUse(t.Context(), "2026-12-24", limit)
			if err != nil {
				t.Error(err)
			}
			if ok {
				mu.Lock()
				got = append(got, used)
				mu.Unlock()
			}
		})
	}
	close(start)
	wg.Wait()
	slices.Sort(got)
	var want []int
	for i := range limit {
		want = append(want, i+1)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("counted %v, want 1 to %d, each once", got, limit)
	}
}

func TestInitializeAISelfSignUpUsageMySQL(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	want := tableShape(t, r.DB, "ai_self_signup_usage")
	mustExec(t, r.DB, `DROP TABLE ai_self_signup_usage`)
	for i := range 2 {
		if err := r.InitializeAISelfSignUpUsage(t.Context()); err != nil {
			t.Fatal(err)
		}
		if used, ok, err := r.ReserveSharedAIUse(t.Context(), "2026-12-24", 5); used != i+1 || !ok || err != nil {
			t.Fatalf("after start %d: %d %v %v", i+1, used, ok, err)
		}
	}
	if got := tableShape(t, r.DB, "ai_self_signup_usage"); got != want {
		t.Errorf("got\n%s\nwant (001_schema.sql)\n%s", got, want)
	}
}

// checkSignedUpThemselves: added is an account an admin made.
func checkSignedUpThemselves(t *testing.T, r Repository, added int64) {
	t.Helper()
	quota := AccountQuota{PerNetwork: 5, PerDay: 5}
	signedUp, err := signUpAs(t, r, "newcomer", "net", quota, signUpTestNow)
	if err != nil {
		t.Fatal(err)
	}
	trial, err := r.StartTrial(t.Context(), "net", quota, signUpTestNow)
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[int64]bool{signedUp.ID: true, added: false, trial.ID: false, 999999: false} {
		if got, err := r.SignedUpThemselves(t.Context(), id); err != nil || got != want {
			t.Errorf("user %d: %v %v, want %v", id, got, err, want)
		}
	}
}

func TestSignedUpThemselvesMemory(t *testing.T) {
	checkSignedUpThemselves(t, fresh(), 1)
}

func TestSignedUpThemselvesMySQL(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	checkSignedUpThemselves(t, r, apiKeyTestUser(t, r, "added", RoleMember).ID)
}

// The uses of a trial stay in the shared count when the trial is deleted.
func TestPurgedTrialsStayInTheSharedCountMySQL(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	trial, err := r.StartTrial(t.Context(), "net", AccountQuota{PerNetwork: 5, PerDay: 5}, signUpTestNow)
	if err != nil {
		t.Fatal(err)
	}
	day := tokyoDay(signUpTestNow)
	if !reserveAIDaily(t, r, trial.ID, aiTrial, day, 3) {
		t.Fatal("refused")
	}
	if _, _, err := r.ReserveSharedAIUse(t.Context(), day, 5); err != nil {
		t.Fatal(err)
	}
	end := signUpTestNow.Add(48 * time.Hour)
	if n, err := r.PurgeTrials(t.Context(), &end, 0); n != 1 || err != nil {
		t.Fatal(n, err)
	}
	if used, err := r.SharedAIUses(t.Context(), day); used != 1 || err != nil {
		t.Fatalf("%d uses left, %v", used, err)
	}
	if own := aiDailyUses(t, r, trial.ID, day); len(own) != 0 {
		t.Fatal("the uses of the trial are still there", own)
	}
}
