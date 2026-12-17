package kanban

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const wrongSchedulerToken = "not-the-scheduler-token-0123456789"

// limiterUntouched reports whether a recordingLimiter (basic_auth_rate_limit_test.go) saw no call at all.
// An admin session returning 200 would prove nothing: sessions pass even when locked.
func limiterUntouched(l *recordingLimiter) bool {
	return len(l.allows)+len(l.failures)+len(l.successes) == 0
}

// schedulerJobPaths are the six session-exempt job routes that accept X-Scheduler-Token.
var schedulerJobPaths = []string{
	"/api/trash/purge",
	"/api/sessions/purge",
	"/api/ai-chat-images/purge",
	"/api/recurring/run",
	"/api/sprints/run-weekly",
	"/api/archive/auto-archive",
}

// postSchedulerJob sends a job POST. An empty token sends no X-Scheduler-Token header; an empty ip sends no X-Real-IP;
// a non-empty cookie is the session id.
func postSchedulerJob(h http.Handler, path, token, ip, cookie string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, path, strings.NewReader("{}"))
	r.Header.Set("Content-Type", "application/json")
	if token != "" {
		r.Header.Set(SchedulerTokenHeader, token)
	}
	if ip != "" {
		r.Header.Set("X-Real-IP", ip)
	}
	if cookie != "" {
		r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: cookie})
	}
	h.ServeHTTP(w, r)
	return w
}

func newSchedulerTestHandler(l LoginAttemptLimiter, opts ...Option) http.Handler {
	return NewHandler(fresh(), append([]Option{WithSchedulerAttemptLimiter(l)}, opts...)...)
}

func failSchedulerToken(t *testing.T, h http.Handler, path, ip string, n int) {
	t.Helper()
	for i := 0; i < n; i++ {
		if w := postSchedulerJob(h, path, wrongSchedulerToken, ip, ""); w.Code != 403 {
			t.Fatalf("wrong token #%d: want 403, got %d", i+1, w.Code)
		}
	}
}

func TestSchedulerTokenLocksAfterFiveFailuresPerIP(t *testing.T) {
	h := newSchedulerTestHandler(NewMemoryLoginAttemptLimiter())
	failSchedulerToken(t, h, "/api/trash/purge", "198.51.100.7", 5)
	if w := postSchedulerJob(h, "/api/trash/purge", HandlerTestSchedulerToken, "198.51.100.7", ""); w.Code != 403 {
		t.Fatalf("locked IP with the right token: want 403, got %d", w.Code)
	}
	if w := postSchedulerJob(h, "/api/trash/purge", HandlerTestSchedulerToken, "198.51.100.8", ""); w.Code != 200 {
		t.Fatalf("another IP must be unaffected: got %d %s", w.Code, w.Body)
	}
}

func TestSchedulerTokenFailuresAccumulateAcrossASuccess(t *testing.T) {
	h := newSchedulerTestHandler(NewMemoryLoginAttemptLimiter())
	const ip = "198.51.100.9"
	failSchedulerToken(t, h, "/api/trash/purge", ip, 3)
	if w := postSchedulerJob(h, "/api/trash/purge", HandlerTestSchedulerToken, ip, ""); w.Code != 200 {
		t.Fatalf("success between failures: got %d", w.Code)
	}
	failSchedulerToken(t, h, "/api/trash/purge", ip, 2)
	if w := postSchedulerJob(h, "/api/trash/purge", HandlerTestSchedulerToken, ip, ""); w.Code != 403 {
		t.Fatalf("the per-IP counter keeps counting across a success: want 403, got %d", w.Code)
	}
}

func TestSchedulerTokenLockAppliesToEveryJobRoute(t *testing.T) {
	for _, path := range schedulerJobPaths {
		t.Run(path, func(t *testing.T) {
			h := newSchedulerTestHandler(NewMemoryLoginAttemptLimiter())
			failSchedulerToken(t, h, path, "198.51.100.10", 5)
			if w := postSchedulerJob(h, path, HandlerTestSchedulerToken, "198.51.100.10", ""); w.Code != 403 {
				t.Fatalf("want 403 once locked, got %d", w.Code)
			}
		})
	}
}

func TestSchedulerTokenIsNotCountedWithoutAUsableHeader(t *testing.T) {
	rec := &recordingLimiter{allow: true}
	h := newSchedulerTestHandler(rec)
	for i := 0; i < 10; i++ {
		postSchedulerJob(h, "/api/trash/purge", "", "198.51.100.11", "")
		postSchedulerJob(h, "/api/trash/purge", "   ", "198.51.100.11", "")
	}
	if !limiterUntouched(rec) {
		t.Fatalf("no or blank header must not touch the limiter: %+v", rec)
	}
	if w := postSchedulerJob(h, "/api/trash/purge", HandlerTestSchedulerToken, "198.51.100.11", ""); w.Code != 200 {
		t.Fatalf("the right token still works: got %d", w.Code)
	}
}

func TestSchedulerTokenIsNotCountedForABadContentType(t *testing.T) {
	rec := &recordingLimiter{allow: true}
	h := newSchedulerTestHandler(rec)
	for i := 0; i < 6; i++ {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPost, "/api/trash/purge", strings.NewReader("{}"))
		r.Header.Set("Content-Type", "text/plain")
		r.Header.Set(SchedulerTokenHeader, wrongSchedulerToken)
		h.ServeHTTP(w, r)
		if w.Code == 200 {
			t.Fatalf("a text/plain job call must not succeed")
		}
	}
	if !limiterUntouched(rec) {
		t.Fatalf("the Content-Type check comes before the token check: %+v", rec)
	}
}

func TestSchedulerTokenIsNotCountedWhenTheServerHasNoToken(t *testing.T) {
	rec := &recordingLimiter{allow: true}
	buf := withAuditLog(t)
	h := newSchedulerTestHandler(rec, WithSchedulerJobToken(""))
	for i := 0; i < 8; i++ {
		if w := postSchedulerJob(h, "/api/trash/purge", wrongSchedulerToken, "198.51.100.12", ""); w.Code != 403 {
			t.Fatalf("no server token: want 403, got %d", w.Code)
		}
	}
	if !limiterUntouched(rec) {
		t.Fatalf("with no token configured there is nothing to guess: %+v", rec)
	}
	if n := countAuditEvent(buf.String(), "auth.login", "failure") + countAuditEvent(buf.String(), "auth.login", "locked"); n != 0 {
		t.Fatalf("no audit events expected, got %d: %s", n, buf)
	}
}

func TestSchedulerTokenLockDoesNotBlockAnAdminSession(t *testing.T) {
	h := newSchedulerTestHandler(NewMemoryLoginAttemptLimiter())
	failSchedulerToken(t, h, "/api/trash/purge", "198.51.100.13", 5)
	if w := postSchedulerJob(h, "/api/trash/purge", wrongSchedulerToken, "198.51.100.13", HandlerTestSessionID); w.Code != 200 {
		t.Fatalf("an admin session passes even from a locked IP: got %d %s", w.Code, w.Body)
	}
	if w := postSchedulerJob(h, "/api/trash/purge", "", "198.51.100.13", HandlerTestSessionID); w.Code != 200 {
		t.Fatalf("an admin session without the header: got %d", w.Code)
	}
}

func TestSchedulerTokenCountersAreSeparateFromLogin(t *testing.T) {
	h := NewHandler(fresh())
	failSchedulerToken(t, h, "/api/trash/purge", "198.51.100.14", 5)
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"loginName":"admin","password":"test-password"}`))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-Real-IP", "198.51.100.14")
	h.ServeHTTP(w, r)
	if w.Code == 429 {
		t.Fatalf("scheduler token failures must not lock the login form: %d %s", w.Code, w.Body)
	}
}

func TestSchedulerTokenLockSharesAnIPv6Slash64(t *testing.T) {
	h := newSchedulerTestHandler(NewMemoryLoginAttemptLimiter())
	failSchedulerToken(t, h, "/api/trash/purge", "2001:db8::1", 5)
	if w := postSchedulerJob(h, "/api/trash/purge", HandlerTestSchedulerToken, "2001:db8::2", ""); w.Code != 403 {
		t.Fatalf("the same /64 shares the lock: want 403 with the right token, got %d", w.Code)
	}
	if w := postSchedulerJob(h, "/api/trash/purge", HandlerTestSchedulerToken, "2001:db8:0:1::1", ""); w.Code != 200 {
		t.Fatalf("another /64 is unaffected: got %d", w.Code)
	}
}

func TestSchedulerTokenAuditsFailureAndLockedWithoutTheToken(t *testing.T) {
	buf := withAuditLog(t)
	h := newSchedulerTestHandler(NewMemoryLoginAttemptLimiter())
	failSchedulerToken(t, h, "/api/trash/purge", "198.51.100.15", 5)
	if got := countAuditEvent(buf.String(), "auth.login", "failure"); got != 5 {
		t.Fatalf("failure events = %d, want 5: %s", got, buf)
	}
	// Once locked: a call without the header does not add a locked event ...
	postSchedulerJob(h, "/api/trash/purge", "", "198.51.100.15", "")
	if got := countAuditEvent(buf.String(), "auth.login", "locked"); got != 0 {
		t.Fatalf("a call without the header must not be audited as locked, got %d", got)
	}
	// ... but a wrong token is rejected as locked, not counted as a new failure.
	postSchedulerJob(h, "/api/trash/purge", wrongSchedulerToken, "198.51.100.15", "")
	if got := countAuditEvent(buf.String(), "auth.login", "locked"); got != 1 {
		t.Fatalf("locked events = %d, want 1: %s", got, buf)
	}
	if got := countAuditEvent(buf.String(), "auth.login", "failure"); got != 5 {
		t.Fatalf("a locked rejection must not count as another failure, got %d", got)
	}
	out := buf.String()
	for _, want := range []string{`"auth_method":"scheduler_token"`, `"login_name":"scheduler"`, `"client_ip":"198.51.100.15"`} {
		if !strings.Contains(out, want) {
			t.Fatalf("audit log lacks %s: %s", want, out)
		}
	}
	for _, secret := range []string{wrongSchedulerToken, HandlerTestSchedulerToken} {
		if strings.Contains(out, secret) {
			t.Fatalf("the audit log must not contain a token value: %s", out)
		}
	}
}

func TestSchedulerTokenLockExpiresAfterFifteenMinutes(t *testing.T) {
	now := time.Date(2026, 12, 18, 3, 0, 0, 0, time.UTC)
	h := NewHandler(fresh(), WithClock(func() time.Time { return now }), WithSchedulerAttemptLimiter(NewMemoryLoginAttemptLimiter()))
	const ip = "198.51.100.20"
	failSchedulerToken(t, h, "/api/trash/purge", ip, 5)
	now = now.Add(14 * time.Minute)
	if w := postSchedulerJob(h, "/api/trash/purge", HandlerTestSchedulerToken, ip, ""); w.Code != 403 {
		t.Fatalf("still locked after 14 minutes: want 403, got %d", w.Code)
	}
	now = now.Add(2 * time.Minute)
	if w := postSchedulerJob(h, "/api/trash/purge", HandlerTestSchedulerToken, ip, ""); w.Code != 200 {
		t.Fatalf("the lock clears after 15 minutes: got %d %s", w.Code, w.Body)
	}
}

func TestSchedulerTokenFailuresOlderThanTheWindowAreForgotten(t *testing.T) {
	now := time.Date(2026, 12, 18, 3, 0, 0, 0, time.UTC)
	h := NewHandler(fresh(), WithClock(func() time.Time { return now }), WithSchedulerAttemptLimiter(NewMemoryLoginAttemptLimiter()))
	const ip = "198.51.100.21"
	failSchedulerToken(t, h, "/api/trash/purge", ip, 4)
	now = now.Add(16 * time.Minute)
	failSchedulerToken(t, h, "/api/trash/purge", ip, 4) // 4 + 4 failures, but the first 4 are older than 15 minutes
	if w := postSchedulerJob(h, "/api/trash/purge", HandlerTestSchedulerToken, ip, ""); w.Code != 200 {
		t.Fatalf("old failures must not count towards the lock: got %d", w.Code)
	}
}
