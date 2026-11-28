package kanban

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type createSessionFailRepo struct {
	*memoryRepo
	err error
}

func (r createSessionFailRepo) CreateSession(ctx context.Context, userID int64, now time.Time) (Session, error) {
	if r.err != nil {
		return Session{}, r.err
	}
	return r.memoryRepo.CreateSession(ctx, userID, now)
}

func TestSecurityAuditLoginSuccessAfterSession(t *testing.T) {
	repo := fresh()
	_, err := repo.CreateUser(t.Context(), UserCreateInput{
		LoginName: "CamelUser", Password: "password1", DisplayName: "C", Role: RoleMember,
	})
	if err != nil {
		t.Fatal(err)
	}
	buf := withAuditLog(t)
	h := NewHandler(repo)
	w := requestAnon(h, "POST", "/api/auth/login", `{"loginName":"CamelUser","password":"password1"}`)
	if w.Code != 200 {
		t.Fatalf("login=%d %s", w.Code, w.Body)
	}
	out := buf.String()
	if countAuditEvent(out, "auth.login", "success") != 1 {
		t.Fatalf("want 1 success: %s", out)
	}
	if !strings.Contains(out, `"login_name":"cameluser"`) {
		t.Fatalf("login_name not lowercased: %s", out)
	}
	if strings.Contains(out, "password1") {
		t.Fatal("password leaked")
	}
}

func TestSecurityAuditLoginFailureAndEmpty(t *testing.T) {
	buf := withAuditLog(t)
	h := NewHandler(fresh())
	secret := "wrong-password-xyz"
	w := requestAnon(h, "POST", "/api/auth/login", `{"loginName":"admin","password":"`+secret+`"}`)
	if w.Code != 401 {
		t.Fatalf("wrong=%d", w.Code)
	}
	empty := requestAnon(h, "POST", "/api/auth/login", `{"loginName":"","password":""}`)
	if empty.Code != 401 {
		t.Fatalf("empty=%d", empty.Code)
	}
	out := buf.String()
	if countAuditEvent(out, "auth.login", "failure") < 2 {
		t.Fatalf("want failures: %s", out)
	}
	if strings.Contains(out, secret) {
		t.Fatal("password leaked")
	}
}

func TestSecurityAuditLoginLocked(t *testing.T) {
	buf := withAuditLog(t)
	h := NewHandler(fresh(), WithLoginAttemptLimiter(&recordingLimiter{allow: false}))
	w := requestAnon(h, "POST", "/api/auth/login", `{"loginName":"admin","password":"test-password"}`)
	if w.Code != 429 {
		t.Fatalf("locked=%d %s", w.Code, w.Body)
	}
	out := buf.String()
	if countAuditEvent(out, "auth.login", "locked") != 1 {
		t.Fatalf("want locked: %s", out)
	}
	if !strings.Contains(out, `"auth_method":"login"`) {
		t.Fatalf("auth_method: %s", out)
	}
}

func TestSecurityAuditLoginCreateSessionFailNoEvent(t *testing.T) {
	buf := withAuditLog(t)
	repo := createSessionFailRepo{memoryRepo: fresh(), err: errors.New("session boom")}
	h := NewHandler(repo)
	w := requestAnon(h, "POST", "/api/auth/login", `{"loginName":"admin","password":"test-password"}`)
	if w.Code != 500 {
		t.Fatalf("want 500 got=%d %s", w.Code, w.Body)
	}
	out := buf.String()
	if countAuditEvent(out, "auth.login", "success") != 0 || countAuditEvent(out, "auth.login", "failure") != 0 {
		t.Fatalf("unexpected auth.login: %s", out)
	}
}

func TestSecurityAuditBasicFailureAndLocked(t *testing.T) {
	buf := withAuditLog(t)
	h := NewHandler(fresh())
	secret := "basic-wrong-pass"
	w := basicReq(h, "/api/board", "admin", secret, "")
	if w.Code != 401 {
		t.Fatalf("basic fail=%d", w.Code)
	}
	locked := NewHandler(fresh(), WithBasicAuthAttemptLimiter(&recordingLimiter{allow: false}))
	bw := basicReq(locked, "/api/board", "admin", "test-password", "")
	if bw.Code != 401 {
		t.Fatalf("basic locked falls to anon=%d", bw.Code)
	}
	out := buf.String()
	if countAuditEvent(out, "auth.login", "failure") != 1 {
		t.Fatalf("want 1 basic failure: %s", out)
	}
	if countAuditEvent(out, "auth.login", "locked") != 1 {
		t.Fatalf("want 1 basic locked: %s", out)
	}
	if !strings.Contains(out, `"auth_method":"basic"`) {
		t.Fatalf("auth_method basic: %s", out)
	}
	if strings.Contains(out, secret) {
		t.Fatal("password leaked")
	}
}

func TestSecurityAuditBasicSuccessNoAuthLogin(t *testing.T) {
	buf := withAuditLog(t)
	h := NewHandler(fresh())
	w := basicReq(h, "/api/board", "admin", "test-password", "")
	if w.Code != 200 {
		t.Fatalf("basic ok=%d", w.Code)
	}
	out := buf.String()
	if countAuditEvent(out, "auth.login", "success") != 0 {
		t.Fatalf("basic success must not audit: %s", out)
	}
}

func TestSecurityAuditBasicEmptyNotAudited(t *testing.T) {
	buf := withAuditLog(t)
	h := NewHandler(fresh())
	r := httptest.NewRequest(http.MethodGet, "/api/board", nil)
	r.SetBasicAuth("", "x")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	out := buf.String()
	if countAuditEvent(out, "auth.login", "failure") != 0 || countAuditEvent(out, "auth.login", "locked") != 0 {
		t.Fatalf("empty basic must not audit: %s", out)
	}
}

func TestSecurityAuditChangePasswordWrongCurrentNoAudit(t *testing.T) {
	repo := fresh()
	member, err := repo.CreateUser(t.Context(), UserCreateInput{
		LoginName: "mem2", Password: "password1", DisplayName: "Mem", Role: RoleMember,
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
	w := requestWithCookie(h, "POST", "/api/auth/change-password",
		`{"currentPassword":"wrong-pass","newPassword":"password2"}`, sess.ID)
	if w.Code != 401 {
		t.Fatalf("want 401 got=%d %s", w.Code, w.Body)
	}
	out := buf.String()
	if countAuditEvent(out, "user.update", "success") != 0 || countAuditEvent(out, "auth.login", "failure") != 0 {
		t.Fatalf("wrong current must not audit: %s", out)
	}
	if strings.Contains(out, "wrong-pass") {
		t.Fatal("password leaked")
	}
}

func TestSecurityAuditChangePasswordCreateSessionFailStillAudits(t *testing.T) {
	mem := fresh()
	member, err := mem.CreateUser(t.Context(), UserCreateInput{
		LoginName: "mem3", Password: "password1", DisplayName: "Mem", Role: RoleMember,
	})
	if err != nil {
		t.Fatal(err)
	}
	sess, err := mem.CreateSession(t.Context(), member.ID, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	repo := createSessionFailRepo{memoryRepo: mem, err: errors.New("session boom")}
	h := NewHandler(repo)
	buf := withAuditLog(t)
	w := requestWithCookie(h, "POST", "/api/auth/change-password",
		`{"currentPassword":"password1","newPassword":"password2"}`, sess.ID)
	if w.Code != 500 {
		t.Fatalf("want 500 got=%d %s", w.Code, w.Body)
	}
	if countAuditEvent(buf.String(), "user.update", "success") != 1 {
		t.Fatalf("password change must audit even if CreateSession fails: %s", buf.String())
	}
}
