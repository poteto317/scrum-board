package kanban

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestAuthLoginLogoutMe(t *testing.T) {
	repo := fresh()
	h := NewHandler(repo)

	w := requestAnon(h, "POST", "/api/auth/login", `{"loginName":"admin","password":"test-password"}`)
	if w.Code != 200 {
		t.Fatalf("login status=%d body=%s", w.Code, w.Body)
	}
	var pub UserPublic
	if err := json.Unmarshal(w.Body.Bytes(), &pub); err != nil {
		t.Fatal(err)
	}
	if pub.LoginName != "admin" || pub.Role != RoleAdmin {
		t.Fatalf("unexpected user %#v", pub)
	}
	cookie := findSessionCookie(w)
	if cookie == nil || !cookie.HttpOnly || cookie.Path != "/" || cookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("bad cookie: %#v", cookie)
	}
	if cookie.Secure {
		t.Fatal("Secure must not be set on plain HTTP")
	}
	if strings.Contains(w.Body.String(), "test-password") || strings.Contains(w.Body.String(), "$2a$") {
		t.Fatal("response leaked secret")
	}

	me := requestWithCookie(h, "GET", "/api/auth/me", "", cookie.Value)
	if me.Code != 200 {
		t.Fatalf("me=%d %s", me.Code, me.Body)
	}

	fail := requestAnon(h, "POST", "/api/auth/login", `{"loginName":"admin","password":"wrong"}`)
	if fail.Code != 401 || !strings.Contains(fail.Body.String(), msgLoginFailed) {
		t.Fatalf("bad login: %d %s", fail.Code, fail.Body)
	}
	if strings.Contains(fail.Body.String(), "test-password") {
		t.Fatal("failure leaked password")
	}

	disabled := fresh()
	disabled.users[0].Disabled = true
	w = requestAnon(NewHandler(disabled), "POST", "/api/auth/login", `{"loginName":"admin","password":"test-password"}`)
	if w.Code != 401 || !strings.Contains(w.Body.String(), msgLoginFailed) {
		t.Fatalf("disabled login=%d %s", w.Code, w.Body)
	}

	out := requestWithCookie(h, "POST", "/api/auth/logout", "", cookie.Value)
	if out.Code != 204 {
		t.Fatalf("logout=%d", out.Code)
	}
	if got := out.Header().Get("Clear-Site-Data"); got != `"cache"` {
		t.Fatalf("Clear-Site-Data=%q", got)
	}
	me = requestWithCookie(h, "GET", "/api/auth/me", "", cookie.Value)
	if me.Code != 401 {
		t.Fatalf("me after logout=%d", me.Code)
	}
	// Older browsers can resend cached credentials without Fetch Metadata.
	replay := httptest.NewRequest("GET", "/api/auth/me", nil)
	replay.Header.Set("User-Agent", "Mozilla/5.0 (iPhone)")
	replay.AddCookie(cookie)
	replay.SetBasicAuth("admin", "test-password")
	after := httptest.NewRecorder()
	h.ServeHTTP(after, replay)
	if after.Code != 401 {
		t.Fatalf("browser Basic after logout=%d", after.Code)
	}

}

func TestSessionCookieSecureFollowsForwardedProto(t *testing.T) {
	h := NewHandler(fresh())
	loginWithProto := func(proto string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/api/auth/login", strings.NewReader(`{"loginName":"admin","password":"test-password"}`))
		r.Header.Set("Content-Type", "application/json")
		if proto != "" {
			r.Header.Set("X-Forwarded-Proto", proto)
		}
		h.ServeHTTP(w, r)
		return w
	}

	t.Run("https login and logout set Secure", func(t *testing.T) {
		loginHTTPS := loginWithProto("https")
		if loginHTTPS.Code != 200 {
			t.Fatalf("login status=%d body=%s", loginHTTPS.Code, loginHTTPS.Body)
		}
		secureCookie := findSessionCookie(loginHTTPS)
		if secureCookie == nil || !secureCookie.Secure {
			t.Fatalf("login cookie Secure want true: %#v", secureCookie)
		}
		logoutHTTPS := httptest.NewRecorder()
		rLogout := httptest.NewRequest("POST", "/api/auth/logout", nil)
		rLogout.Header.Set("Content-Type", "application/json")
		rLogout.Header.Set("X-Forwarded-Proto", "https")
		rLogout.AddCookie(&http.Cookie{Name: SessionCookieName, Value: secureCookie.Value})
		h.ServeHTTP(logoutHTTPS, rLogout)
		if logoutHTTPS.Code != 204 {
			t.Fatalf("logout status=%d", logoutHTTPS.Code)
		}
		cleared := findSessionCookie(logoutHTTPS)
		if cleared == nil || !cleared.Secure {
			t.Fatalf("logout clear cookie Secure want true: %#v", cleared)
		}
	})

	t.Run("http forwarded proto leaves Secure unset", func(t *testing.T) {
		w := loginWithProto("http")
		if w.Code != 200 {
			t.Fatalf("login status=%d", w.Code)
		}
		c := findSessionCookie(w)
		if c == nil || c.Secure {
			t.Fatalf("Secure want false: %#v", c)
		}
	})
}

func TestSessionMiddlewareExemptAndRequired(t *testing.T) {
	h := NewHandler(fresh())
	if w := requestAnon(h, "GET", "/api/public-config", ""); w.Code != 200 {
		t.Fatalf("public-config=%d", w.Code)
	}
	if w := requestAnon(h, "GET", "/api/health", ""); w.Code != 200 {
		t.Fatalf("health=%d", w.Code)
	}
	if w := requestAnon(h, "POST", "/api/trash/purge", "{}"); w.Code != 403 {
		t.Fatalf("purge anon without token=%d body=%s", w.Code, w.Body)
	}
	if w := requestScheduler(h, "POST", "/api/trash/purge", "{}"); w.Code != 200 {
		t.Fatalf("purge scheduler=%d body=%s", w.Code, w.Body)
	}
	if w := requestAnon(h, "POST", "/api/ai-chat-images/purge", "{}"); w.Code != 403 {
		t.Fatalf("ai-chat-images purge anon without token=%d body=%s", w.Code, w.Body)
	}
	if w := requestScheduler(h, "POST", "/api/ai-chat-images/purge", "{}"); w.Code != 200 {
		t.Fatalf("ai-chat-images purge scheduler=%d body=%s", w.Code, w.Body)
	}
	if w := requestAnon(h, "POST", "/api/sessions/purge", "{}"); w.Code != 403 {
		t.Fatalf("sessions purge anon without token=%d body=%s", w.Code, w.Body)
	}
	if w := requestScheduler(h, "POST", "/api/sessions/purge", "{}"); w.Code != 200 {
		t.Fatalf("sessions purge scheduler=%d body=%s", w.Code, w.Body)
	}
	if w := requestAnon(h, "POST", "/api/recurring/run", "{}"); w.Code != 403 {
		t.Fatalf("recurring run anon=%d body=%s", w.Code, w.Body)
	}
	if w := requestScheduler(h, "POST", "/api/recurring/run", "{}"); w.Code != 200 {
		t.Fatalf("recurring run scheduler=%d body=%s", w.Code, w.Body)
	}
	if w := requestAnon(h, "POST", "/api/archive/auto-archive", "{}"); w.Code != 403 {
		t.Fatalf("archive auto-run anon=%d body=%s", w.Code, w.Body)
	}
	if w := requestScheduler(h, "POST", "/api/archive/auto-archive", "{}"); w.Code != 200 {
		t.Fatalf("archive auto-run scheduler=%d body=%s", w.Code, w.Body)
	}
	if w := requestAnon(h, "POST", "/api/sprints/run-weekly", "{}"); w.Code != 403 {
		t.Fatalf("sprints run-weekly anon=%d body=%s", w.Code, w.Body)
	}
	if w := requestScheduler(h, "POST", "/api/sprints/run-weekly", "{}"); w.Code != 200 {
		t.Fatalf("sprints run-weekly scheduler=%d body=%s", w.Code, w.Body)
	}
	if w := requestWithCookie(h, "POST", "/api/archive/auto-archive", "{}", HandlerTestSessionID); w.Code != 200 {
		t.Fatalf("archive auto-run admin=%d body=%s", w.Code, w.Body)
	}
	if w := requestAnon(h, "GET", "/api/board", ""); w.Code != 401 {
		t.Fatalf("board anon=%d", w.Code)
	}
	if w := request(h, "GET", "/api/board", ""); w.Code != 200 {
		t.Fatalf("board auth=%d body=%s", w.Code, w.Body)
	}
}

func TestDisableUserDeletesSessions(t *testing.T) {
	repo := fresh()
	h := NewHandler(repo)
	member, err := repo.CreateUser(t.Context(), UserCreateInput{
		LoginName: "m1", Password: "password1", DisplayName: "Member", Role: RoleMember,
	})
	if err != nil {
		t.Fatal(err)
	}
	sess, err := repo.CreateSession(t.Context(), member.ID, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	dis := true
	if _, err := repo.UpdateUser(t.Context(), member.ID, UserPatch{Disabled: &dis}, 1); err != nil {
		t.Fatal(err)
	}
	if w := requestWithCookie(h, "GET", "/api/auth/me", "", sess.ID); w.Code != 401 {
		t.Fatalf("disabled session me=%d", w.Code)
	}
}

func TestBasicRejectedAndPublicItemsRequireAuthentication(t *testing.T) {
	repo := fresh()
	card, err := repo.CreateItem(t.Context(), ItemInput{ColumnID: 1, Title: "pub"})
	if err != nil {
		t.Fatal(err)
	}
	card.ViewAccess = ViewAccessPublic
	repo.cards[card.ID] = card
	key, _ := seedAPIKey(t, repo, 1, "read")
	h := NewHandler(repo)
	byNumber := "/api/items/by-number/" + strconv.FormatInt(card.Number, 10)
	for _, path := range []string{"/api/auth/me", "/api/board", "/api/items/" + strconv.FormatInt(card.ID, 10), byNumber, byNumber + "/attachments"} {
		t.Run(path, func(t *testing.T) {
			if w := requestAnon(h, "GET", path, ""); w.Code != 401 {
				t.Fatalf("anonymous=%d", w.Code)
			}
			if w := requestWithBasic(h, "GET", path, "", "admin", "test-password"); w.Code != 401 || w.Header().Get("WWW-Authenticate") != "" {
				t.Fatalf("basic=%d", w.Code)
			}
			if w := request(h, "GET", path, ""); w.Code != 200 {
				t.Fatalf("session=%d", w.Code)
			}
			if w := requestWithAPIKey(h, "GET", path, "", key); w.Code != 200 {
				t.Fatalf("api key=%d", w.Code)
			}
		})
	}
}

func TestClientIP(t *testing.T) {
	cases := []struct {
		name   string
		realIP string
		xff    string
		remote string
		want   string
	}{
		{name: "real-ip wins", realIP: "10.0.0.5", xff: "1.1.1.1, 2.2.2.2", remote: "127.0.0.1:1234", want: "10.0.0.5"},
		{name: "xff first hop", xff: "1.1.1.1, 2.2.2.2", remote: "127.0.0.1:1234", want: "1.1.1.1"},
		{name: "remote host", remote: "192.0.2.1:9999", want: "192.0.2.1"},
		{name: "remote bare", remote: "192.0.2.1", want: "192.0.2.1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/", nil)
			if tc.realIP != "" {
				r.Header.Set("X-Real-IP", tc.realIP)
			}
			if tc.xff != "" {
				r.Header.Set("X-Forwarded-For", tc.xff)
			}
			r.RemoteAddr = tc.remote
			if got := clientIP(r); got != tc.want {
				t.Fatalf("got %q want %q", got, tc.want)
			}
		})
	}
}

// formLoginReq posts a JSON form login from the given client IP (the form-login counterpart of basicReq).
func formLoginReq(h http.Handler, loginName, password, ip string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/api/auth/login", strings.NewReader(`{"loginName":"`+loginName+`","password":"`+password+`"}`))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-Real-IP", ip)
	h.ServeHTTP(w, r)
	return w
}

func TestAuthLoginIPRateLimitBlocksOtherLogin(t *testing.T) {
	h := NewHandler(fresh())
	const ip = "203.0.113.9"
	for i := 0; i < loginFailureLimit; i++ {
		if w := formLoginReq(h, "admin", "wrong-password", ip); w.Code != 401 {
			t.Fatalf("fail %d: %d", i+1, w.Code)
		}
	}
	if w := formLoginReq(h, "other", "wrong-password", ip); w.Code != 429 {
		t.Fatalf("same IP other login want 429 got %d %s", w.Code, w.Body)
	}
}

// 他人（別の IP）の失敗で自分のログインが止まらない（#171）。（L-095）
func TestAuthLoginLockDoesNotSpanIPs(t *testing.T) {
	h := NewHandler(fresh())
	const ipA, ipB = "203.0.113.50", "203.0.113.60"
	for i := 0; i < loginFailureLimit; i++ {
		if w := formLoginReq(h, "admin", "wrong-password", ipA); w.Code != 401 {
			t.Fatalf("fail %d: %d", i+1, w.Code)
		}
	}
	if w := formLoginReq(h, "admin", "test-password", ipB); w.Code != 200 {
		t.Fatalf("another IP must log in, got %d", w.Code)
	}
	if w := formLoginReq(h, "admin", "test-password", ipA); w.Code != 429 {
		t.Fatalf("the failing IP stays locked, got %d", w.Code)
	}
}

func TestLoginPasswordHash(t *testing.T) {
	u := User{PasswordHash: "real-hash", Disabled: false}
	if got := loginPasswordHash(u, nil); got != "real-hash" {
		t.Fatalf("enabled=%q", got)
	}
	u.Disabled = true
	if got := loginPasswordHash(u, nil); got != loginDummyHash {
		t.Fatal("disabled should use dummy")
	}
	if got := loginPasswordHash(User{}, ErrNotFound); got != loginDummyHash {
		t.Fatal("missing should use dummy")
	}
}

func TestAuthLoginUnknownUserMessage(t *testing.T) {
	h := NewHandler(fresh())
	w := requestAnon(h, "POST", "/api/auth/login", `{"loginName":"no-such-user","password":"anything1"}`)
	if w.Code != 401 || !strings.Contains(w.Body.String(), msgLoginFailed) {
		t.Fatalf("unknown=%d %s", w.Code, w.Body)
	}
}

func TestAuthLoginRateLimited(t *testing.T) {
	h := NewHandler(fresh())
	body := `{"loginName":"admin","password":"wrong-password"}`
	for i := 0; i < loginFailureLimit; i++ {
		w := requestAnon(h, "POST", "/api/auth/login", body)
		if w.Code != 401 {
			t.Fatalf("fail %d: status=%d %s", i+1, w.Code, w.Body)
		}
	}
	locked := requestAnon(h, "POST", "/api/auth/login", body)
	if locked.Code != 429 || !strings.Contains(locked.Body.String(), msgLoginRateLimited) {
		t.Fatalf("locked=%d %s", locked.Code, locked.Body)
	}
	ok := requestAnon(h, "POST", "/api/auth/login", `{"loginName":"admin","password":"test-password"}`)
	if ok.Code != 429 {
		t.Fatalf("correct password while locked should still 429, got %d", ok.Code)
	}
}

func findSessionCookie(w *httptest.ResponseRecorder) *http.Cookie {
	for _, c := range w.Result().Cookies() {
		if c.Name == SessionCookieName {
			return c
		}
	}
	return nil
}
