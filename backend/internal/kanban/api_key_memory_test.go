package kanban

import (
	"strings"
	"testing"
)

// Memory-repo coverage for API key CRUD / lookup. MySQL integration tests for
// user_api_keys are omitted here (heavy DB setup); these exercise the same
// Repository contract via memoryRepo.

func TestMemoryAPIKeyCreateListRevokeAndLookup(t *testing.T) {
	repo := fresh()

	created, err := repo.CreateAPIKey(t.Context(), 1, "cli")
	if err != nil {
		t.Fatal(err)
	}
	if created.ID < 1 || created.APIKey == "" || created.KeyPrefix == "" {
		t.Fatalf("created=%+v", created)
	}
	if _, err := repo.CreateAPIKey(t.Context(), 1, "  "); err != ErrInvalidUserInput {
		t.Fatalf("empty name: %v", err)
	}

	listed, err := repo.ListAPIKeys(t.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != 1 || listed[0].ID != created.ID || listed[0].KeyHash == "" {
		t.Fatalf("listed=%+v", listed)
	}

	u, k, err := repo.UserByAPIKeyHash(t.Context(), hashAPIKeyPlaintext(created.APIKey))
	if err != nil {
		t.Fatal(err)
	}
	if u.ID != 1 || k.ID != created.ID {
		t.Fatalf("lookup user=%+v key=%+v", u, k)
	}
	if _, _, err := repo.UserByAPIKeyHash(t.Context(), hashAPIKeyPlaintext("sbk_"+strings.Repeat("00", 32))); err != ErrUnauthorized {
		t.Fatalf("unknown hash: %v", err)
	}

	if err := repo.RevokeAPIKey(t.Context(), 1, created.ID); err != nil {
		t.Fatal(err)
	}
	listed, err = repo.ListAPIKeys(t.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != 0 {
		t.Fatalf("after revoke listed=%+v", listed)
	}
	if _, _, err := repo.UserByAPIKeyHash(t.Context(), hashAPIKeyPlaintext(created.APIKey)); err != ErrUnauthorized {
		t.Fatalf("revoked lookup: %v", err)
	}
	if err := repo.RevokeAPIKey(t.Context(), 1, created.ID); err != ErrNotFound {
		t.Fatalf("double revoke: %v", err)
	}
}
