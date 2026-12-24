package kanban

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func issueOAuthState(t *testing.T, session, returnURL string, now time.Time) (string, string, *http.Cookie) {
	t.Helper()
	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set("X-Forwarded-Proto", "https")
	sent, verifier := newOAuthState(w, r, "github", session, returnURL, now)
	cookies := w.Result().Cookies()
	if len(cookies) != 1 || sent == "" || len(verifier) < 43 {
		t.Fatal(cookies, sent, verifier)
	}
	return sent, verifier, cookies[0]
}

func matchOAuth(c *http.Cookie, state, session string, now time.Time) (string, string, bool, bool, []*http.Cookie) {
	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set("X-Forwarded-Proto", "https")
	r.AddCookie(c)
	verifier, returnURL, link, ok := takeOAuthState(w, r, "github", state, session, now)
	return verifier, returnURL, link, ok, w.Result().Cookies()
}

func TestOAuthState(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	sent, verifier, c := issueOAuthState(t, "", "/items/1?project=2", now)
	if c.Name != "__Host-sb_github_login" || !c.HttpOnly || !c.Secure || c.Path != "/" || c.SameSite != http.SameSiteLaxMode || c.MaxAge != 600 {
		t.Fatal(c)
	}
	v, ret, link, ok, cleared := matchOAuth(c, sent, "any-session", now.Add(9*time.Minute))
	if !ok || link || v != verifier || ret != "/items/1?project=2" || len(cleared) != 1 || cleared[0].MaxAge != -1 {
		t.Fatal(v, ret, link, ok, cleared)
	}
	for name, bad := range map[string]struct {
		state string
		at    time.Time
	}{
		"wrong state": {sent + "x", now},
		"empty state": {"", now},
		"expired":     {sent, now.Add(10 * time.Minute)},
		"future":      {sent, now.Add(-time.Second)},
	} {
		if _, _, _, ok, cleared := matchOAuth(c, bad.state, "", bad.at); ok || len(cleared) != 0 {
			t.Fatal(name, ok, cleared)
		}
	}

	sent, _, c = issueOAuthState(t, "session-a", "", now)
	if c.Name != "__Host-sb_github_link" || strings.Contains(c.Value, sent) {
		t.Fatal("link state must be bound to the session", c)
	}
	if _, _, link, ok, _ := matchOAuth(c, sent, "session-a", now); !ok || !link {
		t.Fatal("link", link, ok)
	}
	for _, session := range []string{"", "session-b"} {
		if _, _, link, ok, cleared := matchOAuth(c, sent, session, now); ok || !link || len(cleared) != 0 {
			t.Fatal("other session", session)
		}
	}
	w, r := httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil)
	r.AddCookie(c)
	if _, _, link, ok := takeOAuthState(w, r, "apple", sent, "session-a", now); ok || link {
		t.Fatal("a cookie of another provider matched")
	}
	_, _, c = issueOAuthState(t, "", "/"+strings.Repeat("a", 512), now)
	stored := strings.Split(c.Value, ".")
	if stored[len(stored)-1] != "" {
		t.Fatal("long returnURL kept")
	}
}
