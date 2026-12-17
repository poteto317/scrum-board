package kanban

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
	"time"
)

const apiKeyTestPassword = "api-key-test-pass-123"

// The key format is a contract with clients, so the tests pin it instead of reading the implementation's constants.
const (
	wantAPIKeyPrefix    = "sbk_"
	wantAPIKeyPrefixLen = 12 // "sbk_" + 8 hex characters
)

// sha256Hex is the expected key_hash, written independently of the implementation's hashAPIKeyPlaintext.
func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// apiKeyTestUser creates a user through the repository; apiKeyTestPassword is long enough to pass the password policy.
func apiKeyTestUser(t *testing.T, r MySQLRepository, login, role string) User {
	t.Helper()
	u, err := r.CreateUser(context.Background(), UserCreateInput{LoginName: login, DisplayName: login, Password: apiKeyTestPassword, Role: role})
	if err != nil {
		t.Fatalf("create user %s: %v", login, err)
	}
	return u
}

// apiKeyRecord is one user_api_keys row read straight from the table.
type apiKeyRecord struct {
	Name, Prefix, Hash string
	LastUsed, Revoked  *time.Time
}

// readAPIKeyRow reads a row by id, revoked rows included.
func readAPIKeyRow(t *testing.T, r MySQLRepository, id int64) apiKeyRecord {
	t.Helper()
	var k apiKeyRecord
	err := r.DB.QueryRow(`SELECT name, key_prefix, key_hash, last_used_at, revoked_at FROM user_api_keys WHERE id=?`, id).
		Scan(&k.Name, &k.Prefix, &k.Hash, &k.LastUsed, &k.Revoked)
	if err != nil {
		t.Fatalf("read key %d: %v", id, err)
	}
	return k
}

func TestMySQLAPIKeyStoresOnlyTheHash(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	ctx := context.Background()
	mustInit(t, r)
	alice := apiKeyTestUser(t, r, "key-alice", RoleMember)

	created, err := r.CreateAPIKey(ctx, alice.ID, "  ci key  ")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(created.APIKey, wantAPIKeyPrefix) || created.Name != "ci key" {
		t.Fatalf("unexpected key %+v", created)
	}
	row := readAPIKeyRow(t, r, created.ID)
	if row.Name != "ci key" || row.Prefix != created.APIKey[:wantAPIKeyPrefixLen] || created.KeyPrefix != row.Prefix {
		t.Fatalf("name/prefix not stored as expected: %q %q", row.Name, row.Prefix)
	}
	if len(row.Hash) != 64 || row.Hash != sha256Hex(created.APIKey) {
		t.Fatalf("key_hash %q is not the SHA-256 hex of the plaintext", row.Hash)
	}
	// The random part of the plaintext must appear in no stored column of any row.
	var leaks int
	err = r.DB.QueryRow(`SELECT COUNT(*) FROM user_api_keys WHERE CONCAT_WS('|', name, key_prefix, key_hash) LIKE CONCAT('%', ?, '%')`,
		created.APIKey[len(wantAPIKeyPrefix):]).Scan(&leaks)
	if err != nil || leaks != 0 {
		t.Fatalf("plaintext leaked into the table: %d rows, %v", leaks, err)
	}
	if row.LastUsed != nil || row.Revoked != nil {
		t.Fatalf("new key must be unused and active: %v %v", row.LastUsed, row.Revoked)
	}
}

func TestMySQLAPIKeyNameBounds(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	ctx := context.Background()
	mustInit(t, r)
	alice := apiKeyTestUser(t, r, "key-alice", RoleMember)

	cases := []struct {
		name string
		in   string
		ok   bool
	}{
		{"80 ascii", strings.Repeat("a", 80), true},
		{"81 ascii", strings.Repeat("a", 81), false},
		{"80 runes", strings.Repeat("鍵", 80), true},
		{"81 runes", strings.Repeat("鍵", 81), false},
		{"empty", "", false},
		{"blank", "   ", false},
	}
	for _, c := range cases {
		_, err := r.CreateAPIKey(ctx, alice.ID, c.in)
		if c.ok && err != nil {
			t.Errorf("%s: unexpected error %v", c.name, err)
		}
		if !c.ok && !errors.Is(err, ErrInvalidUserInput) {
			t.Errorf("%s: want ErrInvalidUserInput, got %v", c.name, err)
		}
	}
}

func TestMySQLAPIKeyListAndRevokeAreScopedToTheOwner(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	ctx := context.Background()
	mustInit(t, r)
	alice := apiKeyTestUser(t, r, "key-alice", RoleMember)
	bob := apiKeyTestUser(t, r, "key-bob", RoleMember)

	mint := func(u User, name string) APIKeyCreated {
		k, err := r.CreateAPIKey(ctx, u.ID, name)
		if err != nil {
			t.Fatal(err)
		}
		return k
	}
	a1, a2 := mint(alice, "a1"), mint(alice, "a2")
	b1 := mint(bob, "b1")

	list, err := r.ListAPIKeys(ctx, alice.ID)
	if err != nil {
		t.Fatal(err)
	}
	// Newest first by id: created_at can tie within a millisecond, so the order must not depend on time.
	if len(list) != 2 || list[0].ID != a2.ID || list[1].ID != a1.ID {
		t.Fatalf("alice's list = %+v, want [%d %d]", list, a2.ID, a1.ID)
	}

	if err := r.RevokeAPIKey(ctx, alice.ID, b1.ID+100000); !errors.Is(err, ErrNotFound) {
		t.Fatalf("revoking an unknown key: want ErrNotFound, got %v", err)
	}
	if err := r.RevokeAPIKey(ctx, alice.ID, b1.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("revoking another user's key: want ErrNotFound, got %v", err)
	}
	if readAPIKeyRow(t, r, b1.ID).Revoked != nil {
		t.Fatal("another user's key must stay active")
	}
	if bobList, err := r.ListAPIKeys(ctx, bob.ID); err != nil || len(bobList) != 1 {
		t.Fatalf("bob's list = %+v, %v", bobList, err)
	}

	if err := r.RevokeAPIKey(ctx, alice.ID, a1.ID); err != nil {
		t.Fatal(err)
	}
	if readAPIKeyRow(t, r, a1.ID).Revoked == nil {
		t.Fatal("revoked_at must be set")
	}
	if err := r.RevokeAPIKey(ctx, alice.ID, a1.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second revoke: want ErrNotFound, got %v", err)
	}
	list, err = r.ListAPIKeys(ctx, alice.ID)
	if err != nil || len(list) != 1 || list[0].ID != a2.ID {
		t.Fatalf("after revoke list = %+v, %v", list, err)
	}
}

func TestMySQLUserByAPIKeyHash(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	ctx := context.Background()
	mustInit(t, r)
	admin := apiKeyTestUser(t, r, "key-admin", RoleAdmin)
	alice := apiKeyTestUser(t, r, "key-alice", RoleMember)

	k, err := r.CreateAPIKey(ctx, alice.ID, "k")
	if err != nil {
		t.Fatal(err)
	}
	// Another owner's key must resolve to that owner, not to alice.
	adminKey, err := r.CreateAPIKey(ctx, admin.ID, "admin-k")
	if err != nil {
		t.Fatal(err)
	}
	if au, ak, err := r.UserByAPIKeyHash(ctx, sha256Hex(adminKey.APIKey)); err != nil || au.ID != admin.ID || ak.ID != adminKey.ID {
		t.Fatalf("admin key lookup = %+v %+v %v", au, ak, err)
	}
	hash := sha256Hex(k.APIKey)
	u, key, err := r.UserByAPIKeyHash(ctx, hash)
	if err != nil || u.ID != alice.ID || key.ID != k.ID || u.Disabled {
		t.Fatalf("lookup = %+v %+v %v", u, key, err)
	}
	if _, _, err := r.UserByAPIKeyHash(ctx, sha256Hex("sbk_unknown")); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("unknown hash: want ErrUnauthorized, got %v", err)
	}

	// A disabled owner is still returned; the middleware rejects it. UpdateUser would revoke the key now,
	// so the flag is set directly to keep this lookup contract pinned.
	if _, err := r.DB.ExecContext(ctx, `UPDATE users SET disabled = 1 WHERE id = ?`, alice.ID); err != nil {
		t.Fatal(err)
	}
	u, _, err = r.UserByAPIKeyHash(ctx, hash)
	if err != nil || !u.Disabled {
		t.Fatalf("disabled owner lookup = %+v %v", u, err)
	}

	if err := r.RevokeAPIKey(ctx, alice.ID, k.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := r.UserByAPIKeyHash(ctx, hash); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("revoked key: want ErrUnauthorized, got %v", err)
	}
}

func TestMySQLTouchAPIKeyLastUsed(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	ctx := context.Background()
	mustInit(t, r)
	alice := apiKeyTestUser(t, r, "key-alice", RoleMember)

	k, err := r.CreateAPIKey(ctx, alice.ID, "k")
	if err != nil {
		t.Fatal(err)
	}
	if readAPIKeyRow(t, r, k.ID).LastUsed != nil {
		t.Fatal("last_used_at must start NULL")
	}
	// A second active key of the same owner must not be touched along with k.
	sibling, err := r.CreateAPIKey(ctx, alice.ID, "sibling")
	if err != nil {
		t.Fatal(err)
	}

	// Pass a fixed non-UTC time (zero nanoseconds) so the stored instant is compared exactly. The instant is right
	// only because the implementation's UTC() and the driver's loc=UTC conversion agree; either one alone is redundant.
	jst := time.FixedZone("JST", 9*3600)
	now := time.Date(2026, 1, 2, 12, 4, 5, 0, jst)
	if err := r.TouchAPIKeyLastUsed(ctx, k.ID, now); err != nil {
		t.Fatal(err)
	}
	lu := readAPIKeyRow(t, r, k.ID).LastUsed
	if lu == nil {
		t.Fatal("last_used_at not set")
	}
	if !lu.UTC().Equal(now.UTC()) {
		t.Fatalf("stored %v, want the same instant as %v", lu.UTC(), now.UTC())
	}
	if readAPIKeyRow(t, r, sibling.ID).LastUsed != nil {
		t.Fatal("touching one key must not update another active key")
	}

	// A revoked key is not touched, and no error is returned.
	k2, err := r.CreateAPIKey(ctx, alice.ID, "k2")
	if err != nil {
		t.Fatal(err)
	}
	if err := r.RevokeAPIKey(ctx, alice.ID, k2.ID); err != nil {
		t.Fatal(err)
	}
	if err := r.TouchAPIKeyLastUsed(ctx, k2.ID, now); err != nil {
		t.Fatalf("touching a revoked key must not error: %v", err)
	}
	if readAPIKeyRow(t, r, k2.ID).LastUsed != nil {
		t.Fatal("a revoked key must keep last_used_at NULL")
	}
}
