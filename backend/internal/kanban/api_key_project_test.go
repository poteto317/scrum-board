package kanban

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestProjectAPIKeyIssuance(t *testing.T) {
	repo := fresh()
	h := NewHandler(repo)
	const path = "/api/users/me/api-keys"
	const body = `{"name":"cli"}`
	for _, tc := range []struct {
		suffix, body string
		status       int
	}{
		{"", `{"name":"cli","projectId":1}`, 400},
		{"?projectId=1", body, 400},
		{"/projects/0", body, 400},
		{"/projects/999", body, 404},
	} {
		if w := request(h, "POST", path+tc.suffix, tc.body); w.Code != tc.status || len(repo.apiKeys) != 0 {
			t.Fatalf("%s: %d %s", tc.suffix, w.Code, w.Body)
		}
	}
	w := request(h, "POST", path+"/projects/1", body)
	var created APIKeyCreated
	if w.Code != 201 || json.Unmarshal(w.Body.Bytes(), &created) != nil || created.ProjectID != 1 || !strings.HasPrefix(created.APIKey, "sbk_p_") {
		t.Fatalf("create status=%d", w.Code)
	}
	if _, _, err := repo.UserByAPIKeyHash(t.Context(), sha256Hex(created.APIKey)); err != ErrUnauthorized {
		t.Fatalf("legacy lookup: %v", err)
	}
	repo.projects = nil
	if _, _, err := repo.UserByAPIKeyHash(t.Context(), hashAPIKeyPlaintext(created.APIKey)); err != ErrUnauthorized {
		t.Fatalf("deleted project: %v", err)
	}
	w = request(h, "GET", path, "")
	var list []APIKeyPublic
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &list) != nil || len(list) != 1 || list[0].ProjectID != 1 || strings.Contains(w.Body.String(), created.APIKey) {
		t.Fatal("list must retain scope and omit secret")
	}
}

func TestMySQLProjectAPIKeyLifecycle(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	mustInit(t, r)
	ctx := t.Context()
	u := apiKeyTestUser(t, r, "key-project", RoleMember)
	p, err := r.CreateProject(withUser(ctx, u), "API key scope")
	if err != nil {
		t.Fatal(err)
	}
	created, err := r.CreateProjectAPIKey(ctx, u.ID, p.ID, "cli")
	if err != nil {
		t.Fatal(err)
	}
	hash := hashAPIKeyPlaintext(created.APIKey)
	if _, _, err := r.UserByAPIKeyHash(ctx, sha256Hex(created.APIKey)); err != ErrUnauthorized {
		t.Fatalf("legacy lookup: %v", err)
	}
	if _, k, err := r.UserByAPIKeyHash(ctx, hash); err != nil || k.ProjectID != p.ID {
		t.Fatalf("lookup scope=%d err=%v", k.ProjectID, err)
	}
	if list, err := r.ListAPIKeys(ctx, u.ID); err != nil || len(list) != 1 || list[0].ProjectID != p.ID {
		t.Fatalf("list: %v", err)
	}
	if err := r.RevokeAPIKey(ctx, u.ID, created.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := r.UserByAPIKeyHash(ctx, hash); err != ErrUnauthorized {
		t.Fatalf("revoked lookup: %v", err)
	}
}

// Simulate the schema and a populated key row from before project scoping.
func TestMySQLProjectKeyMigration(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	mustInit(t, r)
	ctx := t.Context()
	u := apiKeyTestUser(t, r, "legacy-key", RoleMember)
	existing, err := r.CreateAPIKey(ctx, u.ID, "existing")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = r.DB.ExecContext(ctx, "ALTER TABLE user_api_keys DROP COLUMN project_id"); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err = r.InitializeUserAPIKeys(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if _, k, err := r.UserByAPIKeyHash(ctx, sha256Hex(existing.APIKey)); err != nil || k.ID != existing.ID || k.ProjectID != 0 {
		t.Fatalf("legacy scope %d: %v", k.ProjectID, err)
	}
}
