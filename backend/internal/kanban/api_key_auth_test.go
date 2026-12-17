package kanban

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func seedAPIKey(t *testing.T, repo *memoryRepo, userID int64, name string) (plaintext string, key APIKey) {
	t.Helper()
	created, err := repo.CreateAPIKey(t.Context(), userID, name)
	if err != nil {
		t.Fatal(err)
	}
	k := repo.apiKeys[created.ID]
	return created.APIKey, k
}

func requestWithAPIKey(h http.Handler, method, path, body, apiKey string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-Api-Key", apiKey)
	h.ServeHTTP(w, r)
	return w
}

func requestWithBearer(h http.Handler, method, path, body, token string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer "+token)
	h.ServeHTTP(w, r)
	return w
}

func TestAPIKeyXApiKeySucceedsAndTouchesLastUsed(t *testing.T) {
	repo := fresh()
	plain, key := seedAPIKey(t, repo, 1, "cli")
	h := NewHandler(repo)
	w := requestWithAPIKey(h, "GET", "/api/board", "", plain)
	if w.Code != 200 {
		t.Fatalf("status=%d body=%s", w.Code, w.Body)
	}
	updated := repo.apiKeys[key.ID]
	if updated.LastUsedAt == nil {
		t.Fatal("lastUsedAt must be set")
	}
}

func TestAPIKeyBearerSbkSucceeds(t *testing.T) {
	repo := fresh()
	plain, _ := seedAPIKey(t, repo, 1, "agent")
	h := NewHandler(repo)
	w := requestWithBearer(h, "GET", "/api/board", "", plain)
	if w.Code != 200 {
		t.Fatalf("status=%d body=%s", w.Code, w.Body)
	}
}

func TestAPIKeyNonSbkBearerFallsThroughToBasic(t *testing.T) {
	repo := fresh()
	h := NewHandler(repo)
	w := requestWithBearer(h, "GET", "/api/board", "", "not-an-api-key")
	if w.Code != 401 {
		t.Fatalf("non-sbk bearer alone want 401 got %d", w.Code)
	}
	w = httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/api/board", nil)
	r.Header.Set("Authorization", "Bearer oauth-token")
	r.SetBasicAuth("admin", "test-password")
	h.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatalf("non-sbk bearer + basic want 200 got %d %s", w.Code, w.Body)
	}
}

func TestAPIKeyRevokedAndUnknown401(t *testing.T) {
	repo := fresh()
	plain, key := seedAPIKey(t, repo, 1, "tmp")
	if err := repo.RevokeAPIKey(t.Context(), 1, key.ID); err != nil {
		t.Fatal(err)
	}
	h := NewHandler(repo)
	if w := requestWithAPIKey(h, "GET", "/api/board", "", plain); w.Code != 401 {
		t.Fatalf("revoked=%d", w.Code)
	}
	if w := requestWithAPIKey(h, "GET", "/api/board", "", "sbk_"+strings.Repeat("ab", 32)); w.Code != 401 {
		t.Fatalf("unknown=%d", w.Code)
	}
}

func TestAPIKeyDisabledUser401(t *testing.T) {
	repo := fresh()
	hash, _ := HashPassword("member-pass")
	repo.users = append(repo.users, User{ID: 2, LoginName: "mem", DisplayName: "mem", PasswordHash: hash, Role: RoleMember})
	repo.nextUserID = 3
	plain, _ := seedAPIKey(t, repo, 2, "mem-key")
	disabled := true
	if _, err := repo.UpdateUser(t.Context(), 2, UserPatch{Disabled: &disabled}, 1); err != nil {
		t.Fatal(err)
	}
	h := NewHandler(repo)
	if w := requestWithAPIKey(h, "GET", "/api/board", "", plain); w.Code != 401 {
		t.Fatalf("disabled=%d %s", w.Code, w.Body)
	}
}

func TestAPIKeySessionOptionalRevokedContinuesAnonymous(t *testing.T) {
	repo := fresh()
	plain, key := seedAPIKey(t, repo, 1, "tmp")
	_ = repo.RevokeAPIKey(t.Context(), 1, key.ID)
	pid := int64(1)
	item, err := repo.CreateItem(t.Context(), ItemInput{
		Title: "public", ColumnID: 1, ProjectID: &pid,
	})
	if err != nil {
		t.Fatal(err)
	}
	card := repo.cards[item.ID]
	card.ViewAccess = ViewAccessPublic
	repo.cards[item.ID] = card
	h := NewHandler(repo)
	w := requestWithAPIKey(h, "GET", "/api/items/"+strconv.FormatInt(item.ID, 10), "", plain)
	if w.Code != 200 {
		t.Fatalf("sessionOptional revoked key → anonymous: %d %s", w.Code, w.Body)
	}
}

func TestAPIKeyCookieWinsOverAPIKey(t *testing.T) {
	repo := fresh()
	plain, _ := seedAPIKey(t, repo, 1, "tmp")
	hash, _ := HashPassword("mem-pass")
	repo.users = append(repo.users, User{ID: 2, LoginName: "mem", DisplayName: "mem", PasswordHash: hash, Role: RoleMember})
	repo.putSession(Session{ID: "mem-sess", UserID: 2, ExpiresAt: time.Now().UTC().Add(time.Hour)})
	h := NewHandler(repo)
	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/api/auth/me", nil)
	r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: "mem-sess"})
	r.Header.Set("X-Api-Key", plain)
	h.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatalf("me=%d", w.Code)
	}
	var body UserPublic
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.LoginName != "mem" {
		t.Fatalf("cookie must win, got %q", body.LoginName)
	}
}

func TestAPIKeyAuditOmitsPlaintext(t *testing.T) {
	repo := fresh()
	plain, _ := seedAPIKey(t, repo, 1, "tmp")
	buf := withAuditLog(t)
	h := NewHandler(repo)
	_ = requestWithAPIKey(h, "GET", "/api/board", "", plain+"x")
	out := buf.String()
	if strings.Contains(out, plain) {
		t.Fatalf("audit must not contain plaintext key: %s", out)
	}
	if !strings.Contains(out, `"auth_method":"api_key"`) {
		t.Fatalf("want api_key audit: %s", out)
	}
}

func TestAPIKeyRateLimitSeparateFromLogin(t *testing.T) {
	repo := fresh()
	plain, _ := seedAPIKey(t, repo, 1, "tmp")
	h := NewHandler(repo)
	for i := 0; i < loginFailureLimit; i++ {
		if w := requestWithAPIKey(h, "GET", "/api/board", "", plain+"bad"); w.Code != 401 {
			t.Fatalf("fail %d: %d", i+1, w.Code)
		}
	}
	// API key locked for this IP/prefix — correct key still rejected via middleware anonymous→401
	if w := requestWithAPIKey(h, "GET", "/api/board", "", plain); w.Code != 401 {
		t.Fatalf("api key locked want 401 got %d", w.Code)
	}
	// Form login must still work (separate counters).
	w := requestAnon(h, "POST", "/api/auth/login", `{"loginName":"admin","password":"test-password"}`)
	if w.Code != 200 {
		t.Fatalf("login must not be locked by api_key failures: %d %s", w.Code, w.Body)
	}
}

func TestAPIKeysCRUDCookieOnly(t *testing.T) {
	repo := fresh()
	plain, _ := seedAPIKey(t, repo, 1, "existing")
	h := NewHandler(repo)

	if w := requestWithAPIKey(h, "GET", "/api/users/me/api-keys", "", plain); w.Code != 401 {
		t.Fatalf("list with api key=%d", w.Code)
	}
	if w := requestWithBasic(h, "GET", "/api/users/me/api-keys", "", "admin", "test-password"); w.Code != 401 {
		t.Fatalf("list with basic=%d", w.Code)
	}
	w := request(h, "GET", "/api/users/me/api-keys", "")
	if w.Code != 200 {
		t.Fatalf("list cookie=%d %s", w.Code, w.Body)
	}
	var listed []APIKeyPublic
	if err := json.Unmarshal(w.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	if len(listed) != 1 || listed[0].Name != "existing" {
		t.Fatalf("listed=%+v", listed)
	}

	buf := withAuditLog(t)
	w = request(h, "POST", "/api/users/me/api-keys", `{"name":"new-key"}`)
	if w.Code != 201 {
		t.Fatalf("create=%d %s", w.Code, w.Body)
	}
	var created APIKeyCreated
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.APIKey == "" || !strings.HasPrefix(created.APIKey, "sbk_") {
		t.Fatalf("plaintext missing: %+v", created)
	}
	createOut := buf.String()
	if countAuditEvent(createOut, "api_key.create", "success") != 1 {
		t.Fatalf("want api_key.create: %s", createOut)
	}
	if strings.Contains(createOut, created.APIKey) {
		t.Fatalf("create audit must not contain plaintext: %s", createOut)
	}
	if !strings.Contains(createOut, `"key_prefix":"`+created.KeyPrefix+`"`) {
		t.Fatalf("create audit key_prefix: %s", createOut)
	}

	w = request(h, "GET", "/api/users/me/api-keys", "")
	_ = json.Unmarshal(w.Body.Bytes(), &listed)
	if len(listed) != 2 {
		t.Fatalf("after create listed=%d", len(listed))
	}

	idPath := "/api/users/me/api-keys/" + strconv.FormatInt(created.ID, 10)
	if w := requestWithAPIKey(h, "DELETE", idPath, "", plain); w.Code != 401 {
		t.Fatalf("delete with api key=%d", w.Code)
	}
	buf = withAuditLog(t)
	if w := request(h, "DELETE", idPath, ""); w.Code != 204 {
		t.Fatalf("delete=%d", w.Code)
	}
	revokeOut := buf.String()
	if countAuditEvent(revokeOut, "api_key.revoke", "success") != 1 {
		t.Fatalf("want api_key.revoke: %s", revokeOut)
	}
	if strings.Contains(revokeOut, created.APIKey) {
		t.Fatalf("revoke audit must not contain plaintext: %s", revokeOut)
	}
	w = request(h, "GET", "/api/users/me/api-keys", "")
	_ = json.Unmarshal(w.Body.Bytes(), &listed)
	if len(listed) != 1 {
		t.Fatalf("after revoke listed=%d", len(listed))
	}
}

// credentialChangeFixture sets up an admin (id 1, with a key) and a member (with a key) on the memory repo.
func credentialChangeFixture(t *testing.T) (h http.Handler, adminKey, memberKey string, member User) {
	t.Helper()
	repo := fresh()
	member, err := repo.CreateUser(t.Context(), UserCreateInput{
		LoginName: "key-member", Password: "password1", DisplayName: "M", Role: RoleMember,
	})
	if err != nil {
		t.Fatal(err)
	}
	adminKey, _ = seedAPIKey(t, repo, 1, "admin-cli")
	memberKey, _ = seedAPIKey(t, repo, member.ID, "member-cli")
	h = NewHandler(repo)
	for name, k := range map[string]string{"admin": adminKey, "member": memberKey} {
		if w := requestWithAPIKey(h, "GET", "/api/board", "", k); w.Code != 200 {
			t.Fatalf("%s key before the change: %d %s", name, w.Code, w.Body)
		}
	}
	return h, adminKey, memberKey, member
}

func wantKeyRejected(t *testing.T, h http.Handler, key, what string) {
	t.Helper()
	if w := requestWithAPIKey(h, "GET", "/api/board", "", key); w.Code != 401 {
		t.Fatalf("%s: key must be rejected, got %d", what, w.Code)
	}
}

func wantKeyAccepted(t *testing.T, h http.Handler, key, what string) {
	t.Helper()
	if w := requestWithAPIKey(h, "GET", "/api/board", "", key); w.Code != 200 {
		t.Fatalf("%s: key must still work, got %d", what, w.Code)
	}
}

func TestAPIKeysAreRevokedByChangePassword(t *testing.T) {
	h, adminKey, memberKey, _ := credentialChangeFixture(t)
	w := request(h, "POST", "/api/auth/change-password", `{"currentPassword":"test-password","newPassword":"changed99"}`)
	if w.Code != 200 {
		t.Fatalf("change-password: %d %s", w.Code, w.Body)
	}
	wantKeyRejected(t, h, adminKey, "after change-password")
	wantKeyAccepted(t, h, memberKey, "another user's key")
}

func TestAPIKeysAreRevokedByLogoutAll(t *testing.T) {
	h, adminKey, memberKey, _ := credentialChangeFixture(t)
	if w := request(h, "POST", "/api/auth/logout-all", ""); w.Code != 204 {
		t.Fatalf("logout-all: %d %s", w.Code, w.Body)
	}
	wantKeyRejected(t, h, adminKey, "after logout-all")
	wantKeyAccepted(t, h, memberKey, "another user's key")
}

func TestAPIKeysAreRevokedByAnAdminPasswordReset(t *testing.T) {
	h, adminKey, memberKey, member := credentialChangeFixture(t)
	path := "/api/users/" + strconv.FormatInt(member.ID, 10)
	if w := request(h, "PATCH", path, `{"password":"resetpass1"}`); w.Code != 200 {
		t.Fatalf("admin reset: %d %s", w.Code, w.Body)
	}
	wantKeyRejected(t, h, memberKey, "after the admin reset the member's password")
	wantKeyAccepted(t, h, adminKey, "the admin's own key")
}

func TestAPIKeysSurviveAnUpdateThatTouchesNoCredential(t *testing.T) {
	h, _, memberKey, member := credentialChangeFixture(t)
	path := "/api/users/" + strconv.FormatInt(member.ID, 10)
	if w := request(h, "PATCH", path, `{"displayName":"Renamed"}`); w.Code != 200 {
		t.Fatalf("rename: %d %s", w.Code, w.Body)
	}
	wantKeyAccepted(t, h, memberKey, "after a rename")
}

func TestAPIKeysStayRevokedAfterDisablingAndEnablingAgain(t *testing.T) {
	h, _, memberKey, member := credentialChangeFixture(t)
	path := "/api/users/" + strconv.FormatInt(member.ID, 10)
	if w := request(h, "PATCH", path, `{"disabled":true}`); w.Code != 200 {
		t.Fatalf("disable: %d %s", w.Code, w.Body)
	}
	if w := request(h, "PATCH", path, `{"disabled":false}`); w.Code != 200 {
		t.Fatalf("enable: %d %s", w.Code, w.Body)
	}
	wantKeyRejected(t, h, memberKey, "after disable then enable")
}

func TestAPIKeysAreRevokedWhenAnAdminChangesTheirOwnPassword(t *testing.T) {
	h, adminKey, memberKey, _ := credentialChangeFixture(t)
	w := request(h, "PATCH", "/api/users/1", `{"password":"adminnew1","currentPassword":"test-password"}`)
	if w.Code != 200 {
		t.Fatalf("self patch: %d %s", w.Code, w.Body)
	}
	wantKeyRejected(t, h, adminKey, "after the admin changed their own password")
	wantKeyAccepted(t, h, memberKey, "another user's key")
}

func TestAPIKeyUsedForASelfPasswordPatchIsRevokedToo(t *testing.T) {
	h, adminKey, _, _ := credentialChangeFixture(t)
	w := requestWithAPIKey(h, "PATCH", "/api/users/1", `{"password":"adminnew1","currentPassword":"test-password"}`, adminKey)
	if w.Code != 200 {
		t.Fatalf("self patch with the key: %d %s", w.Code, w.Body)
	}
	wantKeyRejected(t, h, adminKey, "the key that made the request")
}
