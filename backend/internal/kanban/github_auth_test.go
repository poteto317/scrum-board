package kanban

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

const failedLogin = "/login?github=failed&returnUrl=%2Fitems%2F1"

type gitHubTest struct {
	h       http.Handler
	repo    *memoryRepo
	now     *time.Time
	limiter *countingLimiter
	calls   int
	id      int64
	fake    string
}

type countingLimiter struct {
	LoginAttemptLimiter
	failures, successes int
}

func (l *countingLimiter) RecordSuccess(key, ip string) {
	l.successes++
	l.LoginAttemptLimiter.RecordSuccess(key, ip)
}

func (l *countingLimiter) RecordFailure(key, ip string, now time.Time) {
	l.failures++
	l.LoginAttemptLimiter.RecordFailure(key, ip, now)
}

func newGitHubTest(t *testing.T) *gitHubTest {
	t.Helper()
	now := time.Now()
	g := &gitHubTest{repo: fresh(), now: &now, id: 42, limiter: &countingLimiter{LoginAttemptLimiter: NewMemoryLoginAttemptLimiter()}}
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		g.calls++
		if r.URL.Path == "/user" {
			_ = json.NewEncoder(w).Encode(map[string]int64{"id": g.id})
			return
		}
		if r.PostFormValue("code") != "good" {
			_, _ = w.Write([]byte(`{"error":"bad_verification_code"}`))
			return
		}
		_, _ = w.Write([]byte(`{"access_token":"tok"}`))
	}))
	t.Cleanup(fake.Close)
	g.fake = fake.URL
	g.h = NewHandler(g.repo, WithClock(func() time.Time { return *g.now }), WithGitHubLogin("cid", "sec"),
		WithPublicOrigin("https://board.example"), func(h *handler) {
			h.github.webBase, h.github.apiBase, h.github.attempts = fake.URL, fake.URL, g.limiter
		})
	return g
}

func (g *gitHubTest) do(method, path, session string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader("{}"))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-Forwarded-Proto", "https")
	if session != "" {
		r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: session})
	}
	for _, c := range cookies {
		r.AddCookie(c)
	}
	w := httptest.NewRecorder()
	g.h.ServeHTTP(w, r)
	return w
}

// start returns the state sent to GitHub and the state cookie.
func (g *gitHubTest) start(t *testing.T, session string) (string, *http.Cookie) {
	t.Helper()
	var w *httptest.ResponseRecorder
	var target string
	if session == "" {
		w = g.do("GET", "/api/auth/github/start?returnUrl=%2Fitems%2F1", "")
		target = w.Header().Get("Location")
		if w.Code != 302 || strings.Contains(target, "prompt=") {
			t.Fatal(w.Code, target)
		}
	} else {
		w = g.do("POST", "/api/users/me/github/start", session)
		var out struct{ URL string }
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil || !strings.Contains(out.URL, "prompt=select_account") {
			t.Fatal(w.Code, w.Body)
		}
		target = out.URL
	}
	u, err := url.Parse(target)
	cookies := w.Result().Cookies()
	if err != nil || len(cookies) != 1 || u.Query().Get("state") == "" {
		t.Fatal(err, cookies, target)
	}
	return u.Query().Get("state"), cookies[0]
}

func (g *gitHubTest) callback(query, session string, cookies ...*http.Cookie) (*httptest.ResponseRecorder, string) {
	w := g.do("GET", "/api/auth/github/callback?"+query, session, cookies...)
	return w, w.Header().Get("Location")
}

func sessionCookieOf(w *httptest.ResponseRecorder) string {
	for _, c := range w.Result().Cookies() {
		if c.Name == SessionCookieName {
			return c.Value
		}
	}
	return ""
}

func TestGitHubDisabled(t *testing.T) {
	for name, opts := range map[string][]Option{
		"none":      nil,
		"no origin": {WithGitHubLogin("cid", "sec")},
		"no secret": {WithGitHubLogin("cid", ""), WithPublicOrigin("https://board.example")},
		"no client": {WithGitHubLogin("", "sec"), WithPublicOrigin("https://board.example")},
	} {
		t.Run(name, func(t *testing.T) {
			g := &gitHubTest{h: NewHandler(fresh(), opts...)}
			if w := g.do("GET", "/api/auth/github/start", ""); w.Code != 503 {
				t.Fatal(w.Code)
			}
			if w := g.do("GET", "/api/users/me/github", HandlerTestSessionID); w.Code != 503 {
				t.Fatal(w.Code)
			}
			if w := g.do("POST", "/api/users/me/github/start", HandlerTestSessionID); w.Code != 503 {
				t.Fatal(w.Code)
			}
			if _, to := g.callback("code=good&state=x", ""); to != "/login?github=failed" {
				t.Fatal(to)
			}
			if w := g.do("GET", "/api/public-config", ""); strings.Contains(w.Body.String(), "githubLogin") {
				t.Fatal(w.Body)
			}
		})
	}
}

func TestGitHubLinkThenLogin(t *testing.T) {
	audit := withAuditLog(t)
	g := newGitHubTest(t)
	if w := g.do("GET", "/api/public-config", ""); !strings.Contains(w.Body.String(), `"githubLogin":true`) || strings.Contains(w.Body.String(), "cid") {
		t.Fatal(w.Body)
	}

	state, c := g.start(t, "")
	w, to := g.callback("code=good&state="+state, "", c)
	if w.Code != 302 || to != failedLogin || sessionCookieOf(w) != "" || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("unlinked", w.Code, to)
	}

	if w := g.do("GET", "/api/users/me/github", HandlerTestSessionID); w.Code != 200 || !strings.Contains(w.Body.String(), `"linked":false`) {
		t.Fatal(w.Code, w.Body)
	}
	state, c = g.start(t, HandlerTestSessionID)
	if _, to := g.callback("code=good&state="+state, HandlerTestSessionID, c); to != "/settings?github=linked" {
		t.Fatal(to)
	}
	if w := g.do("GET", "/api/users/me/github", HandlerTestSessionID); !strings.Contains(w.Body.String(), `"linked":true`) {
		t.Fatal(w.Body)
	}
	state, c = g.start(t, HandlerTestSessionID)
	if _, to := g.callback("code=good&state="+state, HandlerTestSessionID, c); to != "/settings?github=conflict" {
		t.Fatal(to)
	}

	state, c = g.start(t, "")
	w, to = g.callback("code=good&state="+state, "", c)
	if to != "/login?returnUrl=%2Fitems%2F1" || sessionCookieOf(w) == "" {
		t.Fatal(to)
	}
	if me := g.do("GET", "/api/auth/me", sessionCookieOf(w)); me.Code != 200 {
		t.Fatal(me.Code)
	}
	for _, want := range []string{"github.link", `"auth_method":"github"`} {
		if !strings.Contains(audit.String(), want) {
			t.Fatal(want, audit.String())
		}
	}
	for _, secret := range []string{"tok", state, "code=good"} {
		if strings.Contains(audit.String(), `"`+secret+`"`) {
			t.Fatal("leak", secret)
		}
	}

	g.repo.users[0].Disabled = true
	state, c = g.start(t, "")
	if w, to := g.callback("code=good&state="+state, "", c); to != failedLogin || sessionCookieOf(w) != "" {
		t.Fatal("disabled", to)
	}
}

func TestGitHubCallbackFailures(t *testing.T) {
	g := newGitHubTest(t)
	state, c := g.start(t, "")
	for _, query := range []string{"code=good&state=forged", "code=good", ""} {
		w, to := g.callback(query, "", c)
		if to != "/login?github=failed" || len(w.Result().Cookies()) != 0 {
			t.Fatal(query, to, w.Result().Cookies())
		}
	}
	linkState, lc := g.start(t, HandlerTestSessionID)
	g.repo.putSession(Session{ID: "other", UserID: 1, ExpiresAt: g.now.Add(time.Hour)})
	for _, session := range []string{"other", ""} {
		if _, to := g.callback("code=good&state="+linkState, session, lc); to != "/settings?github=failed" {
			t.Fatal(session, to)
		}
	}
	if g.calls != 0 || g.limiter.failures != 0 {
		t.Fatal("unmatched state must not reach GitHub or the limiter", g.calls, g.limiter.failures)
	}
	if _, to := g.callback("error=access_denied&state="+state, "", c); to != failedLogin || g.calls != 0 {
		t.Fatal(to, g.calls)
	}
	if _, to := g.callback("state="+linkState+"&code=bad", HandlerTestSessionID, lc); to != "/settings?github=failed" {
		t.Fatal(to)
	}
	for range 3 {
		state, c = g.start(t, "")
		if _, to := g.callback("code=bad&state="+state, "", c); to != failedLogin {
			t.Fatal(to)
		}
	}
	calls := g.calls
	state, c = g.start(t, "")
	if _, to := g.callback("code=good&state="+state, "", c); to != "/login?github=limited&returnUrl=%2Fitems%2F1" {
		t.Fatal(to)
	}
	linkState, lc = g.start(t, HandlerTestSessionID)
	if _, to := g.callback("code=good&state="+linkState, HandlerTestSessionID, lc); to != "/settings?github=limited" || g.calls != calls {
		t.Fatal(to, g.calls)
	}
}

func TestGitHubMeRejectsAPIKeyAndKeepsRevision(t *testing.T) {
	g := newGitHubTest(t)
	plain, _ := seedAPIKey(t, g.repo, 1, "cli")
	for method, path := range map[string]string{"GET": "/api/users/me/github", "POST": "/api/users/me/github/start"} {
		if w := requestWithAPIKey(g.h, method, path, "{}", plain); w.Code != 401 {
			t.Fatal(path, w.Code)
		}
	}
	r := httptest.NewRequest("POST", "/api/users/me/github/start", nil)
	if !newPatternMatcher(revisionBumpExclusions)(r) {
		t.Fatal("link start must not bump the board revision")
	}
}

func TestGitHubLoginStartDropsUnfinishedLink(t *testing.T) {
	g := newGitHubTest(t)
	_, link := g.start(t, HandlerTestSessionID)
	w := g.do("GET", "/api/auth/github/start", "", link)
	for _, c := range w.Result().Cookies() {
		if c.Name == link.Name && c.MaxAge == -1 {
			return
		}
	}
	t.Fatal("link state cookie kept", w.Result().Cookies())
}

// failingGitHubRepo fails one step of the callback.
type failingGitHubRepo struct {
	*memoryRepo
	fail string
}

func (r failingGitHubRepo) err(step string) error {
	if r.fail == step {
		return errors.New("boom")
	}
	return nil
}
func (r failingGitHubRepo) UserByGitHubID(ctx context.Context, id int64) (User, error) {
	if err := r.err("lookup"); err != nil {
		return User{}, err
	}
	return r.memoryRepo.UserByGitHubID(ctx, id)
}
func (r failingGitHubRepo) CreateSession(ctx context.Context, id int64, now time.Time) (Session, error) {
	if err := r.err("session"); err != nil {
		return Session{}, err
	}
	return r.memoryRepo.CreateSession(ctx, id, now)
}
func (r failingGitHubRepo) LinkGitHub(ctx context.Context, id, githubID int64) error {
	if err := r.err("link"); err != nil {
		return err
	}
	return r.memoryRepo.LinkGitHub(ctx, id, githubID)
}
func (r failingGitHubRepo) GitHubLinked(ctx context.Context, id int64) (bool, error) {
	if err := r.err("status"); err != nil {
		return false, err
	}
	return r.memoryRepo.GitHubLinked(ctx, id)
}

func TestGitHubRepositoryFailures(t *testing.T) {
	for _, step := range []string{"lookup", "session", "link", "status", "expired"} {
		t.Run(step, func(t *testing.T) {
			g := newGitHubTest(t)
			repo := failingGitHubRepo{memoryRepo: g.repo, fail: step}
			g.h = NewHandler(repo, WithClock(func() time.Time { return *g.now }), WithGitHubLogin("cid", "sec"),
				WithPublicOrigin("https://board.example"), func(h *handler) {
					h.github.webBase, h.github.apiBase, h.github.attempts = g.fake, g.fake, g.limiter
				})
			switch step {
			case "status":
				if w := g.do("GET", "/api/users/me/github", HandlerTestSessionID); w.Code != 500 {
					t.Fatal(w.Code)
				}
			case "link", "expired":
				state, c := g.start(t, HandlerTestSessionID)
				if step == "expired" {
					// The user is disabled between the start and the return from GitHub.
					g.repo.users[0].Disabled = true
				}
				if _, to := g.callback("code=good&state="+state, HandlerTestSessionID, c); to != "/settings?github=failed" {
					t.Fatal(to)
				}
				if len(g.repo.githubIDs) != 0 {
					t.Fatal("linked", g.repo.githubIDs)
				}
			default:
				if err := g.repo.LinkGitHub(context.Background(), 1, g.id); err != nil {
					t.Fatal(err)
				}
				state, c := g.start(t, "")
				if w, to := g.callback("code=good&state="+state, "", c); to != failedLogin || sessionCookieOf(w) != "" {
					t.Fatal(to)
				}
				if g.limiter.failures != 0 {
					t.Fatal("a server error must not count as a failed login")
				}
			}
		})
	}
}

func TestGitHubLoginWithoutReturnURL(t *testing.T) {
	g := newGitHubTest(t)
	if err := g.repo.LinkGitHub(context.Background(), 1, g.id); err != nil {
		t.Fatal(err)
	}
	start := g.do("GET", "/api/auth/github/start", "")
	u, err := url.Parse(start.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	w, to := g.callback("code=good&state="+u.Query().Get("state"), "", start.Result().Cookies()...)
	if to != "/login" || sessionCookieOf(w) == "" {
		t.Fatal(to)
	}
}

func TestGitHubUnconfiguredMessage(t *testing.T) {
	g := &gitHubTest{h: NewHandler(fresh())}
	if w := g.do("GET", "/api/auth/github/start", ""); !strings.Contains(w.Body.String(), `"GitHubログインは設定されていません。"`) {
		t.Fatal(w.Body)
	}
}

func TestGitHubAuditsFailures(t *testing.T) {
	audit := withAuditLog(t)
	g := newGitHubTest(t)
	for range 6 {
		state, c := g.start(t, "")
		g.callback("code=bad&state="+state, "", c)
	}
	for _, outcome := range []string{"failure", "locked"} {
		found := false
		for line := range strings.Lines(audit.String()) {
			found = found || strings.Contains(line, `"auth.login"`) && strings.Contains(line, `"`+outcome+`"`) &&
				strings.Contains(line, `"auth_method":"github"`)
		}
		if !found {
			t.Fatal(outcome, audit.String())
		}
	}
}

func TestGitHubReportsSuccessToTheLimiter(t *testing.T) {
	for _, session := range []string{"", HandlerTestSessionID} {
		g := newGitHubTest(t)
		if session == "" {
			if err := g.repo.LinkGitHub(context.Background(), 1, g.id); err != nil {
				t.Fatal(err)
			}
		}
		state, c := g.start(t, session)
		if _, to := g.callback("code=good&state="+state, session, c); strings.Contains(to, "failed") || g.limiter.successes != 1 {
			t.Fatal(to, g.limiter.successes)
		}
	}
}

func TestGitHubStateCookieNamesOnHTTP(t *testing.T) {
	g := newGitHubTest(t)
	for session, want := range map[string]string{"": "sb_github_login", HandlerTestSessionID: "sb_github_link"} {
		w := httptest.NewRecorder()
		newOAuthState(w, httptest.NewRequest("GET", "/", nil), "github", session, "", *g.now)
		if c := w.Result().Cookies()[0]; c.Name != want || c.Secure {
			t.Fatal(c)
		}
	}
}
