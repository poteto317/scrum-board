package kanban

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestGitHubOAuthAuthorizeURL(t *testing.T) {
	c := newGitHubOAuthClient("cid", "top-secret", "https://board.example")
	u, err := url.Parse(c.authorizeURL("st", "verifier", false))
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	sum := sha256.Sum256([]byte("verifier"))
	want := map[string]string{
		"client_id": "cid", "state": "st", "code_challenge_method": "S256",
		"code_challenge": base64.RawURLEncoding.EncodeToString(sum[:]),
		"redirect_uri":   "https://board.example/api/auth/github/callback",
	}
	for k, v := range want {
		if q.Get(k) != v {
			t.Fatalf("%s = %q", k, q.Get(k))
		}
	}
	if u.Host != "github.com" || u.Path != "/login/oauth/authorize" || q.Has("scope") || q.Has("prompt") || strings.Contains(u.String(), "top-secret") {
		t.Fatal(u)
	}
	if !strings.Contains(c.authorizeURL("st", "verifier", true), "prompt=select_account") {
		t.Fatal("prompt")
	}
}

func TestGitHubOAuthUserID(t *testing.T) {
	type reply struct {
		status int
		body   string
	}
	okToken, okUser := reply{200, `{"access_token":"tok-value"}`}, reply{200, `{"id":42}`}
	for name, tc := range map[string]struct {
		token, user reply
		want        int64
	}{
		"ok":             {okToken, okUser, 42},
		"token error":    {reply{200, `{"error":"bad_verification_code"}`}, okUser, 0},
		"token status":   {reply{500, `{"access_token":"tok-value"}`}, okUser, 0},
		"token empty":    {reply{200, `{}`}, okUser, 0},
		"token too big":  {reply{200, `{"access_token":"tok-value","x":"` + strings.Repeat("a", 70<<10) + `"}`}, okUser, 0},
		"user status":    {okToken, reply{401, `{"id":42}`}, 0},
		"user no id":     {okToken, reply{200, `{}`}, 0},
		"user not json":  {okToken, reply{200, `<html>`}, 0},
		"token redirect": {reply{302, ``}, okUser, 0},
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				res := tc.user
				switch r.URL.Path {
				case "/login/oauth/access_token":
					res = tc.token
					_ = r.ParseForm()
					if r.Method != http.MethodPost || r.Header.Get("Accept") != "application/json" ||
						r.PostForm.Get("client_id") != "cid" || r.PostForm.Get("client_secret") != "top-secret" ||
						r.PostForm.Get("code") != "code-value" || r.PostForm.Get("code_verifier") != "verifier" ||
						r.PostForm.Get("redirect_uri") != "https://board.example/api/auth/github/callback" {
						t.Error("bad token request")
					}
				case "/user":
					if r.Header.Get("Authorization") != "Bearer tok-value" {
						t.Error("bad user request")
					}
				default:
					// A followed redirect would end up here and succeed.
					res = okToken
				}
				if res.status == 302 {
					w.Header().Set("Location", "/elsewhere")
				}
				w.WriteHeader(res.status)
				_, _ = w.Write([]byte(res.body))
			}))
			defer srv.Close()
			c := newGitHubOAuthClient("cid", "top-secret", "https://board.example")
			c.webBase, c.apiBase = srv.URL, srv.URL
			id, err := c.userID(context.Background(), "code-value", "verifier")
			if id != tc.want || (err == nil) != (tc.want != 0) {
				t.Fatal(id, err)
			}
			if err != nil {
				for _, secret := range []string{"top-secret", "code-value", "tok-value"} {
					if strings.Contains(err.Error(), secret) {
						t.Fatal("leak", err)
					}
				}
			}
		})
	}
}
