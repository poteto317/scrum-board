package kanban

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestSessionIDHashRoundTripMemory(t *testing.T) {
	repo := fresh()
	now := time.Now().UTC()
	sess, err := repo.CreateSession(t.Context(), 1, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := repo.sessions[sess.ID]; ok {
		t.Fatal("raw session id must not be the map key")
	}
	if _, ok := repo.sessions[sessionIDHash(sess.ID)]; !ok {
		t.Fatal("expected hashed key")
	}
	if _, err := repo.UserBySessionID(t.Context(), sess.ID, now); err != nil {
		t.Fatalf("raw cookie lookup: %v", err)
	}
	if _, err := repo.UserBySessionID(t.Context(), sessionIDHash(sess.ID), now); err == nil {
		t.Fatal("hash string as cookie must not authenticate")
	}
	other := strings.Repeat("a", 64)
	if _, err := repo.UserBySessionID(t.Context(), other, now); err == nil {
		t.Fatal("other valid-length raw must not authenticate")
	}
	if err := repo.DeleteSession(t.Context(), sess.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.UserBySessionID(t.Context(), sess.ID, now); err == nil {
		t.Fatal("deleted session must not authenticate")
	}
}

func TestPurgeExpiredSessionsBoundary(t *testing.T) {
	repo := fresh()
	now := time.Now().UTC()
	repo.putSession(Session{ID: "alive", UserID: 1, ExpiresAt: now.Add(time.Hour), CreatedAt: now})
	repo.putSession(Session{ID: "edge", UserID: 1, ExpiresAt: now, CreatedAt: now})
	repo.putSession(Session{ID: "dead", UserID: 1, ExpiresAt: now.Add(-time.Minute), CreatedAt: now})
	n, err := repo.PurgeExpiredSessions(t.Context(), now)
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("purged=%d want 2", n)
	}
	if _, err := repo.UserBySessionID(t.Context(), "alive", now); err != nil {
		t.Fatalf("alive: %v", err)
	}
	if _, err := repo.UserBySessionID(t.Context(), "edge", now); err == nil {
		t.Fatal("expires_at == now must be purged")
	}
}

func TestDeleteSessionsForUserIgnoresHash(t *testing.T) {
	repo := fresh()
	now := time.Now().UTC()
	s1, err := repo.CreateSession(t.Context(), 1, now)
	if err != nil {
		t.Fatal(err)
	}
	member, err := repo.CreateUser(t.Context(), UserCreateInput{
		LoginName: "sess-mem", Password: "password1", DisplayName: "M", Role: RoleMember,
	})
	if err != nil {
		t.Fatal(err)
	}
	s2, err := repo.CreateSession(t.Context(), member.ID, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.DeleteSessionsForUser(t.Context(), member.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.UserBySessionID(t.Context(), s2.ID, now); err == nil {
		t.Fatal("member sessions cleared")
	}
	if _, err := repo.UserBySessionID(t.Context(), s1.ID, now); err != nil {
		t.Fatalf("admin session kept: %v", err)
	}
}

func TestSessionsPurgeAPI(t *testing.T) {
	repo := fresh()
	h := NewHandler(repo)
	now := time.Now().UTC()
	repo.putSession(Session{ID: "old", UserID: 1, ExpiresAt: now.Add(-time.Hour), CreatedAt: now})
	w := requestScheduler(h, "POST", "/api/sessions/purge", "{}")
	if w.Code != 200 {
		t.Fatalf("code=%d body=%s", w.Code, w.Body)
	}
	var body map[string]int64
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["purged"] < 1 {
		t.Fatalf("purged=%v", body)
	}
}

func TestLoginPurgesExpiredSessions(t *testing.T) {
	repo := fresh()
	h := NewHandler(repo)
	now := time.Now().UTC()
	repo.putSession(Session{ID: "stale", UserID: 1, ExpiresAt: now.Add(-time.Hour), CreatedAt: now})
	w := requestAnon(h, "POST", "/api/auth/login", `{"loginName":"admin","password":"test-password"}`)
	if w.Code != 200 {
		t.Fatalf("login=%d %s", w.Code, w.Body)
	}
	if _, ok := repo.sessions[sessionIDHash("stale")]; ok {
		t.Fatal("login must opportunistically purge expired sessions")
	}
}
