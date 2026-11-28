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

func TestChangeOwnPasswordMemory(t *testing.T) {
	repo := fresh()
	now := time.Now().UTC()
	oldSess, err := repo.CreateSession(t.Context(), 1, now)
	if err != nil {
		t.Fatal(err)
	}
	member, err := repo.CreateUser(t.Context(), UserCreateInput{
		LoginName: "pw-mem", Password: "password1", DisplayName: "M", Role: RoleMember,
	})
	if err != nil {
		t.Fatal(err)
	}
	otherSess, err := repo.CreateSession(t.Context(), member.ID, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.ChangeOwnPassword(t.Context(), 1, "wrong-password", "newpass12", now); err == nil || err != ErrCurrentPassword {
		t.Fatalf("want ErrCurrentPassword, got %v", err)
	}
	if _, err := repo.UserBySessionID(t.Context(), oldSess.ID, now); err != nil {
		t.Fatal("wrong current must leave sessions")
	}
	updated, err := repo.ChangeOwnPassword(t.Context(), 1, "test-password", "newpass12", now)
	if err != nil {
		t.Fatal(err)
	}
	if !updated.UpdatedAt.Equal(now) {
		t.Fatalf("UpdatedAt=%v want %v", updated.UpdatedAt, now)
	}
	if _, err := repo.UserBySessionID(t.Context(), oldSess.ID, now); err == nil {
		t.Fatal("old session must be cleared")
	}
	if _, err := repo.UserBySessionID(t.Context(), otherSess.ID, now); err != nil {
		t.Fatalf("other user session: %v", err)
	}
	sess, err := repo.CreateSession(t.Context(), 1, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.UserBySessionID(t.Context(), sess.ID, now); err != nil {
		t.Fatal(err)
	}
	// same new as current after change
	if _, err := repo.ChangeOwnPassword(t.Context(), 1, "newpass12", "newpass12", now); err != nil {
		t.Fatal(err)
	}
}

func TestChangePasswordAPI(t *testing.T) {
	repo := fresh()
	h := NewHandler(repo)
	now := time.Now().UTC()
	old := Session{ID: "old-pw-sess", UserID: 1, ExpiresAt: now.Add(time.Hour), CreatedAt: now}
	repo.putSession(old)

	w := requestWithCookie(h, "POST", "/api/auth/change-password",
		`{"currentPassword":"test-password","newPassword":"changed99"}`, old.ID)
	if w.Code != 200 {
		t.Fatalf("code=%d body=%s", w.Code, w.Body)
	}
	var pub UserPublic
	if err := json.Unmarshal(w.Body.Bytes(), &pub); err != nil {
		t.Fatal(err)
	}
	if pub.LoginName != "admin" {
		t.Fatalf("user=%+v", pub)
	}
	newCookie := ""
	for _, c := range w.Result().Cookies() {
		if c.Name == SessionCookieName {
			newCookie = c.Value
		}
	}
	if newCookie == "" || newCookie == old.ID {
		t.Fatalf("want new cookie, got %q", newCookie)
	}
	if w := requestWithCookie(h, "GET", "/api/auth/me", "", old.ID); w.Code != 401 {
		t.Fatalf("old cookie code=%d", w.Code)
	}
	if w := requestWithCookie(h, "GET", "/api/auth/me", "", newCookie); w.Code != 200 {
		t.Fatalf("new cookie code=%d", w.Code)
	}

	bad := requestWithCookie(h, "POST", "/api/auth/change-password",
		`{"currentPassword":"nope","newPassword":"changed99"}`, newCookie)
	if bad.Code != 401 || !strings.Contains(bad.Body.String(), msgCurrentPassword) {
		t.Fatalf("wrong current: %d %s", bad.Code, bad.Body)
	}
	if w := requestWithCookie(h, "GET", "/api/auth/me", "", newCookie); w.Code != 200 {
		t.Fatalf("wrong current must leave session: %d", w.Code)
	}
	empty := requestWithCookie(h, "POST", "/api/auth/change-password",
		`{"currentPassword":"","newPassword":"changed99"}`, newCookie)
	if empty.Code != 400 {
		t.Fatalf("empty current: %d %s", empty.Code, empty.Body)
	}
	basicOnly := requestWithBasic(h, "POST", "/api/auth/change-password",
		`{"currentPassword":"changed99","newPassword":"again1234"}`, "admin", "changed99")
	if basicOnly.Code != 401 || !strings.Contains(basicOnly.Body.String(), msgLoginRequired) {
		t.Fatalf("basic only: %d %s", basicOnly.Code, basicOnly.Body)
	}
}

func TestPatchUserSelfPasswordRequiresCurrent(t *testing.T) {
	repo := fresh()
	h := NewHandler(repo)
	body := `{"password":"adminnew1"}`
	w := requestWithCookie(h, "PATCH", "/api/users/1", body, HandlerTestSessionID)
	if w.Code != 401 || !strings.Contains(w.Body.String(), msgCurrentPassword) {
		t.Fatalf("missing current: %d %s", w.Code, w.Body)
	}
	okBody := `{"password":"adminnew1","currentPassword":"test-password"}`
	w = requestWithCookie(h, "PATCH", "/api/users/1", okBody, HandlerTestSessionID)
	if w.Code != 200 {
		t.Fatalf("self patch: %d %s", w.Code, w.Body)
	}
	if w := requestWithCookie(h, "GET", "/api/auth/me", "", HandlerTestSessionID); w.Code != 401 {
		t.Fatalf("old admin session after self patch: %d", w.Code)
	}
	var newCookie string
	for _, c := range w.Result().Cookies() {
		if c.Name == SessionCookieName {
			newCookie = c.Value
		}
	}
	if newCookie == "" {
		t.Fatal("want Set-Cookie on self password patch")
	}
	if w := requestWithCookie(h, "GET", "/api/auth/me", "", newCookie); w.Code != 200 {
		t.Fatalf("new cookie after self patch: %d", w.Code)
	}
}

func TestPatchOtherUserPasswordClearsSessionsNoCookie(t *testing.T) {
	repo := fresh()
	h := NewHandler(repo)
	now := time.Now().UTC()
	member, err := repo.CreateUser(t.Context(), UserCreateInput{
		LoginName: "reset-me", Password: "password1", DisplayName: "M", Role: RoleMember,
	})
	if err != nil {
		t.Fatal(err)
	}
	sess, err := repo.CreateSession(t.Context(), member.ID, now)
	if err != nil {
		t.Fatal(err)
	}
	body := `{"password":"resetpass1","currentPassword":"ignored"}`
	w := requestWithCookie(h, "PATCH", "/api/users/"+strconv.FormatInt(member.ID, 10), body, HandlerTestSessionID)
	if w.Code != 200 {
		t.Fatalf("admin reset: %d %s", w.Code, w.Body)
	}
	for _, c := range w.Result().Cookies() {
		if c.Name == SessionCookieName {
			t.Fatalf("admin reset must not Set-Cookie, got %q", c.Value)
		}
	}
	if _, err := repo.UserBySessionID(t.Context(), sess.ID, now); err == nil {
		t.Fatal("member session must be cleared")
	}
	if w := requestWithCookie(h, "GET", "/api/auth/me", "", HandlerTestSessionID); w.Code != 200 {
		t.Fatalf("admin session must remain: %d", w.Code)
	}
}

func TestChangePasswordRejectsEdgeBasicPassword(t *testing.T) {
	t.Setenv("AUTH_PASSWORD", "edge-secret")
	repo := fresh()
	h := NewHandler(repo)
	w := requestWithCookie(h, "POST", "/api/auth/change-password",
		`{"currentPassword":"test-password","newPassword":"edge-secret"}`, HandlerTestSessionID)
	if w.Code != 400 || !strings.Contains(w.Body.String(), msgPasswordEqualsEdgeBasic) {
		t.Fatalf("AUTH same: %d %s", w.Code, w.Body)
	}
}

func TestChangePasswordRateLimited(t *testing.T) {
	repo := fresh()
	h := NewHandler(repo, WithLoginAttemptLimiter(&recordingLimiter{allow: false}))
	w := requestWithCookie(h, "POST", "/api/auth/change-password",
		`{"currentPassword":"test-password","newPassword":"changed99"}`, HandlerTestSessionID)
	if w.Code != 429 || !strings.Contains(w.Body.String(), msgLoginRateLimited) {
		t.Fatalf("locked change-password: %d %s", w.Code, w.Body)
	}
}

func TestPatchUserSelfPasswordRejectsMixedFields(t *testing.T) {
	repo := fresh()
	h := NewHandler(repo)
	body := `{"password":"adminnew2","currentPassword":"test-password","displayName":"Admin Renamed"}`
	w := requestWithCookie(h, "PATCH", "/api/users/1", body, HandlerTestSessionID)
	if w.Code != 400 {
		t.Fatalf("mixed self patch: %d %s", w.Code, w.Body)
	}
	if w := requestWithCookie(h, "GET", "/api/auth/me", "", HandlerTestSessionID); w.Code != 200 {
		t.Fatalf("session must remain after rejected mixed patch: %d", w.Code)
	}
}

func TestMemberChangePasswordAPI(t *testing.T) {
	repo := fresh()
	h := NewHandler(repo)
	now := time.Now().UTC()
	member, err := repo.CreateUser(t.Context(), UserCreateInput{
		LoginName: "pw-member", Password: "password1", DisplayName: "M", Role: RoleMember,
	})
	if err != nil {
		t.Fatal(err)
	}
	sess, err := repo.CreateSession(t.Context(), member.ID, now)
	if err != nil {
		t.Fatal(err)
	}
	denied := requestWithCookie(h, "PATCH", "/api/users/"+strconv.FormatInt(member.ID, 10),
		`{"password":"membernew1","currentPassword":"password1"}`, sess.ID)
	if denied.Code != 403 {
		t.Fatalf("member self PATCH password: %d %s", denied.Code, denied.Body)
	}
	w := requestWithCookie(h, "POST", "/api/auth/change-password",
		`{"currentPassword":"password1","newPassword":"membernew1"}`, sess.ID)
	if w.Code != 200 {
		t.Fatalf("member change: %d %s", w.Code, w.Body)
	}
	if w := requestWithCookie(h, "GET", "/api/auth/me", "", sess.ID); w.Code != 401 {
		t.Fatalf("old member cookie: %d", w.Code)
	}
}

func cookieReqIP(h http.Handler, method, path, body, sessionID, ip string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-Real-IP", ip)
	if sessionID != "" {
		r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: sessionID})
	}
	h.ServeHTTP(w, r)
	return w
}

func TestChangePasswordSharesLoginLimiter(t *testing.T) {
	repo := fresh()
	h := NewHandler(repo, WithLoginAttemptLimiter(NewMemoryLoginAttemptLimiter()))
	const ip = "203.0.113.50"
	for i := 0; i < loginFailureLimit; i++ {
		w := cookieReqIP(h, "POST", "/api/auth/change-password",
			`{"currentPassword":"wrong","newPassword":"changed99"}`, HandlerTestSessionID, ip)
		if w.Code != 401 {
			t.Fatalf("fail %d: %d %s", i, w.Code, w.Body)
		}
	}
	locked := cookieReqIP(h, "POST", "/api/auth/change-password",
		`{"currentPassword":"test-password","newPassword":"changed99"}`, HandlerTestSessionID, ip)
	if locked.Code != 429 {
		t.Fatalf("change-password lock: %d %s", locked.Code, locked.Body)
	}
	login := formLoginReq(h, "admin", "test-password", ip)
	if login.Code != 429 {
		t.Fatalf("login must share lock: %d %s", login.Code, login.Body)
	}
}

func TestPatchUserSelfPasswordWrongCurrentRates(t *testing.T) {
	repo := fresh()
	h := NewHandler(repo, WithLoginAttemptLimiter(NewMemoryLoginAttemptLimiter()))
	for i := 0; i < loginFailureLimit; i++ {
		w := requestWithCookie(h, "PATCH", "/api/users/1",
			`{"password":"adminnew1","currentPassword":"nope"}`, HandlerTestSessionID)
		if w.Code != 401 {
			t.Fatalf("fail %d: %d %s", i, w.Code, w.Body)
		}
	}
	locked := requestWithCookie(h, "PATCH", "/api/users/1",
		`{"password":"adminnew1","currentPassword":"test-password"}`, HandlerTestSessionID)
	if locked.Code != 429 {
		t.Fatalf("self patch lock: %d %s", locked.Code, locked.Body)
	}
}

func TestChangeOwnPasswordMySQL(t *testing.T) {
	db := mysqlTestDB(t, "chg-pw")
	ctx := t.Context()
	r := MySQLRepository{DB: db}
	dropUsersTables(t, db)
	if err := r.InitializeUsers(ctx); err != nil {
		t.Fatal(err)
	}
	if err := r.InitializeSessions(ctx); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	u, err := r.CreateUser(ctx, UserCreateInput{
		LoginName: "mysql-pw", Password: "password1", DisplayName: "M", Role: RoleMember,
	})
	if err != nil {
		t.Fatal(err)
	}
	sess, err := r.CreateSession(ctx, u.ID, now)
	if err != nil {
		t.Fatal(err)
	}
	updated, err := r.ChangeOwnPassword(ctx, u.ID, "password1", "password2", now)
	if err != nil {
		t.Fatal(err)
	}
	if updated.UpdatedAt.Before(now) {
		t.Fatalf("updated_at=%v want >= %v", updated.UpdatedAt, now)
	}
	if _, err := r.UserBySessionID(ctx, sess.ID, now); err == nil {
		t.Fatal("session must be cleared")
	}
	if !CheckPassword(updated.PasswordHash, "password2") {
		t.Fatal("hash must match new password")
	}
}
