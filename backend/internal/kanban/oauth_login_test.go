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

// oauthCase spells out what the outside sees for one provider. The values are literals, not built
// from the key, so that a change of a name shows up here.
type oauthCase struct {
	name                                           string
	startPath, callbackPath, linkPath, linkStart   string
	loginFailed, loginFailedReturn, loginLimited   string
	linked, conflict, linkFailed, linkLimited      string
	loginCookie, linkCookie, authMethod, linkEvent string
	offMessage, configFlag, cancelled              string
	serve                                          func(*oauthTest, http.ResponseWriter, *http.Request)
	enable                                         func(*oauthTest) []Option
}

var oauthCases = []oauthCase{
	{
		name: "github", startPath: "/api/auth/github/start", callbackPath: "/api/auth/github/callback",
		linkPath: "/api/users/me/github", linkStart: "/api/users/me/github/start",
		loginFailed: "/login?github=failed", loginFailedReturn: "/login?github=failed&returnUrl=%2Fitems%2F1",
		loginLimited: "/login?github=limited&returnUrl=%2Fitems%2F1",
		linked:       "/settings?github=linked", conflict: "/settings?github=conflict",
		linkFailed: "/settings?github=failed", linkLimited: "/settings?github=limited",
		loginCookie: "sb_github_login", linkCookie: "sb_github_link",
		authMethod: `"auth_method":"github"`, linkEvent: `"event":"github.link"`,
		offMessage: `"GitHubログインは設定されていません。"`, configFlag: `"githubLogin":true`, cancelled: "access_denied",
		serve: serveFakeGitHub,
		enable: func(o *oauthTest) []Option {
			return []Option{WithGitHubLogin("cid", "sec"), func(h *handler) {
				h.github.webBase, h.github.apiBase = o.fake, o.fake
				if o.limiter != nil {
					h.github.attempts = o.limiter
				}
			}}
		},
	},
	{
		name: "apple", startPath: "/api/auth/apple/start", callbackPath: "/api/auth/apple/callback",
		linkPath: "/api/users/me/apple", linkStart: "/api/users/me/apple/start",
		loginFailed: "/login?apple=failed", loginFailedReturn: "/login?apple=failed&returnUrl=%2Fitems%2F1",
		loginLimited: "/login?apple=limited&returnUrl=%2Fitems%2F1",
		linked:       "/settings?apple=linked", conflict: "/settings?apple=conflict",
		linkFailed: "/settings?apple=failed", linkLimited: "/settings?apple=limited",
		loginCookie: "sb_apple_login", linkCookie: "sb_apple_link",
		authMethod: `"auth_method":"apple"`, linkEvent: `"event":"apple.link"`,
		offMessage: `"Appleログインは設定されていません。"`, configFlag: `"appleLogin":true`, cancelled: "user_cancelled_authorize",
		serve: serveFakeApple,
		enable: func(o *oauthTest) []Option {
			return []Option{WithAppleLogin(testAppleConfig()), func(h *handler) {
				h.apple.base = o.fake
				if o.limiter != nil {
					h.apple.attempts = o.limiter
				}
			}}
		},
	},
	{
		name: "x", startPath: "/api/auth/x/start", callbackPath: "/api/auth/x/callback",
		linkPath: "/api/users/me/x", linkStart: "/api/users/me/x/start",
		loginFailed: "/login?x=failed", loginFailedReturn: "/login?x=failed&returnUrl=%2Fitems%2F1",
		loginLimited: "/login?x=limited&returnUrl=%2Fitems%2F1",
		linked:       "/settings?x=linked", conflict: "/settings?x=conflict",
		linkFailed: "/settings?x=failed", linkLimited: "/settings?x=limited",
		loginCookie: "sb_x_login", linkCookie: "sb_x_link",
		authMethod: `"auth_method":"x"`, linkEvent: `"event":"x.link"`,
		offMessage: `"Xログインは設定されていません。"`, configFlag: `"xLogin":true`, cancelled: "access_denied",
		serve: serveFakeX,
		enable: func(o *oauthTest) []Option {
			// Settings pasted with spaces around them still work.
			return []Option{WithXLogin(" cid\n", " sec\n"), func(h *handler) {
				h.x.webBase, h.x.apiBase = o.fake, o.fake
				if o.limiter != nil {
					h.x.attempts = o.limiter
				}
			}}
		},
	},
}

func forEachOAuthCase(t *testing.T, run func(*testing.T, oauthCase)) {
	for _, c := range oauthCases {
		t.Run(c.name, func(t *testing.T) { run(t, c) })
	}
}

// oauthTest runs the app against a fake provider. A code is "good." plus the challenge (GitHub, X) or
// nonce (Apple) of the flow it was issued for, which is what ties a code to its flow at the provider.
type oauthTest struct {
	oauthCase
	h       http.Handler
	repo    *memoryRepo
	now     *time.Time
	limiter *countingLimiter
	calls   int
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

func newOAuthTest(t *testing.T, c oauthCase) *oauthTest {
	t.Helper()
	o := startFakeProvider(t, c)
	o.limiter = &countingLimiter{LoginAttemptLimiter: NewMemoryLoginAttemptLimiter()}
	o.build(o.repo)
	return o
}

func startFakeProvider(t *testing.T, c oauthCase) *oauthTest {
	t.Helper()
	// Far from the real time, to notice code that does not use the handler's clock.
	now := time.Now().AddDate(-1, 0, 0)
	o := &oauthTest{oauthCase: c, repo: fresh(), now: &now}
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		o.calls++
		c.serve(o, w, r)
	}))
	t.Cleanup(fake.Close)
	o.fake = fake.URL
	return o
}

func (o *oauthTest) build(repo Repository) {
	o.h = NewHandler(repo, append(o.enable(o), WithClock(func() time.Time { return *o.now }), WithPublicOrigin("https://board.example"))...)
}

func serveFakeGitHub(_ *oauthTest, w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/user" {
		_ = json.NewEncoder(w).Encode(map[string]int64{"id": 42})
		return
	}
	if r.PostFormValue("code") != "good."+sha256Base64URL(r.PostFormValue("code_verifier")) {
		_, _ = w.Write([]byte(`{"error":"bad_verification_code"}`))
		return
	}
	_, _ = w.Write([]byte(`{"access_token":"tok"}`))
}

func serveFakeApple(o *oauthTest, w http.ResponseWriter, r *http.Request) {
	nonce, ok := strings.CutPrefix(r.PostFormValue("code"), "good.")
	if !ok {
		w.WriteHeader(400)
		_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]string{"id_token": fakeIDToken(map[string]any{
		"iss": "https://appleid.apple.com", "aud": "services.id", "exp": o.now.Unix() + 60, "nonce": nonce, "sub": "001.Abc",
	})})
}

func serveFakeX(_ *oauthTest, w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/2/users/me" && r.Header.Get("Authorization") == "Bearer tok" {
		_, _ = w.Write([]byte(`{"data":{"id":"42"}}`))
		return
	}
	id, secret, _ := r.BasicAuth()
	if id != "cid" || secret != "sec" || r.PostFormValue("code") != "good."+sha256Base64URL(r.PostFormValue("code_verifier")) {
		w.WriteHeader(400)
		_, _ = w.Write([]byte(`{"error":"invalid_request"}`))
		return
	}
	_, _ = w.Write([]byte(`{"access_token":"tok"}`))
}

// oauthFlow is one started login or link.
type oauthFlow struct {
	state, code string
	cookie      *http.Cookie
	target      string
}

func (f oauthFlow) good() string { return url.Values{"code": {f.code}, "state": {f.state}}.Encode() }
func (f oauthFlow) bad() string  { return url.Values{"code": {"bad"}, "state": {f.state}}.Encode() }

func (o *oauthTest) do(method, path, session string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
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
	o.h.ServeHTTP(w, r)
	return w
}

// start begins a login, or a link when session is set.
func (o *oauthTest) start(t *testing.T, session string) oauthFlow {
	t.Helper()
	var w *httptest.ResponseRecorder
	var target string
	if session == "" {
		w = o.do("GET", o.startPath+"?returnUrl=%2Fitems%2F1", "")
		target = w.Header().Get("Location")
		if w.Code != 302 || strings.Contains(target, "prompt=") {
			t.Fatal(w.Code, target)
		}
	} else {
		w = o.do("POST", o.linkStart, session)
		var out struct{ URL string }
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil {
			t.Fatal(w.Code, w.Body)
		}
		target = out.URL
	}
	return flowOf(t, w, target)
}

func flowOf(t *testing.T, w *httptest.ResponseRecorder, target string) oauthFlow {
	t.Helper()
	u, err := url.Parse(target)
	cookies := w.Result().Cookies()
	if err != nil || len(cookies) != 1 || u.Query().Get("state") == "" {
		t.Fatal(err, cookies, target)
	}
	q := u.Query()
	return oauthFlow{state: q.Get("state"), code: "good." + q.Get("code_challenge") + q.Get("nonce"), cookie: cookies[0], target: target}
}

func (o *oauthTest) callback(query, session string, cookies ...*http.Cookie) (*httptest.ResponseRecorder, string) {
	w := o.do("GET", o.callbackPath+"?"+query, session, cookies...)
	return w, w.Header().Get("Location")
}

// link links user 1 to the fake account.
func (o *oauthTest) link(t *testing.T) {
	t.Helper()
	f := o.start(t, HandlerTestSessionID)
	if _, to := o.callback(f.good(), HandlerTestSessionID, f.cookie); to != o.linked {
		t.Fatal(to)
	}
}

func sessionCookieOf(w *httptest.ResponseRecorder) string {
	for _, c := range w.Result().Cookies() {
		if c.Name == SessionCookieName {
			return c.Value
		}
	}
	return ""
}

func TestOAuthDisabled(t *testing.T) {
	origin := WithPublicOrigin("https://board.example")
	options := map[string]map[string][]Option{
		"github": {
			"none":      nil,
			"no origin": {WithGitHubLogin("cid", "sec")},
			"no secret": {WithGitHubLogin("cid", ""), origin},
			"no client": {WithGitHubLogin("", "sec"), origin},
		},
		"apple": {
			"none":      nil,
			"no origin": {WithAppleLogin(testAppleConfig())},
			"no config": {WithAppleLogin(AppleLoginConfig{}), origin},
		},
		"x": {
			"none":         nil,
			"no origin":    {WithXLogin("cid", "sec")},
			"no secret":    {WithXLogin("cid", ""), origin},
			"blank client": {WithXLogin(" \n", "sec"), origin},
		},
	}
	forEachOAuthCase(t, func(t *testing.T, c oauthCase) {
		if len(options[c.name]) == 0 {
			t.Fatal("no cases")
		}
		for name, opts := range options[c.name] {
			t.Run(name, func(t *testing.T) {
				o := &oauthTest{oauthCase: c, h: NewHandler(fresh(), opts...)}
				for _, w := range []*httptest.ResponseRecorder{
					o.do("GET", c.startPath, ""),
					o.do("GET", c.linkPath, HandlerTestSessionID),
					o.do("POST", c.linkStart, HandlerTestSessionID),
				} {
					if w.Code != 503 || !strings.Contains(w.Body.String(), c.offMessage) {
						t.Fatal(w.Code, w.Body)
					}
				}
				if _, to := o.callback("code=good&state=x", ""); to != c.loginFailed {
					t.Fatal(to)
				}
				if w := o.do("GET", "/api/public-config", ""); strings.Contains(w.Body.String(), c.configFlag) {
					t.Fatal(w.Body)
				}
			})
		}
	})
}

func TestOAuthLinkThenLogin(t *testing.T) {
	forEachOAuthCase(t, func(t *testing.T, c oauthCase) {
		audit := withAuditLog(t)
		o := newOAuthTest(t, c)
		if w := o.do("GET", "/api/public-config", ""); !strings.Contains(w.Body.String(), c.configFlag) ||
			strings.Contains(w.Body.String(), "cid") || strings.Contains(w.Body.String(), "services.id") {
			t.Fatal(w.Body)
		}

		f := o.start(t, "")
		w, to := o.callback(f.good(), "", f.cookie)
		if w.Code != 302 || to != c.loginFailedReturn || sessionCookieOf(w) != "" || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("unlinked", w.Code, to)
		}

		if w := o.do("GET", c.linkPath, HandlerTestSessionID); w.Code != 200 || !strings.Contains(w.Body.String(), `"linked":false`) {
			t.Fatal(w.Code, w.Body)
		}
		o.link(t)
		if w := o.do("GET", c.linkPath, HandlerTestSessionID); !strings.Contains(w.Body.String(), `"linked":true`) {
			t.Fatal(w.Body)
		}
		f = o.start(t, HandlerTestSessionID)
		if _, to := o.callback(f.good(), HandlerTestSessionID, f.cookie); to != c.conflict {
			t.Fatal(to)
		}

		f = o.start(t, "")
		w, to = o.callback(f.good(), "", f.cookie)
		if to != "/login?returnUrl=%2Fitems%2F1" || sessionCookieOf(w) == "" {
			t.Fatal(to)
		}
		if me := o.do("GET", "/api/auth/me", sessionCookieOf(w)); me.Code != 200 {
			t.Fatal(me.Code)
		}
		// One success for the link, one for the login.
		if o.limiter.successes != 2 {
			t.Fatal("successes", o.limiter.successes)
		}
		for _, want := range []string{c.linkEvent, c.authMethod} {
			if !strings.Contains(audit.String(), want) {
				t.Fatal(want, audit.String())
			}
		}
		for _, secret := range []string{`"tok"`, f.state, f.code, "id_token"} {
			if strings.Contains(audit.String(), secret) {
				t.Fatal("leak", secret)
			}
		}

		o.repo.users[0].Disabled = true
		f = o.start(t, "")
		if w, to := o.callback(f.good(), "", f.cookie); to != c.loginFailedReturn || sessionCookieOf(w) != "" {
			t.Fatal("disabled", to)
		}
	})
}

func TestOAuthLinkEndsWithTheSession(t *testing.T) {
	forEachOAuthCase(t, func(t *testing.T, c oauthCase) {
		serve, sessionEnds := c.serve, false
		c.serve = func(o *oauthTest, w http.ResponseWriter, r *http.Request) {
			if sessionEnds { // a logout while the provider is being called
				if err := o.repo.DeleteSession(r.Context(), HandlerTestSessionID); err != nil {
					t.Error(err)
				}
			}
			serve(o, w, r)
		}
		o := newOAuthTest(t, c)
		f := o.start(t, HandlerTestSessionID)
		sessionEnds = true
		if _, to := o.callback(f.good(), HandlerTestSessionID, f.cookie); to != c.linkFailed || o.calls == 0 {
			t.Fatal(to, o.calls)
		}
		if len(o.repo.githubIDs)+len(o.repo.oauthSubjects) != 0 {
			t.Fatal("linked", o.repo.githubIDs, o.repo.oauthSubjects)
		}
	})
}

// The stored provider names are in people's links and in the README's SQL.
func TestOAuthStoredProviderNames(t *testing.T) {
	subjects := map[string]string{"apple": "001.Abc", "x": "42"}
	forEachOAuthCase(t, func(t *testing.T, c oauthCase) {
		subject, ok := subjects[c.name]
		if !ok {
			return // GitHub has its own table.
		}
		o := newOAuthTest(t, c)
		o.link(t)
		if u, err := o.repo.UserByOAuthSubject(context.Background(), c.name, subject); err != nil || u.ID != 1 {
			t.Fatal(u, err)
		}
	})
}

func TestOAuthCallbackFailures(t *testing.T) {
	forEachOAuthCase(t, func(t *testing.T, c oauthCase) {
		o := newOAuthTest(t, c)
		login := o.start(t, "")
		for _, query := range []string{"code=good&state=forged", "code=good", ""} {
			w, to := o.callback(query, "", login.cookie)
			if to != c.loginFailed || len(w.Result().Cookies()) != 0 {
				t.Fatal(query, to, w.Result().Cookies())
			}
		}
		link := o.start(t, HandlerTestSessionID)
		o.repo.putSession(Session{ID: "other", UserID: 1, ExpiresAt: o.now.Add(time.Hour)})
		for _, session := range []string{"other", ""} {
			if _, to := o.callback(link.good(), session, link.cookie); to != c.linkFailed {
				t.Fatal(session, to)
			}
		}
		if o.calls != 0 || o.limiter.failures != 0 {
			t.Fatal("unmatched state must not reach the provider or the limiter", o.calls, o.limiter.failures)
		}
		for _, query := range []string{"state=" + login.state, login.good()} { // an error wins over a code
			if _, to := o.callback("error="+c.cancelled+"&"+query, "", login.cookie); to != c.loginFailedReturn || o.calls != 0 {
				t.Fatal(query, to, o.calls)
			}
		}
		if _, to := o.callback(link.bad(), HandlerTestSessionID, link.cookie); to != c.linkFailed {
			t.Fatal(to)
		}
		for range 2 { // with the three above, five failures
			f := o.start(t, "")
			if _, to := o.callback(f.bad(), "", f.cookie); to != c.loginFailedReturn {
				t.Fatal(to)
			}
		}
		calls := o.calls
		f := o.start(t, "")
		if _, to := o.callback(f.good(), "", f.cookie); to != c.loginLimited {
			t.Fatal(to)
		}
		f = o.start(t, HandlerTestSessionID)
		if _, to := o.callback(f.good(), HandlerTestSessionID, f.cookie); to != c.linkLimited || o.calls != calls {
			t.Fatal(to, o.calls)
		}
	})
}

func TestOAuthAuditsFailures(t *testing.T) {
	forEachOAuthCase(t, func(t *testing.T, c oauthCase) {
		audit := withAuditLog(t)
		o := newOAuthTest(t, c)
		for range 6 {
			f := o.start(t, "")
			o.callback(f.bad(), "", f.cookie)
		}
		for outcome, want := range map[string]int{"failure": 5, "locked": 1} {
			got := 0
			for line := range strings.Lines(audit.String()) {
				if strings.Contains(line, `"event":"auth.login"`) && strings.Contains(line, `"outcome":"`+outcome+`"`) &&
					strings.Contains(line, c.authMethod) {
					got++
				}
			}
			if got != want {
				t.Fatal(outcome, got, audit.String())
			}
		}
	})
}

// A code stolen from another flow must not work: PKCE stops it at GitHub and X, the nonce at Apple.
func TestOAuthCodeOfAnotherFlow(t *testing.T) {
	forEachOAuthCase(t, func(t *testing.T, c oauthCase) {
		o := newOAuthTest(t, c)
		o.link(t)
		stolen, own := o.start(t, ""), o.start(t, "")
		own.code = stolen.code
		if w, to := o.callback(own.good(), "", own.cookie); to != c.loginFailedReturn || sessionCookieOf(w) != "" {
			t.Fatal(to)
		}
	})
}

func TestOAuthMeRejectsAPIKeyAndKeepsRevision(t *testing.T) {
	forEachOAuthCase(t, func(t *testing.T, c oauthCase) {
		o := newOAuthTest(t, c)
		plain, _ := seedAPIKey(t, o.repo, 1, "cli")
		for method, path := range map[string]string{"GET": c.linkPath, "POST": c.linkStart} {
			if w := requestWithAPIKey(o.h, method, path, "{}", plain); w.Code != 401 {
				t.Fatal(path, w.Code)
			}
		}
		r := httptest.NewRequest("POST", c.linkStart, nil)
		if !newPatternMatcher(revisionBumpExclusions)(r) {
			t.Fatal("link start must not bump the board revision")
		}
	})
}

func TestOAuthLoginStartDropsUnfinishedLink(t *testing.T) {
	forEachOAuthCase(t, func(t *testing.T, c oauthCase) {
		o := newOAuthTest(t, c)
		link := o.start(t, HandlerTestSessionID)
		w := o.do("GET", c.startPath, "", link.cookie)
		for _, got := range w.Result().Cookies() {
			if got.Name == link.cookie.Name && got.MaxAge == -1 {
				return
			}
		}
		t.Fatal("link state cookie kept", w.Result().Cookies())
	})
}

func TestOAuthStateCookieNames(t *testing.T) {
	forEachOAuthCase(t, func(t *testing.T, c oauthCase) {
		o := newOAuthTest(t, c)
		if got := o.start(t, "").cookie; got.Name != "__Host-"+c.loginCookie || !got.Secure {
			t.Fatal(got)
		}
		if got := o.start(t, HandlerTestSessionID).cookie; got.Name != "__Host-"+c.linkCookie || !got.Secure {
			t.Fatal(got)
		}
		r := httptest.NewRequest("GET", c.startPath, nil) // plain http
		w := httptest.NewRecorder()
		o.h.ServeHTTP(w, r)
		if got := w.Result().Cookies(); len(got) != 1 || got[0].Name != c.loginCookie || got[0].Secure {
			t.Fatal(got)
		}
		r = httptest.NewRequest("POST", c.linkStart, strings.NewReader("{}"))
		r.Header.Set("Content-Type", "application/json")
		r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: HandlerTestSessionID})
		w = httptest.NewRecorder()
		o.h.ServeHTTP(w, r)
		if got := w.Result().Cookies(); len(got) != 1 || got[0].Name != c.linkCookie || got[0].Secure {
			t.Fatal(got)
		}
	})
}

// failingOAuthRepo fails one step of the callback.
type failingOAuthRepo struct {
	*memoryRepo
	fail string
}

func (r failingOAuthRepo) err(step string) error {
	if r.fail == step {
		return errors.New("boom")
	}
	return nil
}

func (r failingOAuthRepo) UserByGitHubID(ctx context.Context, id int64) (User, error) {
	if err := r.err("lookup"); err != nil {
		return User{}, err
	}
	return r.memoryRepo.UserByGitHubID(ctx, id)
}

func (r failingOAuthRepo) UserByOAuthSubject(ctx context.Context, provider, subject string) (User, error) {
	if err := r.err("lookup"); err != nil {
		return User{}, err
	}
	return r.memoryRepo.UserByOAuthSubject(ctx, provider, subject)
}

func (r failingOAuthRepo) CreateSession(ctx context.Context, id int64, now time.Time) (Session, error) {
	if err := r.err("session"); err != nil {
		return Session{}, err
	}
	return r.memoryRepo.CreateSession(ctx, id, now)
}

func (r failingOAuthRepo) LinkGitHub(ctx context.Context, id, githubID int64) error {
	if err := r.err("link"); err != nil {
		return err
	}
	return r.memoryRepo.LinkGitHub(ctx, id, githubID)
}

func (r failingOAuthRepo) LinkOAuth(ctx context.Context, provider string, id int64, subject string) error {
	if err := r.err("link"); err != nil {
		return err
	}
	return r.memoryRepo.LinkOAuth(ctx, provider, id, subject)
}

func (r failingOAuthRepo) GitHubLinked(ctx context.Context, id int64) (bool, error) {
	if err := r.err("status"); err != nil {
		return false, err
	}
	return r.memoryRepo.GitHubLinked(ctx, id)
}

func (r failingOAuthRepo) OAuthLinked(ctx context.Context, provider string, id int64) (bool, error) {
	if err := r.err("status"); err != nil {
		return false, err
	}
	return r.memoryRepo.OAuthLinked(ctx, provider, id)
}

func TestOAuthRepositoryFailures(t *testing.T) {
	forEachOAuthCase(t, func(t *testing.T, c oauthCase) {
		for _, step := range []string{"lookup", "session", "link", "status", "expired"} {
			t.Run(step, func(t *testing.T) {
				o := newOAuthTest(t, c)
				if step == "lookup" || step == "session" {
					o.link(t)
				}
				o.build(failingOAuthRepo{memoryRepo: o.repo, fail: step})
				switch step {
				case "status":
					if w := o.do("GET", c.linkPath, HandlerTestSessionID); w.Code != 500 {
						t.Fatal(w.Code)
					}
				case "link", "expired":
					f := o.start(t, HandlerTestSessionID)
					if step == "expired" {
						// The user is disabled between the start and the return from the provider.
						o.repo.users[0].Disabled = true
					}
					if _, to := o.callback(f.good(), HandlerTestSessionID, f.cookie); to != c.linkFailed {
						t.Fatal(to)
					}
					if len(o.repo.githubIDs)+len(o.repo.oauthSubjects) != 0 {
						t.Fatal("linked", o.repo.githubIDs, o.repo.oauthSubjects)
					}
					// Anyone can make up a session and its state cookie, and X charges for each lookup.
					if step == "expired" && o.calls != 0 {
						t.Fatal("no user behind the session, but the provider was called", o.calls)
					}
				default:
					f := o.start(t, "")
					if w, to := o.callback(f.good(), "", f.cookie); to != c.loginFailedReturn || sessionCookieOf(w) != "" {
						t.Fatal(to)
					}
				}
				if o.limiter.failures != 0 {
					t.Fatal("a server error must not count as a failed login")
				}
			})
		}
	})
}

func TestOAuthLoginWithoutReturnURL(t *testing.T) {
	forEachOAuthCase(t, func(t *testing.T, c oauthCase) {
		o := newOAuthTest(t, c)
		o.link(t)
		start := o.do("GET", c.startPath, "")
		f := flowOf(t, start, start.Header().Get("Location"))
		w, to := o.callback(f.good(), "", f.cookie)
		if to != "/login" || sessionCookieOf(w) == "" {
			t.Fatal(to)
		}
	})
}

// newAllProvidersTest enables every provider in one app, with the limiters the app really uses.
func newAllProvidersTest(t *testing.T) []*oauthTest {
	t.Helper()
	repo := fresh()
	now := time.Now().AddDate(-1, 0, 0)
	opts := []Option{WithClock(func() time.Time { return now }), WithPublicOrigin("https://board.example")}
	var all []*oauthTest
	for _, c := range oauthCases {
		o := startFakeProvider(t, c)
		o.repo, o.now = repo, &now
		opts = append(opts, o.enable(o)...)
		all = append(all, o)
	}
	h := NewHandler(repo, opts...)
	for _, o := range all {
		o.h = h
	}
	return all
}

func TestOAuthProvidersRunSideBySide(t *testing.T) {
	all := newAllProvidersTest(t)
	flows := make([]oauthFlow, len(all))
	var jar []*http.Cookie // a browser sends every cookie to every callback
	for i, o := range all {
		flows[i] = o.start(t, HandlerTestSessionID)
		jar = append(jar, flows[i].cookie)
	}
	for i, o := range all {
		other := all[(i+1)%len(all)]
		for _, c := range other.do("GET", other.startPath, "", flows[i].cookie).Result().Cookies() {
			if c.Name == flows[i].cookie.Name {
				t.Fatal("a login with", other.name, "dropped the link with", o.name)
			}
		}
		if _, to := o.callback(flows[i].good(), HandlerTestSessionID, jar...); to != o.linked {
			t.Fatal(o.name, to)
		}
	}
	jar = nil
	for i, o := range all {
		flows[i] = o.start(t, "")
		jar = append(jar, flows[i].cookie)
	}
	for i, o := range all {
		if w, to := o.callback(flows[i].good(), "", jar...); sessionCookieOf(w) == "" {
			t.Fatal(o.name, to)
		}
	}
}

func TestOAuthLimitsAreSeparate(t *testing.T) {
	for i := range oauthCases {
		all := newAllProvidersTest(t)
		locked := all[i]
		for _, o := range all {
			o.link(t)
		}
		for range 5 {
			f := locked.start(t, "")
			locked.callback(f.bad(), "", f.cookie)
		}
		f := locked.start(t, "")
		if _, to := locked.callback(f.good(), "", f.cookie); to != locked.loginLimited {
			t.Fatal(to)
		}
		for _, o := range all {
			if o == locked {
				continue
			}
			f := o.start(t, "")
			if w, to := o.callback(f.good(), "", f.cookie); sessionCookieOf(w) == "" {
				t.Fatal(locked.name, "locked", o.name, to)
			}
		}
		if w := requestAnon(locked.h, "POST", "/api/auth/login", `{"loginName":"admin","password":"test-password"}`); w.Code != 200 {
			t.Fatal(locked.name, "locked the password login", w.Code)
		}
	}
}

// The callback does not go through trialGate, and the cookie with the state is the visitor's to make.
func TestOAuthCallbackLinksNoTrial(t *testing.T) {
	forEachOAuthCase(t, func(t *testing.T, c oauthCase) {
		enable := c.enable
		c.enable = func(o *oauthTest) []Option {
			return append(enable(o), WithTrial(TrialConfig{Enabled: true, PerDay: 50}))
		}
		o := newOAuthTest(t, c)
		session := memberSession(t, o.repo)
		member := &o.repo.users[len(o.repo.users)-1]
		callback := func(trial *Trial) string {
			member.Trial = nil
			f := o.start(t, session)
			member.Trial = trial
			_, to := o.callback(f.good(), session, f.cookie)
			return to
		}
		trial := newTrial(*o.now)
		if to := callback(&trial); to != c.linkFailed || o.calls != 0 || len(o.repo.githubIDs)+len(o.repo.oauthSubjects) != 0 {
			t.Fatal("a trial", to, o.calls)
		}
		if to := callback(nil); to != c.linked || o.calls == 0 {
			t.Fatal("a member", to, o.calls)
		}
	})
}
