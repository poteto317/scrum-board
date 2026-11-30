package kanban

import (
	"encoding/json"
	"strconv"
	"testing"
	"time"
)

func TestSecurityAuditListAdminOnly(t *testing.T) {
	repo := fresh()
	member, err := repo.CreateUser(t.Context(), UserCreateInput{
		LoginName: "mem-audit", Password: "password1", DisplayName: "Mem", Role: RoleMember,
	})
	if err != nil {
		t.Fatal(err)
	}
	memberSess, err := repo.CreateSession(t.Context(), member.ID, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	h := NewHandler(repo)
	w := requestWithCookie(h, "GET", "/api/security-audit", "", memberSess.ID)
	if w.Code != 403 {
		t.Fatalf("member want 403 got=%d", w.Code)
	}
	w = request(h, "GET", "/api/security-audit", "")
	if w.Code != 200 {
		t.Fatalf("admin want 200 got=%d %s", w.Code, w.Body)
	}
	var body struct {
		Events []SecurityAuditEvent `json:"events"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Events == nil {
		t.Fatal("events must be non-nil slice")
	}
}

func TestSecurityAuditPasswordChangePersisted(t *testing.T) {
	repo := fresh()
	member, err := repo.CreateUser(t.Context(), UserCreateInput{
		LoginName: "mem-pw", Password: "password1", DisplayName: "Mem", Role: RoleMember,
	})
	if err != nil {
		t.Fatal(err)
	}
	sess, err := repo.CreateSession(t.Context(), member.ID, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	h := NewHandler(repo)
	w := requestWithCookie(h, "POST", "/api/auth/change-password",
		`{"currentPassword":"password1","newPassword":"password2"}`, sess.ID)
	if w.Code != 200 {
		t.Fatalf("change=%d %s", w.Code, w.Body)
	}
	events, err := repo.ListSecurityAuditEvents(t.Context(), 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 {
		t.Fatalf("want 1 event got=%d", len(events))
	}
	ev := events[0]
	if ev.Event != securityAuditEventPasswordChange || ev.Outcome != securityAuditOutcomeSuccess {
		t.Fatalf("event: %+v", ev)
	}
	if ev.ActorUserID != member.ID || ev.TargetUserID != member.ID {
		t.Fatalf("ids: actor=%d target=%d member=%d", ev.ActorUserID, ev.TargetUserID, member.ID)
	}
	if ev.ActorLoginName != "mem-pw" {
		t.Fatalf("login: %q", ev.ActorLoginName)
	}
}

func TestSecurityAuditAdminPasswordResetPersisted(t *testing.T) {
	repo := fresh()
	member, err := repo.CreateUser(t.Context(), UserCreateInput{
		LoginName: "reset-me", Password: "password1", DisplayName: "R", Role: RoleMember,
	})
	if err != nil {
		t.Fatal(err)
	}
	h := NewHandler(repo)
	w := request(h, "PATCH", "/api/users/"+strconv.FormatInt(member.ID, 10), `{"password":"newpass12"}`)
	if w.Code != 200 {
		t.Fatalf("patch=%d %s", w.Code, w.Body)
	}
	events, err := repo.ListSecurityAuditEvents(t.Context(), 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 {
		t.Fatalf("want 1 event got=%d", len(events))
	}
	ev := events[0]
	if ev.ActorUserID != 1 || ev.TargetUserID != member.ID {
		t.Fatalf("actor=%d target=%d", ev.ActorUserID, ev.TargetUserID)
	}
}