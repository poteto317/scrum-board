package kanban

import (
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


