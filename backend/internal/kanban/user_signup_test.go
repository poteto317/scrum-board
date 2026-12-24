package kanban

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

var signUpTestNow = time.Date(2026, 12, 24, 3, 0, 0, 0, time.UTC)

func signUpAs(t *testing.T, r Repository, name, network string, quota AccountQuota, now time.Time) (User, error) {
	t.Helper()
	return r.SignUpUser(t.Context(), UserCreateInput{LoginName: name, DisplayName: name, Password: "correct horse", Role: RoleAdmin}, network, quota, now)
}

// checkSignUpUser is what both the MySQL repository and the in-memory one of the tests must do.
func checkSignUpUser(t *testing.T, r Repository) {
	quota := AccountQuota{PerNetwork: 2, PerDay: 3}
	now := signUpTestNow
	expect := func(name, network string, now time.Time, want error) {
		t.Helper()
		u, err := signUpAs(t, r, name, network, quota, now)
		if !errors.Is(err, want) {
			t.Fatalf("%s from %s: %v, want %v", name, network, err, want)
		}
		if want == nil && (u.ID == 0 || u.LoginName != name || u.Role != RoleMember || u.Disabled || !CheckPassword(u.PasswordHash, "correct horse")) {
			t.Fatalf("created %+v", u)
		}
	}
	expect("taro", "a", now, nil)
	expect("tar0", "a", now, ErrLoginNameTaken)
	expect("ta.ro", "a", now, ErrLoginNameTaken)
	expect("adm1n", "a", now, ErrLoginNameTaken)
	expect("jiro", "a", now, nil) // refused names did not use up the quota
	expect("saburo", "a", now, ErrSignUpNetworkLimit)
	expect("adm1n", "a", now, ErrSignUpNetworkLimit) // the limit comes before the name
	expect("saburo", "b", now, nil)
	expect("hanako", "c", now, ErrSignUpDailyLimit)
	expect("hanako", "a", now.Add(accountQuotaWindow-time.Second), ErrSignUpNetworkLimit)
	expect("hanako", "a", now.Add(accountQuotaWindow), nil) // exactly 24 hours later they no longer count
}

func TestSignUpUserMemory(t *testing.T) { checkSignUpUser(t, fresh()) }

func TestSignUpUserMySQL(t *testing.T) {
	db := mysqlTestDB(t, "")
	r := MySQLRepository{DB: db}
	checkSignUpUser(t, r)

	var kept, cleared int
	if err := db.QueryRow(`SELECT SUM(ip_bucket <> ''), SUM(ip_bucket = '') FROM user_signups`).Scan(&kept, &cleared); err != nil {
		t.Fatal(err)
	}
	if kept != 1 || cleared != 3 {
		t.Fatalf("networks: %d kept, %d cleared", kept, cleared)
	}
	mustExec(t, db, `UPDATE users SET disabled = 1 WHERE login_name = 'taro'`)
	if _, err := signUpAs(t, r, "tar0", "z", AccountQuota{10, 10}, signUpTestNow); !errors.Is(err, ErrLoginNameTaken) {
		t.Fatalf("name of a disabled user: %v", err)
	}
	mustExec(t, db, `DELETE FROM users WHERE login_name = 'taro'`)
	var rows int
	if err := db.QueryRow(`SELECT COUNT(*) FROM user_signups`).Scan(&rows); err != nil || rows != 3 {
		t.Fatalf("rows after deleting a user: %d %v", rows, err)
	}
}

func TestSignUpUserIsAllOrNothingMySQL(t *testing.T) {
	db := mysqlTestDB(t, "")
	r := MySQLRepository{DB: db}
	if _, err := signUpAs(t, r, "taro", strings.Repeat("x", 65), AccountQuota{5, 5}, signUpTestNow); err == nil {
		t.Fatal("a network that does not fit the column was saved")
	}
	if _, err := r.GetUserByLoginName(t.Context(), "taro"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("the user was left behind: %v", err)
	}
}

func TestSignUpUserConcurrentMySQL(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	together := func(names []string, quota AccountQuota, refused error) int {
		var wg sync.WaitGroup
		var mu sync.Mutex
		created := 0
		start := make(chan struct{})
		for i, name := range names {
			wg.Go(func() {
				<-start
				_, err := signUpAs(t, r, name, fmt.Sprint(name, i), quota, signUpTestNow)
				if err != nil && !errors.Is(err, refused) {
					t.Errorf("%s: %v", name, err)
				}
				if err == nil {
					mu.Lock()
					created++
					mu.Unlock()
				}
			})
		}
		close(start)
		wg.Wait()
		return created
	}
	var names []string
	for i := range 10 {
		names = append(names, "user"+strings.Repeat("x", i))
	}
	if got := together(names, AccountQuota{5, 4}, ErrSignUpDailyLimit); got != 4 {
		t.Fatalf("created %d, want 4", got)
	}
	if got := together([]string{"taro", "tar0", "t.aro"}, AccountQuota{5, 100}, ErrLoginNameTaken); got != 1 {
		t.Fatalf("look-alikes created: %d, want 1", got)
	}
}

func TestSignUpUserBusyMySQL(t *testing.T) {
	db := mysqlTestDB(t, "")
	conn, err := db.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	release, err := acquireNamedLock(t.Context(), conn, signUpLockName, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	r := MySQLRepository{DB: db}
	if _, err := signUpAs(t, r, "taro", "a", AccountQuota{5, 5}, signUpTestNow); !errors.Is(err, ErrSignUpBusy) {
		t.Fatalf("got %v", err)
	}
	// Over the quota nobody waits for the lock (nor hashes a password).
	if _, err := signUpAs(t, r, "taro", "a", AccountQuota{5, 0}, signUpTestNow); !errors.Is(err, ErrSignUpDailyLimit) {
		t.Fatalf("over the quota: %v", err)
	}
}

func TestInitializeUserSignupsMySQL(t *testing.T) {
	db := mysqlTestDB(t, "")
	r := MySQLRepository{DB: db}
	want := tableShape(t, db, "user_signups")
	mustExec(t, db, `DROP TABLE user_signups`)
	if err := r.InitializeUserSignups(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := tableShape(t, db, "user_signups"); got != want {
		t.Errorf("got\n%s\nwant (001_schema.sql)\n%s", got, want)
	}
	for name, at := range map[string]time.Time{"old": time.Now().Add(-25 * time.Hour), "new": time.Now()} {
		if _, err := signUpAs(t, r, name+"-user", name, AccountQuota{5, 5}, at); err != nil {
			t.Fatal(err)
		}
	}
	// Written after the sign-ups: the second one may already have cleared it.
	mustExec(t, db, `UPDATE user_signups s JOIN users u ON u.id = s.user_id SET s.ip_bucket = 'old' WHERE u.login_name = 'old-user'`)
	if err := r.InitializeUserSignups(t.Context()); err != nil {
		t.Fatal(err)
	}
	var networks string
	if err := db.QueryRow(`SELECT GROUP_CONCAT(ip_bucket ORDER BY ip_bucket) FROM user_signups`).Scan(&networks); err != nil || networks != ",new" {
		t.Fatalf("networks %q %v", networks, err)
	}
}
