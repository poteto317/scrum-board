package kanban

import (
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestSecurityAuditUserCreate(t *testing.T) {
	buf := withAuditLog(t)
	h := NewHandler(fresh())
	w := request(h, "POST", "/api/users", `{"loginName":"AuditUser","password":"secret-bob1","displayName":"A"}`)
	if w.Code != 201 {
		t.Fatalf("create=%d %s", w.Code, w.Body)
	}
	out := buf.String()
	if countAuditEvent(out, "user.create", "success") != 1 {
		t.Fatalf("want create: %s", out)
	}
	if !strings.Contains(out, `"login_name":"audituser"`) {
		t.Fatalf("login_name lower: %s", out)
	}
	if strings.Contains(out, "secret-bob1") {
		t.Fatal("password leaked")
	}
}

func TestSecurityAuditUserUpdateDiff(t *testing.T) {
	repo := fresh()
	bob, err := repo.CreateUser(t.Context(), UserCreateInput{
		LoginName: "bob", Password: "password1", DisplayName: "Bob", Role: RoleMember,
	})
	if err != nil {
		t.Fatal(err)
	}
	h := NewHandler(repo)
	path := "/api/users/" + strconv.FormatInt(bob.ID, 10)

	buf := withAuditLog(t)
	w := request(h, "PATCH", path, `{"displayName":"Bobby"}`)
	if w.Code != 200 {
		t.Fatalf("display=%d %s", w.Code, w.Body)
	}
	if countAuditEvent(buf.String(), "user.update", "success") != 0 {
		t.Fatalf("displayName-only must not audit: %s", buf.String())
	}

	buf = withAuditLog(t)
	w = request(h, "PATCH", path, `{"role":"member"}`)
	if w.Code != 200 {
		t.Fatalf("same role=%d %s", w.Code, w.Body)
	}
	if countAuditEvent(buf.String(), "user.update", "success") != 0 {
		t.Fatalf("same role must not audit: %s", buf.String())
	}

	buf = withAuditLog(t)
	w = request(h, "PATCH", path, `{"role":"admin"}`)
	if w.Code != 200 {
		t.Fatalf("role=%d %s", w.Code, w.Body)
	}
	out := buf.String()
	if countAuditEvent(out, "user.update", "success") != 1 {
		t.Fatalf("role change: %s", out)
	}
	if !strings.Contains(out, `"role_changed":true`) {
		t.Fatalf("role_changed: %s", out)
	}

	buf = withAuditLog(t)
	newPass := "new-pass-99"
	w = request(h, "PATCH", path, `{"password":"`+newPass+`"}`)
	if w.Code != 200 {
		t.Fatalf("password=%d %s", w.Code, w.Body)
	}
	out = buf.String()
	if countAuditEvent(out, "user.update", "success") != 1 {
		t.Fatalf("password reset: %s", out)
	}
	if !strings.Contains(out, `"password_changed":true`) {
		t.Fatalf("password_changed: %s", out)
	}
	if strings.Contains(out, newPass) {
		t.Fatal("password leaked")
	}

	buf = withAuditLog(t)
	w = request(h, "PATCH", path, `{"disabled":true}`)
	if w.Code != 200 {
		t.Fatalf("disable=%d %s", w.Code, w.Body)
	}
	out = buf.String()
	if countAuditEvent(out, "user.update", "success") != 1 || !strings.Contains(out, `"disabled_changed":true`) {
		t.Fatalf("disabled change: %s", out)
	}

	buf = withAuditLog(t)
	w = request(h, "PATCH", path, `{"disabled":true}`)
	if w.Code != 200 {
		t.Fatalf("same disabled=%d %s", w.Code, w.Body)
	}
	if countAuditEvent(buf.String(), "user.update", "success") != 0 {
		t.Fatalf("same disabled must not audit: %s", buf.String())
	}

	buf = withAuditLog(t)
	w = request(h, "PATCH", path, `{"firebaseUid":"uid-audit-1"}`)
	if w.Code != 200 {
		t.Fatalf("firebaseUid=%d %s", w.Code, w.Body)
	}
	out = buf.String()
	if countAuditEvent(out, "user.update", "success") != 1 || !strings.Contains(out, `"firebase_uid_changed":true`) {
		t.Fatalf("firebaseUid change: %s", out)
	}

	buf = withAuditLog(t)
	w = request(h, "PATCH", path, `{"firebaseUid":"uid-audit-1"}`)
	if w.Code != 200 {
		t.Fatalf("same firebaseUid=%d %s", w.Code, w.Body)
	}
	if countAuditEvent(buf.String(), "user.update", "success") != 0 {
		t.Fatalf("same firebaseUid must not audit: %s", buf.String())
	}
}

func TestSecurityAuditUserUpdateFailureNoEvent(t *testing.T) {
	repo := fresh()
	bob, err := repo.CreateUser(t.Context(), UserCreateInput{
		LoginName: "bob2", Password: "password1", DisplayName: "Bob", Role: RoleMember,
	})
	if err != nil {
		t.Fatal(err)
	}
	h := NewHandler(repo)
	buf := withAuditLog(t)
	w := request(h, "PATCH", "/api/users/"+strconv.FormatInt(bob.ID, 10), `{"role":"nope"}`)
	if w.Code == 200 {
		t.Fatalf("want failure got 200")
	}
	if countAuditEvent(buf.String(), "user.update", "success") != 0 {
		t.Fatalf("failure must not audit: %s", buf.String())
	}
}

func TestSecurityAuditChangeOwnPassword(t *testing.T) {
	repo := fresh()
	member, err := repo.CreateUser(t.Context(), UserCreateInput{
		LoginName: "mem", Password: "password1", DisplayName: "Mem", Role: RoleMember,
	})
	if err != nil {
		t.Fatal(err)
	}
	sess, err := repo.CreateSession(t.Context(), member.ID, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	h := NewHandler(repo)
	buf := withAuditLog(t)
	body := `{"currentPassword":"password1","newPassword":"password2"}`
	w := requestWithCookie(h, "POST", "/api/auth/change-password", body, sess.ID)
	if w.Code != 200 {
		t.Fatalf("change=%d %s", w.Code, w.Body)
	}
	out := buf.String()
	if countAuditEvent(out, "user.update", "success") != 1 {
		t.Fatalf("want one user.update: %s", out)
	}
	if strings.Contains(out, "password1") || strings.Contains(out, "password2") {
		t.Fatal("password leaked")
	}
}

func TestSecurityAuditItemACL(t *testing.T) {
	m := fresh()
	card, _ := m.CreateItem(t.Context(), ItemInput{ColumnID: 1, Title: "c", Description: "d"})
	h := NewHandler(m)
	buf := withAuditLog(t)
	body := `{"viewAccess":"restricted","editAccess":"restricted","viewUserIds":[1],"editUserIds":[1]}`
	path := "/api/items/" + strconv.FormatInt(card.ID, 10) + "/acl"
	w := request(h, "PATCH", path, body)
	if w.Code != 200 {
		t.Fatalf("acl=%d %s", w.Code, w.Body)
	}
	out := buf.String()
	if countAuditEvent(out, "item.acl.update", "success") != 1 {
		t.Fatalf("want acl audit: %s", out)
	}
	if !strings.Contains(out, `"view_user_count":1`) || !strings.Contains(out, `"edit_user_count":1`) {
		t.Fatalf("counts: %s", out)
	}
}

func TestSecurityAuditItemACLEnrichFailStillAudits(t *testing.T) {
	m := fresh()
	peer, _ := m.CreateItem(t.Context(), ItemInput{ColumnID: 1, Title: "peer", Description: "d"})
	card, _ := m.CreateItem(t.Context(), ItemInput{ColumnID: 1, Title: "c", Description: "d"})
	card.RelatedItems = []RelatedItem{{Kind: relatedKindItem, Number: peer.Number, ProjectID: 1, Title: peer.Title}}
	m.cards[card.ID] = card
	repo := relatedGetByNumberFailRepo{memoryRepo: m, fail: errors.New("peer boom")}
	h := NewHandler(repo)
	buf := withAuditLog(t)
	body := `{"viewAccess":"restricted","editAccess":"restricted","viewUserIds":[1],"editUserIds":[1]}`
	path := "/api/items/" + strconv.FormatInt(card.ID, 10) + "/acl"
	w := request(h, "PATCH", path, body)
	if w.Code != 500 {
		t.Fatalf("want enrich fail 500 got=%d %s", w.Code, w.Body)
	}
	if countAuditEvent(buf.String(), "item.acl.update", "success") != 1 {
		t.Fatalf("ACL persist must audit even if enrich fails: %s", buf.String())
	}
}

func TestSecurityAuditAICredits(t *testing.T) {
	h := NewHandler(fresh())
	buf := withAuditLog(t)
	w := request(h, "PUT", "/api/ai/credits", `{"limitTokens":100}`)
	if w.Code != 200 {
		t.Fatalf("put=%d %s", w.Code, w.Body)
	}
	out := buf.String()
	if countAuditEvent(out, "ai.credits.update", "success") != 1 {
		t.Fatalf("want credits audit: %s", out)
	}
	if !strings.Contains(out, `"unlimited":false`) || !strings.Contains(out, `"limit_tokens":100`) {
		t.Fatalf("attrs: %s", out)
	}

	buf = withAuditLog(t)
	w = request(h, "PUT", "/api/ai/credits", `{"limitTokens":null}`)
	if w.Code != 200 {
		t.Fatalf("null=%d %s", w.Code, w.Body)
	}
	out = buf.String()
	if countAuditEvent(out, "ai.credits.update", "success") != 1 {
		t.Fatalf("want unlimited audit: %s", out)
	}
	if !strings.Contains(out, `"unlimited":true`) {
		t.Fatalf("unlimited: %s", out)
	}
}
