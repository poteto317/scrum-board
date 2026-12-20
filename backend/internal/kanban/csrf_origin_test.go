package kanban

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"strconv"
	"strings"
	"testing"
)

const testPublicOrigin = "https://board.example"

func originReq(method, path, body, origin, fetchSite string) *http.Request {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	if origin != "" {
		r.Header.Set("Origin", origin)
	}
	if fetchSite != "" {
		r.Header.Set("Sec-Fetch-Site", fetchSite)
	}
	return r
}

func TestRequestFromAllowedOrigin(t *testing.T) {
	h := handler{publicOrigin: testPublicOrigin}
	cases := []struct {
		name, origin, fetchSite string
		want                    bool
	}{
		{"same origin", testPublicOrigin, "same-origin", true},
		{"same origin case-insensitive", "HTTPS://BOARD.EXAMPLE", "", true},
		{"other origin", "https://evil.example", "cross-site", false},
		{"sibling subdomain", "https://x.board.example", "same-site", false},
		{"null origin", "null", "", false},
		{"no origin, cross-site", "", "cross-site", false},
		{"no origin, same-site", "", "same-site", false},
		{"no origin, same-origin", "", "same-origin", true},
		{"no origin, none", "", "none", true},
		{"no origin, no fetch metadata (curl/MCP/scheduler)", "", "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := originReq("POST", "/api/items", "{}", tc.origin, tc.fetchSite)
			if got := h.requestFromAllowedOrigin(r); got != tc.want {
				t.Fatalf("requestFromAllowedOrigin=%v want %v", got, tc.want)
			}
		})
	}
}

// The allowed origin is PUBLIC_ORIGIN when set, otherwise the request's own origin (Host).
func TestRequestFromAllowedOriginComparesHost(t *testing.T) {
	unset := handler{} // PUBLIC_ORIGIN unset: compare with the request's own origin (Host)
	r0 := originReq("POST", "http://127.0.0.1:4200/api/items", "{}", "http://127.0.0.1:4200", "same-origin")
	if !unset.requestFromAllowedOrigin(r0) {
		t.Fatal("unset PUBLIC_ORIGIN must accept the request's own origin")
	}
	rEvil := originReq("POST", "http://127.0.0.1:4200/api/items", "{}", "https://evil.example", "cross-site")
	if unset.requestFromAllowedOrigin(rEvil) {
		t.Fatal("unset PUBLIC_ORIGIN must still reject another origin")
	}
	// A proxy that drops the port (nginx $host) makes the request origin http://127.0.0.1, which must not
	// match the browser's http://127.0.0.1:4200; frontend/nginx.conf forwards $http_host for this reason.
	rNoPort := originReq("POST", "http://127.0.0.1/api/items", "{}", "http://127.0.0.1:4200", "same-origin")
	if unset.requestFromAllowedOrigin(rNoPort) {
		t.Fatal("unset PUBLIC_ORIGIN must reject an Origin whose port differs from Host")
	}
	// PUBLIC_ORIGIN set: the request's own origin (Host) must not be accepted instead.
	rSelf := originReq("POST", "http://other.run.app/api/items", "{}", "http://other.run.app", "same-origin")
	h := handler{publicOrigin: testPublicOrigin}
	if h.requestFromAllowedOrigin(rSelf) {
		t.Fatal("PUBLIC_ORIGIN must take precedence over the request's own origin")
	}
}

func TestStateChangingMethod(t *testing.T) {
	for m, want := range map[string]bool{
		"GET": false, "HEAD": false, "OPTIONS": false,
		"POST": true, "PUT": true, "PATCH": true, "DELETE": true,
	} {
		if got := stateChangingMethod(m); got != want {
			t.Errorf("stateChangingMethod(%q)=%v want %v", m, got, want)
		}
	}
}

func TestOriginGuardMethods(t *testing.T) {
	h := NewHandler(fresh(), WithPublicOrigin(testPublicOrigin))
	for _, rt := range []struct{ m, path string }{{"POST", "/api/items"}, {"PUT", "/api/items/order"}, {"PATCH", "/api/items/1"}, {"DELETE", "/api/items/1"}} {
		r := originReq(rt.m, rt.path, "{}", "https://evil.example", "cross-site")
		r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: HandlerTestSessionID})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), msgForbiddenOrigin) {
			t.Fatalf("%s from other origin=%d %s", rt.m, w.Code, w.Body)
		}
	}
	r := originReq("GET", "/api/board", "", "https://evil.example", "cross-site")
	r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: HandlerTestSessionID})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatalf("GET must not be origin-checked, got %d", w.Code)
	}
}

func TestOriginGuardBlocksCrossOriginStateChanges(t *testing.T) {
	repo := fresh()
	h := NewHandler(repo, WithPublicOrigin(testPublicOrigin))
	send := func(method, path, body, origin string) *httptest.ResponseRecorder {
		r := originReq(method, path, body, origin, "")
		r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: HandlerTestSessionID})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}

	usersBefore := len(repo.users)
	body := `{"loginName":"csrf-user","password":"password1","displayName":"X","role":"member"}`
	if w := send("POST", "/api/users", body, "https://evil.example"); w.Code != 403 {
		t.Fatalf("cross-origin create user=%d %s", w.Code, w.Body)
	}
	if len(repo.users) != usersBefore {
		t.Fatal("user must not be created from another origin")
	}

	item, err := repo.CreateItem(t.Context(), ItemInput{ColumnID: 1, Title: "keep", Description: "d"})
	if err != nil {
		t.Fatal(err)
	}
	path := "/api/items/" + strconv.FormatInt(item.ID, 10)
	if w := send("DELETE", path, "", "https://evil.example"); w.Code != 403 {
		t.Fatalf("cross-origin delete=%d %s", w.Code, w.Body)
	}
	if repo.cards[item.ID].DeletedAt != nil {
		t.Fatal("item must not be deleted from another origin")
	}

	if w := send("POST", "/api/auth/logout", "", "https://evil.example"); w.Code != 403 {
		t.Fatalf("cross-origin logout=%d", w.Code)
	}
	if w := request(h, "GET", "/api/auth/me", ""); w.Code != 200 {
		t.Fatalf("session must survive cross-origin logout, me=%d", w.Code)
	}
	pwBody := `{"currentPassword":"test-password","newPassword":"csrf-new1"}`
	if w := send("POST", "/api/auth/change-password", pwBody, "https://evil.example"); w.Code != 403 {
		t.Fatalf("cross-origin change-password=%d", w.Code)
	}
	if w := request(h, "GET", "/api/auth/me", ""); w.Code != 200 {
		t.Fatalf("session must survive cross-origin change-password, me=%d", w.Code)
	}
	if w := send("POST", "/api/auth/logout-all", "", "https://evil.example"); w.Code != 403 {
		t.Fatalf("cross-origin logout-all=%d", w.Code)
	}
	if w := request(h, "GET", "/api/auth/me", ""); w.Code != 200 {
		t.Fatalf("session must survive cross-origin logout-all, me=%d", w.Code)
	}

	if w := send("POST", "/api/users", body, testPublicOrigin); w.Code != 201 {
		t.Fatalf("same-origin create user=%d %s", w.Code, w.Body)
	}
}

func TestOriginGuardBlocksCrossOriginAttachmentUpload(t *testing.T) {
	repo := fresh()
	h := NewHandler(repo, WithPublicOrigin(testPublicOrigin), WithBlobStorage(NewMemoryBlobStorage()))
	item, err := repo.CreateItem(t.Context(), ItemInput{ColumnID: 1, Title: "a", Description: "d"})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("field", "description")
	hdr := textproto.MIMEHeader{}
	hdr.Set("Content-Disposition", `form-data; name="file"; filename="x.pdf"`)
	hdr.Set("Content-Type", "application/pdf") // valid upload: without the guard it would be stored
	part, _ := mw.CreatePart(hdr)
	_, _ = part.Write(pdfBytes())
	_ = mw.Close()
	r := httptest.NewRequest("POST", "/api/items/by-number/"+strconv.FormatInt(item.Number, 10)+"/attachments", &buf)
	r.Header.Set("Content-Type", mw.FormDataContentType())
	r.Header.Set("Origin", "https://evil.example")
	r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: HandlerTestSessionID})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatalf("cross-origin upload=%d %s", w.Code, w.Body)
	}
	if len(repo.attachments) != 0 {
		t.Fatal("attachment must not be stored from another origin")
	}
}

func TestOriginGuardAllowsNonBrowserClients(t *testing.T) {
	repo := fresh()
	key, _ := seedAPIKey(t, repo, 1, "client")
	h := NewHandler(repo, WithPublicOrigin(testPublicOrigin))
	// MCP / curl: API key, JSON body, no Origin and no Sec-Fetch-Site.
	w := requestWithAPIKey(h, "POST", "/api/items", `{"columnId":1,"title":"via mcp","description":"d"}`, key)
	if w.Code != 201 {
		t.Fatalf("non-browser POST=%d %s", w.Code, w.Body)
	}
}

func TestDecodeRequiresJSONContentType(t *testing.T) {
	h := NewHandler(fresh())
	post := func(ct string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/api/items", strings.NewReader(`{"columnId":1,"title":"t","description":"d"}`))
		if ct != "" {
			r.Header.Set("Content-Type", ct)
		}
		r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: HandlerTestSessionID})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	for _, ct := range []string{"text/plain", "application/x-www-form-urlencoded", ""} {
		if w := post(ct); w.Code != http.StatusUnsupportedMediaType || !strings.Contains(w.Body.String(), msgUnsupportedContentType) {
			t.Fatalf("Content-Type %q=%d %s", ct, w.Code, w.Body)
		}
	}
	if w := post("application/json; charset=utf-8"); w.Code != 201 {
		t.Fatalf("json with charset=%d %s", w.Code, w.Body)
	}
}

func TestBodylessDeleteNeedsNoContentType(t *testing.T) {
	repo := fresh()
	h := NewHandler(repo)
	item, err := repo.CreateItem(t.Context(), ItemInput{ColumnID: 1, Title: "x", Description: "d"})
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("DELETE", "/api/items/"+strconv.FormatInt(item.ID, 10), nil)
	r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: HandlerTestSessionID})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code >= 400 {
		t.Fatalf("bodyless DELETE without Content-Type=%d %s", w.Code, w.Body)
	}
}

// login and job routes do not check Origin themselves: withOriginGuard and decode
// (or requireJobRunnerAuth's JSON check) give these responses.
func TestLoginOriginAndContentTypeViaGuardAndDecode(t *testing.T) {
	h := NewHandler(fresh(), WithPublicOrigin(testPublicOrigin))
	body := `{"loginName":"admin","password":"test-password"}`
	login := func(ct, origin, fetchSite string) *httptest.ResponseRecorder {
		r := originReq("POST", "/api/auth/login", body, origin, fetchSite)
		if ct == "" {
			r.Header.Del("Content-Type")
		} else {
			r.Header.Set("Content-Type", ct)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	cases := []struct {
		name, ct, origin, fetchSite string
		code                        int
		msg                         string
	}{
		{"other origin", "application/json", "https://evil.example", "cross-site", 403, msgForbiddenOrigin},
		{"no origin, cross-site fetch", "application/json", "", "cross-site", 403, msgForbiddenOrigin},
		{"other origin wins over bad Content-Type", "text/plain", "https://evil.example", "", 403, msgForbiddenOrigin},
		{"text/plain same origin", "text/plain", testPublicOrigin, "same-origin", 415, msgUnsupportedContentType},
		{"no Content-Type", "", "", "", 415, msgUnsupportedContentType},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := login(tc.ct, tc.origin, tc.fetchSite)
			if w.Code != tc.code || !strings.Contains(w.Body.String(), tc.msg) {
				t.Fatalf("login=%d %s want %d", w.Code, w.Body, tc.code)
			}
			if len(w.Result().Cookies()) != 0 {
				t.Fatal("rejected login must not set a session cookie")
			}
		})
	}
	if w := login("application/json; charset=utf-8", testPublicOrigin, "same-origin"); w.Code != 200 {
		t.Fatalf("same-origin login=%d %s", w.Code, w.Body)
	}
}

func TestJobRunnerOriginAndContentType(t *testing.T) {
	h := NewHandler(fresh(), WithPublicOrigin(testPublicOrigin))
	for _, path := range []string{"/api/archive/auto-archive", "/api/recurring/run", "/api/sprints/run-weekly", "/api/trash/purge", "/api/sessions/purge", "/api/ai-chat-images/purge"} {
		send := func(ct, origin, fetchSite string) *httptest.ResponseRecorder {
			r := originReq("POST", path, "{}", origin, fetchSite)
			r.Header.Set("Content-Type", ct)
			r.Header.Set(SchedulerTokenHeader, HandlerTestSchedulerToken)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			return w
		}
		if w := send("application/json", "https://evil.example", ""); w.Code != 403 || !strings.Contains(w.Body.String(), msgForbiddenOrigin) {
			t.Fatalf("%s other origin=%d %s", path, w.Code, w.Body)
		}
		if w := send("text/plain", "https://evil.example", ""); w.Code != 403 {
			t.Fatalf("%s other origin + text/plain=%d %s", path, w.Code, w.Body)
		}
		if w := send("text/plain", "", ""); w.Code != 415 || !strings.Contains(w.Body.String(), msgUnsupportedContentType) {
			t.Fatalf("%s text/plain=%d %s", path, w.Code, w.Body)
		}
		if w := send("application/json", testPublicOrigin, "same-origin"); w.Code >= 400 {
			t.Fatalf("%s same origin=%d %s", path, w.Code, w.Body)
		}
	}
}
