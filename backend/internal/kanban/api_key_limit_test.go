package kanban

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestCheckAPIKeyRoom(t *testing.T) {
	for _, c := range []struct {
		role   string
		active int
		want   error
	}{
		{RoleMember, 0, nil}, {RoleMember, 19, nil}, {RoleMember, 20, ErrAPIKeyLimit}, {RoleMember, 21, ErrAPIKeyLimit},
		{RoleAdmin, 20, nil}, {RoleAdmin, 500, nil},
	} {
		if err := checkAPIKeyRoom(c.role, c.active); err != c.want {
			t.Errorf("%s with %d: %v, want %v", c.role, c.active, err, c.want)
		}
	}
}

// storedAPIKeyIDs are the keys of the person in the store, oldest first: the revoked ones, or else the active ones.
func storedAPIKeyIDs(t *testing.T, w limitsWorld, userID int64, revoked bool) []int64 {
	t.Helper()
	var ids []int64
	if w.db != nil {
		var err error
		if ids, err = queryIDs(t.Context(), w.db, `SELECT id FROM user_api_keys WHERE user_id = ? AND (revoked_at IS NOT NULL) = ?`, userID, revoked); err != nil {
			t.Fatal(err)
		}
	} else {
		for id, k := range w.r.(*memoryRepo).apiKeys {
			if k.UserID == userID && (k.RevokedAt != nil) == revoked {
				ids = append(ids, id)
			}
		}
	}
	slices.Sort(ids)
	return ids
}

func TestAPIKeyLimit(t *testing.T) {
	eachLimitsWorld(t, func(t *testing.T, w limitsWorld) {
		project := w.project(t, w.alice, "p", w.bob)
		asAlice := asUser(t.Context(), w.alice)
		issue := func(u User) (APIKeyCreated, error) { return w.r.CreateAPIKey(t.Context(), u.ID, "k") }
		first, err := issue(w.alice)
		if err != nil {
			t.Fatal(err)
		}
		for range maxAPIKeysPerPerson - 2 {
			if _, err := issue(w.alice); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := w.r.CreateProjectAPIKey(asAlice, w.alice.ID, project, "last"); err != nil {
			t.Fatalf("the last one: %v", err)
		}
		if _, err := issue(w.alice); !errors.Is(err, ErrAPIKeyLimit) {
			t.Errorf("one too many: %v", err)
		}
		if _, err := w.r.CreateProjectAPIKey(asAlice, w.alice.ID, project, "k"); !errors.Is(err, ErrAPIKeyLimit) {
			t.Errorf("one too many for a project: %v", err)
		}
		if n := len(storedAPIKeyIDs(t, w, w.alice.ID, false)); n != maxAPIKeysPerPerson {
			t.Errorf("%d active keys", n)
		}
		if _, err := issue(w.bob); err != nil {
			t.Errorf("someone else: %v", err)
		}
		for range maxAPIKeysPerPerson + 1 {
			if _, err := issue(w.admin); err != nil {
				t.Fatalf("admin: %v", err)
			}
		}
		if err := w.r.RevokeAPIKey(t.Context(), w.alice.ID, first.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := issue(w.alice); err != nil {
			t.Errorf("after a revocation: %v", err)
		}
	})
}

func TestIssuingPrunesOldRevokedAPIKeys(t *testing.T) {
	eachLimitsWorld(t, func(t *testing.T, w limitsWorld) {
		turn := func(u User) int64 {
			k, err := w.r.CreateAPIKey(t.Context(), u.ID, "k")
			if err != nil {
				t.Fatal(err)
			}
			if err := w.r.RevokeAPIKey(t.Context(), u.ID, k.ID); err != nil {
				t.Fatal(err)
			}
			return k.ID
		}
		bobs := turn(w.bob)
		kept, err := w.r.CreateAPIKey(t.Context(), w.alice.ID, "kept")
		if err != nil {
			t.Fatal(err)
		}
		var ids []int64
		for range keptRevokedAPIKeys + 5 {
			ids = append(ids, turn(w.alice))
		}
		// The last turn pruned before it added its own.
		if got, want := storedAPIKeyIDs(t, w, w.alice.ID, true), ids[4:]; !slices.Equal(got, want) {
			t.Errorf("revoked keys %v, want the newest %v", got, want)
		}
		if got := storedAPIKeyIDs(t, w, w.alice.ID, false); !slices.Equal(got, []int64{kept.ID}) {
			t.Errorf("active keys %v, want %d", got, kept.ID)
		}
		if _, _, err := w.r.UserByAPIKeyHash(t.Context(), hashAPIKeyPlaintext(kept.APIKey)); err != nil {
			t.Errorf("the active key: %v", err)
		}
		if got := storedAPIKeyIDs(t, w, w.bob.ID, true); !slices.Equal(got, []int64{bobs}) {
			t.Errorf("keys of someone else: %v", got)
		}
		for range keptRevokedAPIKeys + 5 {
			turn(w.admin)
		}
		if n := len(storedAPIKeyIDs(t, w, w.admin.ID, true)); n != keptRevokedAPIKeys+1 {
			t.Errorf("admin: %d revoked keys", n)
		}
	})
}

// The newest are those revoked last, not those issued last.
func TestIssuingKeepsTheAPIKeysRevokedLast(t *testing.T) {
	eachLimitsWorld(t, func(t *testing.T, w limitsWorld) {
		issue := func() int64 {
			k, err := w.r.CreateAPIKey(t.Context(), w.alice.ID, "k")
			if err != nil {
				t.Fatal(err)
			}
			return k.ID
		}
		revoke := func(id int64) {
			if err := w.r.RevokeAPIKey(t.Context(), w.alice.ID, id); err != nil {
				t.Fatal(err)
			}
		}
		oldest := issue()
		var ids []int64
		for range keptRevokedAPIKeys {
			id := issue()
			revoke(id)
			ids = append(ids, id)
		}
		time.Sleep(5 * time.Millisecond) // revoked_at has milliseconds
		revoke(oldest)
		issue()
		if got, want := storedAPIKeyIDs(t, w, w.alice.ID, true), append([]int64{oldest}, ids[1:]...); !slices.Equal(got, want) {
			t.Errorf("revoked keys %v, want %v", got, want)
		}
	})
}

// A key for a project that is gone is still in the list of the person.
func TestAPIKeyLimitCountsKeysOfADeletedProject(t *testing.T) {
	eachLimitsWorld(t, func(t *testing.T, w limitsWorld) {
		project := w.project(t, w.alice, "p")
		if _, err := w.r.CreateProjectAPIKey(asUser(t.Context(), w.alice), w.alice.ID, project, "k"); err != nil {
			t.Fatal(err)
		}
		if err := w.r.DeleteProject(asUser(t.Context(), w.alice), project); err != nil {
			t.Fatal(err)
		}
		for range maxAPIKeysPerPerson - 1 {
			if _, err := w.r.CreateAPIKey(t.Context(), w.alice.ID, "k"); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := w.r.CreateAPIKey(t.Context(), w.alice.ID, "k"); !errors.Is(err, ErrAPIKeyLimit) {
			t.Error(err)
		}
	})
}

func addRevokedAPIKeys(t *testing.T, w limitsWorld, userID int64, n int) {
	t.Helper()
	mustExec(t, w.db, `INSERT INTO user_api_keys (user_id, name, key_prefix, key_hash, revoked_at)
WITH RECURSIVE seq (n) AS (SELECT 1 UNION ALL SELECT n + 1 FROM seq WHERE n < ?)
SELECT ?, 'k', 'k', SHA2(n, 256), NOW(3) FROM seq`, n, userID)
}

func TestMySQLIssuingPrunesABoundedNumberOfAPIKeys(t *testing.T) {
	w := mysqlLimitsWorld(t)
	addRevokedAPIKeys(t, w, w.alice.ID, maxPrunedAPIKeys+keptRevokedAPIKeys+5)
	for _, want := range []int{keptRevokedAPIKeys + 5, keptRevokedAPIKeys} {
		if _, err := w.r.CreateAPIKey(t.Context(), w.alice.ID, "k"); err != nil {
			t.Fatal(err)
		}
		if n := len(storedAPIKeyIDs(t, w, w.alice.ID, true)); n != want {
			t.Fatalf("%d revoked keys, want %d", n, want)
		}
	}
}

// Creating a project holds the projects, then needs the users row, which issuing holds.
func TestMySQLIssuingAProjectAPIKeyDoesNotWaitForProjects(t *testing.T) {
	w := mysqlLimitsWorld(t)
	project := w.project(t, w.alice, "p")
	holder, err := w.db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Rollback()
	if _, err := queryIDs(t.Context(), holder, `SELECT id FROM projects FOR UPDATE`); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(asUser(t.Context(), w.alice), 5*time.Second)
	defer cancel()
	if _, err := w.r.CreateProjectAPIKey(ctx, w.alice.ID, project, "k"); err != nil {
		t.Fatal(err)
	}
	if _, err := w.r.CreateProjectAPIKey(ctx, w.alice.ID, 1<<40, "k"); !errors.Is(err, ErrNotFound) {
		t.Errorf("no such project: %v", err)
	}
}

// Pruning must not touch the rows of others, however many rows go.
func TestMySQLPruningAPIKeysDoesNotWaitForOthers(t *testing.T) {
	w := mysqlLimitsWorld(t)
	bobs, err := w.r.CreateAPIKey(t.Context(), w.bob.ID, "k")
	if err != nil {
		t.Fatal(err)
	}
	addRevokedAPIKeys(t, w, w.alice.ID, maxPrunedAPIKeys+keptRevokedAPIKeys)
	holder, err := w.db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Rollback()
	if _, err := queryIDs(t.Context(), holder, `SELECT id FROM user_api_keys WHERE id = ? FOR UPDATE`, bobs.ID); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if _, err := w.r.CreateAPIKey(ctx, w.alice.ID, "k"); err != nil {
		t.Fatal(err)
	}
}

func TestMySQLConcurrentIssuingStaysWithinTheAPIKeyLimit(t *testing.T) {
	w := mysqlLimitsWorld(t)
	for range maxAPIKeysPerPerson - 2 {
		if _, err := w.r.CreateAPIKey(t.Context(), w.alice.ID, "k"); err != nil {
			t.Fatal(err)
		}
	}
	errs := make([]error, 8)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Go(func() { _, errs[i] = w.r.CreateAPIKey(t.Context(), w.alice.ID, fmt.Sprintf("c%d", i)) })
	}
	wg.Wait()
	issued := 0
	for _, err := range errs {
		if err == nil {
			issued++
		} else if !errors.Is(err, ErrAPIKeyLimit) {
			t.Error(err)
		}
	}
	if n := len(storedAPIKeyIDs(t, w, w.alice.ID, false)); issued != 2 || n != maxAPIKeysPerPerson {
		t.Errorf("issued %d, %d active keys", issued, n)
	}
}

func TestCreateAPIKeyForNobody(t *testing.T) {
	eachLimitsWorld(t, func(t *testing.T, w limitsWorld) {
		if _, err := w.r.CreateAPIKey(t.Context(), 1<<40, "k"); !errors.Is(err, ErrNotFound) {
			t.Error(err)
		}
	})
}

func TestAPIKeyLimitHTTP(t *testing.T) {
	w := memoryLimitsWorld(t)
	project := w.project(t, w.alice, "p")
	session, err := w.r.CreateSession(t.Context(), w.alice.ID, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for range maxAPIKeysPerPerson {
		if _, err := w.r.CreateAPIKey(t.Context(), w.alice.ID, "k"); err != nil {
			t.Fatal(err)
		}
	}
	h := NewHandler(w.r.(*memoryRepo))
	log := withAuditLog(t)
	for _, suffix := range []string{"", fmt.Sprintf("/projects/%d", project)} {
		res := requestWithCookie(h, "POST", "/api/users/me/api-keys"+suffix, `{"name":"k"}`, session.ID)
		var body struct{ Code, Message string }
		if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if res.Code != 409 || body.Code != "api_key_limit" || !strings.Contains(body.Message, "20本まで") {
			t.Errorf("%q: %d %s", suffix, res.Code, res.Body)
		}
	}
	if n := countAuditEvent(log.String(), "api_key.create", "success"); n != 0 {
		t.Errorf("%d creations in the audit log", n)
	}
}
