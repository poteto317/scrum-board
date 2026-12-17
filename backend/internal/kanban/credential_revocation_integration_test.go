package kanban

import (
	"context"
	"errors"
	"testing"
	"time"
)

// revokeFixture is two members with keys plus an admin to act on them. aliceOld is already revoked
// before the action, so the tests can tell that an earlier revoked_at is not rewritten.
type revokeFixture struct {
	r                  MySQLRepository
	alice, bob, admin  User
	aliceKey, aliceOld APIKeyCreated
	bobKey             APIKeyCreated
	oldRevokedAt       *time.Time
}

func newRevokeFixture(t *testing.T) revokeFixture {
	t.Helper()
	ctx := context.Background()
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	mustInit(t, r)
	f := revokeFixture{r: r}
	f.alice = apiKeyTestUser(t, r, "rev-alice", RoleMember)
	f.bob = apiKeyTestUser(t, r, "rev-bob", RoleMember)
	f.admin = apiKeyTestUser(t, r, "rev-admin", RoleAdmin)
	mint := func(u User, name string) APIKeyCreated {
		k, err := r.CreateAPIKey(ctx, u.ID, name)
		if err != nil {
			t.Fatal(err)
		}
		return k
	}
	f.aliceOld, f.aliceKey, f.bobKey = mint(f.alice, "old"), mint(f.alice, "live"), mint(f.bob, "bob")
	if err := r.RevokeAPIKey(ctx, f.alice.ID, f.aliceOld.ID); err != nil {
		t.Fatal(err)
	}
	f.oldRevokedAt = readAPIKeyRow(t, r, f.aliceOld.ID).Revoked
	return f
}

// keyWorks reports whether the plaintext key still authenticates.
func keyWorks(t *testing.T, r MySQLRepository, k APIKeyCreated) bool {
	t.Helper()
	_, _, err := r.UserByAPIKeyHash(context.Background(), sha256Hex(k.APIKey))
	if err == nil {
		return true
	}
	if !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("UserByAPIKeyHash: %v", err)
	}
	return false
}

func TestMySQLAPIKeysAreRevokedWhenCredentialsChange(t *testing.T) {
	ctx := context.Background()
	newPassword := "api-key-new-pass-456"
	yes, no := true, false
	cases := []struct {
		name        string
		act         func(t *testing.T, f revokeFixture) error
		wantRevoked bool
	}{
		{"own password change", func(t *testing.T, f revokeFixture) error {
			_, err := f.r.ChangeOwnPassword(ctx, f.alice.ID, apiKeyTestPassword, newPassword, time.Now().UTC())
			return err
		}, true},
		{"admin password reset", func(t *testing.T, f revokeFixture) error {
			_, err := f.r.UpdateUser(ctx, f.alice.ID, UserPatch{Password: &newPassword}, f.admin.ID)
			return err
		}, true},
		{"disable", func(t *testing.T, f revokeFixture) error {
			_, err := f.r.UpdateUser(ctx, f.alice.ID, UserPatch{Disabled: &yes}, f.admin.ID)
			return err
		}, true},
		{"logout everywhere", func(t *testing.T, f revokeFixture) error {
			return f.r.RevokeSessionsAndAPIKeysForUser(ctx, f.alice.ID)
		}, true},
		{"display name only", func(t *testing.T, f revokeFixture) error {
			name := "Alice Renamed"
			_, err := f.r.UpdateUser(ctx, f.alice.ID, UserPatch{DisplayName: &name}, f.admin.ID)
			return err
		}, false},
		{"role change only", func(t *testing.T, f revokeFixture) error {
			role := RoleAdmin
			_, err := f.r.UpdateUser(ctx, f.alice.ID, UserPatch{Role: &role}, f.admin.ID)
			return err
		}, false},
		{"firebase link change only", func(t *testing.T, f revokeFixture) error {
			uid := "firebase-uid-336"
			_, err := f.r.UpdateUser(ctx, f.alice.ID, UserPatch{FirebaseUIDPresent: true, FirebaseUID: &uid}, f.admin.ID)
			return err
		}, false},
		{"password reset of an already disabled user", func(t *testing.T, f revokeFixture) error {
			if _, err := f.r.DB.ExecContext(ctx, `UPDATE users SET disabled = 1 WHERE id = ?`, f.alice.ID); err != nil {
				return err
			}
			_, err := f.r.UpdateUser(ctx, f.alice.ID, UserPatch{Password: &newPassword}, f.admin.ID)
			return err
		}, true},
		{"an admin disabling themselves is rejected and keeps their keys", func(t *testing.T, f revokeFixture) error {
			if _, err := f.r.UpdateUser(ctx, f.admin.ID, UserPatch{Disabled: &yes}, f.admin.ID); !errors.Is(err, ErrSelfDisable) {
				t.Fatalf("self disable: want ErrSelfDisable, got %v", err)
			}
			return nil
		}, false},
		{"enable an enabled user", func(t *testing.T, f revokeFixture) error {
			_, err := f.r.UpdateUser(ctx, f.alice.ID, UserPatch{Disabled: &no}, f.admin.ID)
			return err
		}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newRevokeFixture(t)
			if err := tc.act(t, f); err != nil {
				t.Fatal(err)
			}
			if got := !keyWorks(t, f.r, f.aliceKey); got != tc.wantRevoked {
				t.Fatalf("alice's key revoked = %v, want %v", got, tc.wantRevoked)
			}
			if !keyWorks(t, f.r, f.bobKey) {
				t.Fatal("another user's key must stay valid")
			}
			if tc.wantRevoked {
				if row := readAPIKeyRow(t, f.r, f.aliceKey.ID); row.Revoked == nil {
					t.Fatal("revoked_at must be set on the revoked key")
				}
				list, err := f.r.ListAPIKeys(ctx, f.alice.ID)
				if err != nil || len(list) != 0 {
					t.Fatalf("list after revoke = %+v, %v", list, err)
				}
			}
			// A key that was already revoked keeps its original time.
			after := readAPIKeyRow(t, f.r, f.aliceOld.ID).Revoked
			if after == nil || !after.Equal(*f.oldRevokedAt) {
				t.Fatalf("an already revoked key must keep revoked_at %v, got %v", f.oldRevokedAt, after)
			}
		})
	}
}

func TestMySQLAPIKeysStayRevokedWhenTheUserIsEnabledAgain(t *testing.T) {
	ctx := context.Background()
	f := newRevokeFixture(t)
	yes, no := true, false
	if _, err := f.r.UpdateUser(ctx, f.alice.ID, UserPatch{Disabled: &yes}, f.admin.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.r.UpdateUser(ctx, f.alice.ID, UserPatch{Disabled: &no}, f.admin.ID); err != nil {
		t.Fatal(err)
	}
	if keyWorks(t, f.r, f.aliceKey) {
		t.Fatal("a key revoked by disabling must not come back when the user is enabled again")
	}
}

func TestMySQLRevokeSessionsAndAPIKeysForUser(t *testing.T) {
	ctx := context.Background()
	f := newRevokeFixture(t)
	now := time.Now().UTC()
	aliceSess, err := f.r.CreateSession(ctx, f.alice.ID, now)
	if err != nil {
		t.Fatal(err)
	}
	bobSess, err := f.r.CreateSession(ctx, f.bob.ID, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.r.RevokeSessionsAndAPIKeysForUser(ctx, f.alice.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.r.UserBySessionID(ctx, aliceSess.ID, now); err == nil {
		t.Fatal("alice's session must be gone")
	}
	if _, err := f.r.UserBySessionID(ctx, bobSess.ID, now); err != nil {
		t.Fatalf("bob's session must stay: %v", err)
	}
}

func TestMySQLCredentialChangesSucceedForAUserWithoutKeys(t *testing.T) {
	ctx := context.Background()
	f := newRevokeFixture(t)
	carol := apiKeyTestUser(t, f.r, "rev-carol", RoleMember)
	if err := f.r.RevokeSessionsAndAPIKeysForUser(ctx, carol.ID); err != nil {
		t.Fatalf("logout everywhere without keys: %v", err)
	}
	if _, err := f.r.ChangeOwnPassword(ctx, carol.ID, apiKeyTestPassword, "api-key-new-pass-789", time.Now().UTC()); err != nil {
		t.Fatalf("password change without keys: %v", err)
	}
}

// A failing key revocation must roll back the whole credential change. Another connection holds the key row, so
// the revoking UPDATE waits until the context deadline and fails; the password and the sessions have to stay as
// they were. This catches a revocation that runs outside the transaction of the password change.
func TestMySQLCredentialChangeRollsBackWhenKeyRevocationFails(t *testing.T) {
	ctx := context.Background()
	f := newRevokeFixture(t)
	now := time.Now().UTC()
	sess, err := f.r.CreateSession(ctx, f.alice.ID, now)
	if err != nil {
		t.Fatal(err)
	}

	holder, err := f.r.DB.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = holder.Rollback() }()
	if _, err := holder.ExecContext(ctx, `SELECT id FROM user_api_keys WHERE id = ? FOR UPDATE`, f.aliceKey.ID); err != nil {
		t.Fatal(err)
	}

	newPassword := "api-key-new-pass-456"
	short, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if _, err := f.r.ChangeOwnPassword(short, f.alice.ID, apiKeyTestPassword, newPassword, now); err == nil {
		t.Fatal("password change must fail when the key revocation fails")
	}
	short2, cancel2 := context.WithTimeout(ctx, 2*time.Second)
	defer cancel2()
	if err := f.r.RevokeSessionsAndAPIKeysForUser(short2, f.alice.ID); err == nil {
		t.Fatal("logout everywhere must fail when the key revocation fails")
	}
	if err := holder.Rollback(); err != nil {
		t.Fatal(err)
	}

	if _, err := f.r.UserBySessionID(ctx, sess.ID, now); err != nil {
		t.Fatalf("the session must survive a rolled back change: %v", err)
	}
	if !keyWorks(t, f.r, f.aliceKey) {
		t.Fatal("the key must stay valid after a rolled back change")
	}
	// The password is unchanged: the old one is still accepted.
	if _, err := f.r.ChangeOwnPassword(ctx, f.alice.ID, apiKeyTestPassword, newPassword, now); err != nil {
		t.Fatalf("the old password must still work after the rollback: %v", err)
	}
}
