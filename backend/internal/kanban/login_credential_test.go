package kanban

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// Fakes below are read by tests without locking only after the call under test returns (sequential tests).

// recordingLimiter records calls; allow decides Allow's result.
type recordingLimiter struct {
	mu        sync.Mutex
	allow     bool
	allows    []string
	failures  []string
	successes []string
}

func (l *recordingLimiter) Allow(loginKey, ip string, _ time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.allows = append(l.allows, loginKey+"|"+ip)
	return l.allow
}

func (l *recordingLimiter) RecordFailure(loginKey, ip string, _ time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.failures = append(l.failures, loginKey+"|"+ip)
}

func (l *recordingLimiter) RecordSuccess(loginKey, ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.successes = append(l.successes, loginKey+"|"+ip)
}

// lookupRepo counts GetUserByLoginName calls and can force an error.
type lookupRepo struct {
	*memoryRepo
	mu    sync.Mutex
	calls int
	err   error
}

func (r *lookupRepo) GetUserByLoginName(ctx context.Context, loginName string) (User, error) {
	r.mu.Lock()
	r.calls++
	err := r.err
	r.mu.Unlock()
	if err != nil {
		return User{}, err
	}
	return r.memoryRepo.GetUserByLoginName(ctx, loginName)
}

// recordingChecker records each comparison and delegates to CheckPassword.
type recordingChecker struct {
	mu     sync.Mutex
	hashes []string
}

func (c *recordingChecker) check(hash, password string) bool {
	c.mu.Lock()
	c.hashes = append(c.hashes, hash)
	c.mu.Unlock()
	return CheckPassword(hash, password)
}

func TestVerifyCredentialsOutcomes(t *testing.T) {
	_ = withAuditLog(t) // failure/locked 監査が default logger に漏れないようにする
	cases := []struct {
		name        string
		user        string
		pass        string
		locked      bool
		disable     bool
		lookupErr   error
		want        credentialResult
		wantLookups int
		wantHashes  int
		wantDummy   bool
		wantFail    bool
		wantSuccess bool
	}{
		{name: "locked", user: "admin", pass: "test-password", locked: true, want: credentialLocked},
		{name: "missing user", user: "No-Such", pass: "x", want: credentialRejected, wantLookups: 1, wantHashes: 1, wantDummy: true, wantFail: true},
		{name: "disabled user", user: "admin", pass: "test-password", disable: true, want: credentialRejected, wantLookups: 1, wantHashes: 1, wantDummy: true, wantFail: true},
		{name: "db error", user: "admin", pass: "test-password", lookupErr: errors.New("db down"), want: credentialRejected, wantLookups: 1, wantHashes: 1, wantDummy: true, wantFail: true},
		{name: "wrong password", user: "admin", pass: "wrong", want: credentialRejected, wantLookups: 1, wantHashes: 1, wantFail: true},
		{name: "success", user: "admin", pass: "test-password", want: credentialAccepted, wantLookups: 1, wantHashes: 1, wantSuccess: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mem := fresh()
			if tc.disable {
				for i := range mem.users {
					if mem.users[i].LoginName == "admin" {
						mem.users[i].Disabled = true
					}
				}
			}
			repo := &lookupRepo{memoryRepo: mem, err: tc.lookupErr}
			lim := &recordingLimiter{allow: !tc.locked}
			chk := &recordingChecker{}
			// Outcomes rows are single-shot; cache must not turn a later revisit into 0 compares here.
			h := handler{repo: repo, checkPassword: chk.check, credSuccessCache: newCredentialSuccessCache()}
			r := httptest.NewRequest("GET", "/", nil)
			user, got := h.verifyCredentials(r, lim, tc.user, tc.pass, time.Now().UTC())
			if got != tc.want {
				t.Fatalf("result=%d want %d", got, tc.want)
			}
			if (got == credentialAccepted) != (user.LoginName == "admin") {
				t.Fatalf("user=%+v for result %d", user, got)
			}
			if repo.calls != tc.wantLookups || len(chk.hashes) != tc.wantHashes {
				t.Fatalf("lookups=%d compares=%d want %d/%d", repo.calls, len(chk.hashes), tc.wantLookups, tc.wantHashes)
			}
			if tc.wantHashes == 1 && (chk.hashes[0] == loginDummyHash) != tc.wantDummy {
				t.Fatalf("dummy hash used=%v want %v", chk.hashes[0] == loginDummyHash, tc.wantDummy)
			}
			wantKey := strings.ToLower(tc.user) + "|192.0.2.1"
			if len(lim.allows) != 1 || lim.allows[0] != wantKey {
				t.Fatalf("allows=%v want %q", lim.allows, wantKey)
			}
			assertRecorded(t, "failures", lim.failures, tc.wantFail, wantKey)
			assertRecorded(t, "successes", lim.successes, tc.wantSuccess, wantKey)
		})
	}
}

// ロック中は 429 で照会・照合なし、失敗は loginAttempts にだけ記録。
func TestLoginCredentialCheck(t *testing.T) {
	t.Run("locked", func(t *testing.T) {
		repo := &lookupRepo{memoryRepo: fresh()}
		chk := &recordingChecker{}
		h := NewHandler(repo, WithLoginAttemptLimiter(&recordingLimiter{allow: false}), withPasswordChecker(chk.check))
		w := requestAnon(h, "POST", "/api/auth/login", `{"loginName":"admin","password":"test-password"}`)
		if w.Code != 429 || !strings.Contains(w.Body.String(), msgLoginRateLimited) {
			t.Fatalf("locked login want 429 got %d %s", w.Code, w.Body)
		}
		if repo.calls != 0 || len(chk.hashes) != 0 {
			t.Fatalf("locked must skip lookup/compare: lookups=%d compares=%d", repo.calls, len(chk.hashes))
		}
	})
	t.Run("missing user records on login limiter only", func(t *testing.T) {
		loginLim := &recordingLimiter{allow: true}

		chk := &recordingChecker{}
		h := NewHandler(fresh(), WithLoginAttemptLimiter(loginLim), withPasswordChecker(chk.check))
		w := requestAnon(h, "POST", "/api/auth/login", `{"loginName":"No-Such","password":"x"}`)
		if w.Code != 401 || !strings.Contains(w.Body.String(), msgLoginFailed) {
			t.Fatalf("want 401 got %d %s", w.Code, w.Body)
		}
		if len(chk.hashes) != 1 || chk.hashes[0] != loginDummyHash {
			t.Fatalf("want one dummy compare, got %d", len(chk.hashes))
		}
		if len(loginLim.failures) != 1 {
			t.Fatalf("login failures=%v", loginLim.failures)
		}
	})
}

// assertRecorded checks got is exactly [key] when want, or empty otherwise.
func assertRecorded(t *testing.T, name string, got []string, want bool, key string) {
	t.Helper()
	if want {
		if len(got) != 1 || got[0] != key {
			t.Fatalf("%s=%v want [%q]", name, got, key)
		}
		return
	}
	if len(got) != 0 {
		t.Fatalf("%s=%v want none", name, got)
	}
}
