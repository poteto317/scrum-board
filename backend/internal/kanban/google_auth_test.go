package kanban

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const googleLoginPath = "/api/auth/google"
const googleLinkPath = "/api/users/me/google"

func googleTestHandler(repo Repository, now *time.Time) http.Handler {
	return NewHandler(repo, WithClock(func() time.Time { return *now }), WithGoogleClientID("client"), func(h *handler) {
		h.google.verify = func(_ context.Context, raw, client, nonce string, _ time.Time) (string, error) {
			if client != "client" || raw != "token-"+nonce {
				return "", errors.New("invalid")
			}
			return "subject", nil
		}
	})
}

func googleTestRequest(h http.Handler, method, path, token, session string, cookie *http.Cookie) *httptest.ResponseRecorder {
	body, _ := json.Marshal(map[string]string{"idToken": token})
	r := httptest.NewRequest(method, path, strings.NewReader(string(body)))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-Forwarded-Proto", "https")
	if session != "" {
		r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: session})
	}
	if cookie != nil {
		r.AddCookie(cookie)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func googleTestChallenge(t *testing.T, h http.Handler, session string) (string, *http.Cookie) {
	t.Helper()
	path := googleLoginPath + "/challenge"
	if session != "" {
		path = googleLinkPath
	}
	w := googleTestRequest(h, "GET", path, "", session, nil)
	var challenge struct{ Nonce string }
	cookies := w.Result().Cookies()
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &challenge) != nil || challenge.Nonce == "" || len(cookies) != 1 {
		t.Fatalf("challenge %d %s", w.Code, w.Body)
	}
	c := cookies[0]
	if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteStrictMode || c.MaxAge != 300 || !strings.HasPrefix(c.Name, "__Host-") {
		t.Fatal("unsafe cookie")
	}
	return "token-" + challenge.Nonce, c
}

func TestGoogleExchangeAndLink(t *testing.T) {
	audit := withAuditLog(t)
	repo := fresh()
	now := time.Now()
	h := googleTestHandler(repo, &now)
	if w := requestAnon(h, "GET", "/api/public-config", ""); !strings.Contains(w.Body.String(), `"googleClientId":"client"`) {
		t.Fatal(w.Body)
	}
	login, c := googleTestChallenge(t, h, "")
	if w := googleTestRequest(h, "POST", googleLoginPath, login, "", c); w.Code != 401 || len(repo.users) != 1 {
		t.Fatal("unlinked user")
	}
	link, lc := googleTestChallenge(t, h, HandlerTestSessionID)
	if w := googleTestRequest(h, "POST", googleLinkPath, login, HandlerTestSessionID, c); w.Code != 400 {
		t.Fatal("wrong purpose", w.Code)
	}
	repo.putSession(Session{ID: "other", UserID: 1, ExpiresAt: now.Add(time.Hour)})
	if w := googleTestRequest(h, "POST", googleLinkPath, link, "other", lc); w.Code != 400 {
		t.Fatal("wrong session", w.Code)
	}
	link, lc = googleTestChallenge(t, h, HandlerTestSessionID)
	if w := googleTestRequest(h, "POST", googleLinkPath, link, HandlerTestSessionID, lc); w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	if w := googleTestRequest(h, "GET", googleLinkPath, "", HandlerTestSessionID, nil); !strings.Contains(w.Body.String(), `"linked":true`) || strings.Contains(w.Body.String(), "nonce") {
		t.Fatal(w.Body)
	}
	if !strings.Contains(audit.String(), `"event":"google.link"`) || strings.Contains(audit.String(), link) || strings.Contains(audit.String(), "subject") {
		t.Fatal("Google link audit must omit credentials")
	}
	login, c = googleTestChallenge(t, h, "")
	w := googleTestRequest(h, "POST", googleLoginPath, login, "", c)
	if w.Code != 200 || strings.Contains(w.Body.String(), login) {
		t.Fatal(w.Code, w.Body)
	}
	for _, cookie := range w.Result().Cookies() {
		if cookie.Name == SessionCookieName && cookie.HttpOnly && cookie.Value != "" {
			return
		}
	}
	t.Fatal("no session")
}

func TestGoogleAccessAndExpiry(t *testing.T) {
	repo := fresh()
	now := time.Now()
	h := googleTestHandler(repo, &now)
	plain, _ := seedAPIKey(t, repo, 1, "cli")
	for _, method := range []string{"GET", "POST"} {
		if w := requestWithAPIKey(h, method, googleLinkPath, "{}", plain); w.Code != 401 {
			t.Fatal(method, w.Code)
		}
	}
	if w := requestAnon(NewHandler(repo), "GET", googleLoginPath+"/challenge", ""); w.Code != 503 {
		t.Fatal(w.Code)
	}
	r := httptest.NewRequest("POST", googleLoginPath, strings.NewReader("{}"))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "https://unrelated.example")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal("origin", w.Code)
	}
	token, c := googleTestChallenge(t, h, HandlerTestSessionID)
	now = now.Add(300 * time.Second)
	if w := googleTestRequest(h, "POST", googleLinkPath, token, HandlerTestSessionID, c); w.Code != 400 {
		t.Fatal("expired", w.Code)
	}
	token, c = googleTestChallenge(t, h, HandlerTestSessionID)
	now = now.Add(299 * time.Second)
	if w := googleTestRequest(h, "POST", googleLinkPath, token, HandlerTestSessionID, c); w.Code != 200 {
		t.Fatal("valid", w.Code, w.Body)
	}
	h = googleTestHandler(repo, &now)
	for i := 0; i < loginFailureLimit; i++ {
		if w := googleTestRequest(h, "POST", googleLoginPath, "bad", "", nil); w.Code != 401 {
			t.Fatal(w.Code)
		}
	}
	if w := googleTestRequest(h, "POST", googleLoginPath, "bad", "", nil); w.Code != 429 {
		t.Fatal(w.Code)
	}
}

type googleLookupFailure struct{ Repository }

func (googleLookupFailure) UserByGoogleSubject(context.Context, string) (User, error) {
	return User{}, errors.New("storage unavailable")
}

func TestGoogleLookupFailureDoesNotLockOutClient(t *testing.T) {
	now := time.Now()
	h := googleTestHandler(googleLookupFailure{fresh()}, &now)
	for i := 0; i <= loginFailureLimit; i++ {
		token, c := googleTestChallenge(t, h, "")
		w := googleTestRequest(h, "POST", googleLoginPath, token, "", c)
		if w.Code != http.StatusInternalServerError || strings.Contains(w.Body.String(), "storage unavailable") {
			t.Fatalf("lookup failure: %d %s", w.Code, w.Body)
		}
	}
}
