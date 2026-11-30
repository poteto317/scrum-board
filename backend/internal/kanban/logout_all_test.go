package kanban

import (
	"strings"
	"testing"
	"time"
)

func TestLogoutAllClearsEverySession(t *testing.T) {
	repo := fresh()
	h := NewHandler(repo)
	now := time.Now().UTC()
	sessA := Session{ID: "logout-all-a", UserID: 1, ExpiresAt: now.Add(time.Hour), CreatedAt: now}
	sessB := Session{ID: "logout-all-b", UserID: 1, ExpiresAt: now.Add(time.Hour), CreatedAt: now}
	repo.putSession(sessA)
	repo.putSession(sessB)

	w := requestWithCookie(h, "POST", "/api/auth/logout-all", "", sessA.ID)
	if w.Code != 204 {
		t.Fatalf("logout-all=%d %s", w.Code, w.Body)
	}
	if got := w.Header().Get("Clear-Site-Data"); got != `"cache"` {
		t.Fatalf("Clear-Site-Data=%q", got)
	}
	cl := findSessionCookie(w)
	if cl == nil || cl.MaxAge != -1 || cl.Value != "" {
		t.Fatalf("want cleared cookie, got %#v", cl)
	}
	if me := requestWithCookie(h, "GET", "/api/auth/me", "", sessA.ID); me.Code != 401 {
		t.Fatalf("sessA me=%d", me.Code)
	}
	if me := requestWithCookie(h, "GET", "/api/auth/me", "", sessB.ID); me.Code != 401 {
		t.Fatalf("sessB me=%d", me.Code)
	}
	if me := requestAnon(h, "GET", "/api/auth/me", ""); me.Code != 401 {
		t.Fatalf("no cookie me=%d", me.Code)
	}
}

func TestLogoutAllCookieOnly(t *testing.T) {
	repo := fresh()
	h := NewHandler(repo)
	now := time.Now().UTC()
	sess := Session{ID: "logout-all-cookie", UserID: 1, ExpiresAt: now.Add(time.Hour), CreatedAt: now}
	repo.putSession(sess)

	basicOnly := requestWithBasic(h, "POST", "/api/auth/logout-all", "", "admin", "test-password")
	if basicOnly.Code != 401 || !strings.Contains(basicOnly.Body.String(), msgLoginRequired) {
		t.Fatalf("basic only: %d %s", basicOnly.Code, basicOnly.Body)
	}
	noCookie := requestAnon(h, "POST", "/api/auth/logout-all", "")
	if noCookie.Code != 401 || !strings.Contains(noCookie.Body.String(), msgLoginRequired) {
		t.Fatalf("no cookie: %d %s", noCookie.Code, noCookie.Body)
	}
	if me := requestWithCookie(h, "GET", "/api/auth/me", "", sess.ID); me.Code != 200 {
		t.Fatalf("session must survive rejected logout-all: %d", me.Code)
	}
}

func TestLogoutAllOtherUserUnaffected(t *testing.T) {
	repo := fresh()
	now := time.Now().UTC()
	member, err := repo.CreateUser(t.Context(), UserCreateInput{
		LoginName: "other-lo", Password: "password1", DisplayName: "O", Role: RoleMember,
	})
	if err != nil {
		t.Fatal(err)
	}
	adminSess := Session{ID: "logout-all-admin", UserID: 1, ExpiresAt: now.Add(time.Hour), CreatedAt: now}
	otherSess := Session{ID: "logout-all-other", UserID: member.ID, ExpiresAt: now.Add(time.Hour), CreatedAt: now}
	repo.putSession(adminSess)
	repo.putSession(otherSess)
	h := NewHandler(repo)

	if w := requestWithCookie(h, "POST", "/api/auth/logout-all", "", adminSess.ID); w.Code != 204 {
		t.Fatalf("logout-all=%d", w.Code)
	}
	if me := requestWithCookie(h, "GET", "/api/auth/me", "", otherSess.ID); me.Code != 200 {
		t.Fatalf("other user session=%d", me.Code)
	}
}