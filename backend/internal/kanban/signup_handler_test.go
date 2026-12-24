package kanban

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func openSignUp(m *memoryRepo, perDay int) http.Handler {
	return NewHandler(m, WithSignUp(SignUpConfig{Enabled: true, PerDay: perDay}))
}

func signUpBody(name string) string {
	return fmt.Sprintf(`{"loginName":%q,"password":"correct horse"}`, name)
}

func signUpFrom(h http.Handler, ip, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/api/auth/signup", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-Real-IP", ip)
	h.ServeHTTP(w, r)
	return w
}

func wantRefusal(t *testing.T, w *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	var body struct{ Code, Message string }
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if w.Code != status || body.Code != code || body.Message == "" {
		t.Fatalf("got %d %+v, want %d %s", w.Code, body, status, code)
	}
	if len(w.Result().Cookies()) != 0 {
		t.Fatal("a refusal set a cookie")
	}
}

func TestSignUpIsOffByDefault(t *testing.T) {
	m := fresh()
	users := len(m.users)
	h := NewHandler(m)
	wantRefusal(t, signUpFrom(h, "192.0.2.1", `not json`), 403, "signup_disabled")
	if len(m.users) != users {
		t.Fatal("a user was created")
	}
	if w := requestAnon(h, "GET", "/api/public-config", ""); strings.Contains(w.Body.String(), "signup") {
		t.Fatal(w.Body)
	}
	if w := requestAnon(openSignUp(m, 100), "GET", "/api/public-config", ""); !strings.Contains(w.Body.String(), `"signup":true`) {
		t.Fatal(w.Body)
	}
}

func TestSignUpCreatesAMemberAndLogsIn(t *testing.T) {
	log := withAuditLog(t)
	m := fresh()
	h := openSignUp(m, 100)
	w := signUpFrom(h, "192.0.2.1", `{"loginName":" Taro ","password":"correct horse","displayName":"太郎"}`)
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body)
	}
	created, err := m.GetUserByLoginName(t.Context(), "taro")
	if err != nil || created.Role != RoleMember || created.DisplayName != "太郎" {
		t.Fatalf("%+v %v", created, err)
	}
	var session string
	for _, c := range w.Result().Cookies() {
		if c.Name == SessionCookieName {
			session = c.Value
		}
	}
	if me := requestWithCookie(h, "GET", "/api/auth/me", "", session); me.Code != 200 || !strings.Contains(me.Body.String(), `"taro"`) {
		t.Fatal(me.Code, me.Body)
	}
	if n := m.revisionBumps.Load(); n != 0 {
		t.Errorf("sign-up bumped the board revision %d times", n)
	}
	if countAuditEvent(log.String(), "auth.signup", "success") != 1 || !strings.Contains(log.String(), `"auth_method":"signup"`) {
		t.Errorf("log: %s", log)
	}
	if strings.Contains(log.String(), "correct horse") {
		t.Error("the password is in the log")
	}
}

func TestSignUpRejectsBadInputWithoutCountingIt(t *testing.T) {
	log := withAuditLog(t)
	m := fresh()
	h := openSignUp(m, 100)
	for range 6 {
		wantRefusal(t, signUpFrom(h, "192.0.2.1", `{"loginName":"x","password":"correct horse"}`), 400, "invalid")
	}
	if w := signUpFrom(h, "192.0.2.1", `{"loginName":"taro","password":"correct horse","role":"admin"}`); w.Code != 400 {
		t.Fatal("role accepted", w.Code)
	}
	if strings.Contains(log.String(), "auth.signup") {
		t.Errorf("bad input is logged: %s", log)
	}
	if w := signUpFrom(h, "192.0.2.1", signUpBody("taro")); w.Code != 201 {
		t.Fatal(w.Code, w.Body)
	}
}

func TestSignUpStopsTryingNames(t *testing.T) {
	log := withAuditLog(t)
	m := fresh()
	taken := m.users[0].LoginName
	h := openSignUp(m, 100)
	for range 4 {
		wantRefusal(t, signUpFrom(h, "192.0.2.1", signUpBody(taken)), 409, "login_name_taken")
	}
	// A success in between does not start the count again.
	if w := signUpFrom(h, "192.0.2.1", signUpBody("taro")); w.Code != 201 {
		t.Fatal(w.Code, w.Body)
	}
	wantRefusal(t, signUpFrom(h, "192.0.2.1", signUpBody("adm1n")), 409, "login_name_taken")
	wantRefusal(t, signUpFrom(h, "192.0.2.1", signUpBody("jiro")), 429, "signup_attempts")
	if w := signUpFrom(h, "192.0.2.2", signUpBody("jiro")); w.Code != 201 {
		t.Fatal("another network is stopped too", w.Code, w.Body)
	}
	if n := countAuditEvent(log.String(), "auth.signup", "failure"); n != 6 {
		t.Errorf("%d refusals logged, want 6", n)
	}

	r := httptest.NewRequest("POST", "/api/auth/login", strings.NewReader(`{"loginName":"taro","password":"correct horse"}`))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-Real-IP", "192.0.2.1")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatal("login is stopped too", w.Code, w.Body)
	}
}

func TestSignUpLimits(t *testing.T) {
	log := withAuditLog(t)
	h := openSignUp(fresh(), 6)
	for i := range signUpsPerNetwork {
		if w := signUpFrom(h, fmt.Sprintf("2001:db8::%d", i+1), signUpBody("user"+strings.Repeat("x", i))); w.Code != 201 {
			t.Fatal(w.Code, w.Body)
		}
	}
	// The addresses of one /64 belong to one network.
	wantRefusal(t, signUpFrom(h, "2001:db8::99", signUpBody("taro")), 429, "signup_network_limit")
	wantRefusal(t, signUpFrom(h, "2001:db8::99", signUpBody("admin")), 429, "signup_network_limit")
	if w := signUpFrom(h, "192.0.2.1", signUpBody("taro")); w.Code != 201 {
		t.Fatal(w.Code, w.Body)
	}
	wantRefusal(t, signUpFrom(h, "192.0.2.2", signUpBody("jiro")), 429, "signup_daily_limit")
	for _, code := range []string{"signup_network_limit", "signup_daily_limit"} {
		if !strings.Contains(log.String(), `"reason":"`+code+`"`) {
			t.Errorf("%s is not logged", code)
		}
	}
}

func TestFailSignUpBusy(t *testing.T) {
	w := httptest.NewRecorder()
	signUpRefusals.fail(w, fmt.Errorf("wrapped: %w", ErrSignUpBusy), signUpEvent, "192.0.2.1")
	wantRefusal(t, w, 503, "signup_busy")
}

func TestSignUpKeepsTheAccountWhenTheSessionFails(t *testing.T) {
	m := fresh()
	m.createSessionFail = errors.New("down")
	if w := signUpFrom(openSignUp(m, 100), "192.0.2.1", signUpBody("taro")); w.Code != 500 {
		t.Fatal(w.Code, w.Body)
	}
	if _, err := m.GetUserByLoginName(t.Context(), "taro"); err != nil {
		t.Fatal(err)
	}
}

func TestSignUpFromAnotherOriginIsRefused(t *testing.T) {
	m := fresh()
	users := len(m.users)
	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/api/auth/signup", strings.NewReader(signUpBody("taro")))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "https://evil.example")
	openSignUp(m, 100).ServeHTTP(w, r)
	if w.Code != 403 || len(m.users) != users || len(w.Result().Cookies()) != 0 {
		t.Fatal(w.Code, w.Body, len(m.users))
	}
}

// signUpGate is a repository that finds every name taken. Its first sign-up waits until release is closed.
type signUpGate struct {
	*memoryRepo
	started          *atomic.Bool
	entered, release chan struct{}
}

func (g signUpGate) SignUpUser(context.Context, UserCreateInput, string, AccountQuota, time.Time) (User, error) {
	if g.started.CompareAndSwap(false, true) {
		close(g.entered)
		<-g.release
	}
	return User{}, ErrLoginNameTaken
}

func TestSignUpsOfOneNetworkDoNotRunTogether(t *testing.T) {
	gate := signUpGate{fresh(), new(atomic.Bool), make(chan struct{}), make(chan struct{})}
	h := NewHandler(gate, WithSignUp(SignUpConfig{Enabled: true, PerDay: 100}))
	first := make(chan *httptest.ResponseRecorder)
	go func() { first <- signUpFrom(h, "2001:db8::1", signUpBody("taro")) }()
	<-gate.entered
	wantRefusal(t, signUpFrom(h, "2001:db8::2", signUpBody("jiro")), 503, "signup_busy")
	close(gate.release)
	wantRefusal(t, <-first, 409, "login_name_taken")
	wantRefusal(t, signUpFrom(h, "2001:db8::2", signUpBody("jiro")), 409, "login_name_taken")
}

// heldBody is a request body that arrives only when release is closed.
type heldBody struct {
	io.Reader
	reading, release chan struct{}
	held             bool
}

func (b *heldBody) Read(p []byte) (int, error) {
	if !b.held {
		b.held = true
		close(b.reading)
		<-b.release
	}
	return b.Reader.Read(p)
}

func TestSignUpCountsFailuresWhileTheBodyArrives(t *testing.T) {
	h := openSignUp(fresh(), 100)
	if w := signUpFrom(h, "192.0.2.9", signUpBody("taken")); w.Code != 201 {
		t.Fatal(w.Code, w.Body)
	}
	body := &heldBody{Reader: strings.NewReader(signUpBody("other")), reading: make(chan struct{}), release: make(chan struct{})}
	slow := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/api/auth/signup", body)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-Real-IP", "192.0.2.1")
	done := make(chan struct{})
	go func() { defer close(done); h.ServeHTTP(slow, r) }()
	<-body.reading
	for range 5 {
		wantRefusal(t, signUpFrom(h, "192.0.2.1", signUpBody("taken")), 409, "login_name_taken")
	}
	close(body.release)
	<-done
	wantRefusal(t, slow, 429, "signup_attempts")
}
