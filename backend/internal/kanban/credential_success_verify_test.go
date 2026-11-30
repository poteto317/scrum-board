package kanban

import (
	"errors"
	"net/http/httptest"
	"testing"
	"time"
)

func TestVerifyCredentialsSuccessCacheSecondSkipCompare(t *testing.T) {
	_ = withAuditLog(t)
	repo := &lookupRepo{memoryRepo: fresh()}
	lim := &recordingLimiter{allow: true}
	chk := &recordingChecker{}
	h := handler{repo: repo, checkPassword: chk.check, credSuccessCache: newCredentialSuccessCache()}
	r := httptest.NewRequest("GET", "/", nil)
	now := time.Now().UTC()
	if _, got := h.verifyCredentials(r, lim, "admin", "test-password", "basic", now); got != credentialAccepted {
		t.Fatalf("first: %d", got)
	}
	if len(chk.hashes) != 1 {
		t.Fatalf("first compare want 1 got %d", len(chk.hashes))
	}
	lookupsAfterFirst := repo.calls
	if _, got := h.verifyCredentials(r, lim, "admin", "test-password", "basic", now.Add(time.Second)); got != credentialAccepted {
		t.Fatalf("second: %d", got)
	}
	if len(chk.hashes) != 1 {
		t.Fatalf("second must skip compare; hashes=%d", len(chk.hashes))
	}
	if repo.calls != lookupsAfterFirst+1 {
		t.Fatalf("second still looks up: calls=%d", repo.calls)
	}
}

func TestVerifyCredentialsRejectPathsStillCompareAfterWarmCache(t *testing.T) {
	_ = withAuditLog(t)
	mem := fresh()
	repo := &lookupRepo{memoryRepo: mem}
	lim := &recordingLimiter{allow: true}
	chk := &recordingChecker{}
	cache := newCredentialSuccessCache()
	h := handler{repo: repo, checkPassword: chk.check, credSuccessCache: cache}
	r := httptest.NewRequest("GET", "/", nil)
	now := time.Now().UTC()
	if _, got := h.verifyCredentials(r, lim, "admin", "test-password", "basic", now); got != credentialAccepted {
		t.Fatalf("warm: %d", got)
	}
	cases := []struct {
		name      string
		mutate    func()
		user      string
		pass      string
		wantDummy bool
	}{
		{name: "wrong password", user: "admin", pass: "wrong"},
		{name: "missing user", user: "No-Such", pass: "x", wantDummy: true},
		{name: "disabled", mutate: func() {
			for i := range mem.users {
				if mem.users[i].LoginName == "admin" {
					mem.users[i].Disabled = true
				}
			}
		}, user: "admin", pass: "test-password", wantDummy: true},
		{name: "lookup err", mutate: func() { repo.err = errors.New("db down") }, user: "admin", pass: "test-password", wantDummy: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			chk.hashes = nil
			repo.err = nil
			for i := range mem.users {
				if mem.users[i].LoginName == "admin" {
					mem.users[i].Disabled = false
				}
			}
			// re-warm so each case starts with a hit available for the good password
			if _, got := h.verifyCredentials(r, lim, "admin", "test-password", "basic", now); got != credentialAccepted {
				t.Fatalf("re-warm: %d", got)
			}
			chk.hashes = nil
			if tc.mutate != nil {
				tc.mutate()
			}
			if _, got := h.verifyCredentials(r, lim, tc.user, tc.pass, "basic", now.Add(time.Second)); got != credentialRejected {
				t.Fatalf("want rejected got %d", got)
			}
			if len(chk.hashes) != 1 {
				t.Fatalf("reject must compare once; got %d", len(chk.hashes))
			}
			if (chk.hashes[0] == loginDummyHash) != tc.wantDummy {
				t.Fatalf("dummy=%v want %v", chk.hashes[0] == loginDummyHash, tc.wantDummy)
			}
		})
	}
}

func TestVerifyCredentialsHashChangeBypassesCache(t *testing.T) {
	_ = withAuditLog(t)
	mem := fresh()
	repo := &lookupRepo{memoryRepo: mem}
	lim := &recordingLimiter{allow: true}
	chk := &recordingChecker{}
	h := handler{repo: repo, checkPassword: chk.check, credSuccessCache: newCredentialSuccessCache()}
	r := httptest.NewRequest("GET", "/", nil)
	now := time.Now().UTC()
	if _, got := h.verifyCredentials(r, lim, "admin", "test-password", "basic", now); got != credentialAccepted {
		t.Fatalf("first: %d", got)
	}
	for i := range mem.users {
		if mem.users[i].LoginName == "admin" {
			mem.users[i].PasswordHash = "$2a$10$changedhashfortest.............."
		}
	}
	chk.hashes = nil
	if _, got := h.verifyCredentials(r, lim, "admin", "test-password", "basic", now.Add(time.Second)); got != credentialRejected {
		t.Fatalf("after hash change want rejected got %d", got)
	}
	if len(chk.hashes) != 1 {
		t.Fatalf("must re-compare after hash change; got %d", len(chk.hashes))
	}
}

func TestVerifyCredentialsLockedSkipsCache(t *testing.T) {
	_ = withAuditLog(t)
	repo := &lookupRepo{memoryRepo: fresh()}
	lim := &recordingLimiter{allow: true}
	chk := &recordingChecker{}
	h := handler{repo: repo, checkPassword: chk.check, credSuccessCache: newCredentialSuccessCache()}
	r := httptest.NewRequest("GET", "/", nil)
	now := time.Now().UTC()
	if _, got := h.verifyCredentials(r, lim, "admin", "test-password", "basic", now); got != credentialAccepted {
		t.Fatalf("warm: %d", got)
	}
	lim.allow = false
	chk.hashes = nil
	lookups := repo.calls
	if _, got := h.verifyCredentials(r, lim, "admin", "test-password", "basic", now.Add(time.Second)); got != credentialLocked {
		t.Fatalf("want locked got %d", got)
	}
	if repo.calls != lookups || len(chk.hashes) != 0 {
		t.Fatalf("locked must skip lookup/compare: lookups=%d compares=%d", repo.calls-lookups, len(chk.hashes))
	}
}

func TestBasicAuthSecondRequestSkipsBcrypt(t *testing.T) {
	_ = withAuditLog(t)
	repo := &lookupRepo{memoryRepo: fresh()}
	chk := &recordingChecker{}
	h := NewHandler(repo, withPasswordChecker(chk.check))
	if w := basicReq(h, "/api/board", "admin", "test-password", ""); w.Code != 200 {
		t.Fatalf("first: %d %s", w.Code, w.Body)
	}
	if len(chk.hashes) != 1 {
		t.Fatalf("first compares=%d", len(chk.hashes))
	}
	if w := basicReq(h, "/api/board", "admin", "test-password", ""); w.Code != 200 {
		t.Fatalf("second: %d %s", w.Code, w.Body)
	}
	if len(chk.hashes) != 1 {
		t.Fatalf("second must skip bcrypt; compares=%d", len(chk.hashes))
	}
	if repo.calls < 2 {
		t.Fatalf("expected at least 2 lookups, got %d", repo.calls)
	}
}
