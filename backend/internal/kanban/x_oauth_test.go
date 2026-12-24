package kanban

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestXAuthorizeURL(t *testing.T) {
	c := newXOAuthClient("cid", "top-secret", "https://board.example")
	if c.webBase != "https://x.com" || c.apiBase != "https://api.x.com" {
		t.Fatal(c.webBase, c.apiBase)
	}
	for _, selectAccount := range []bool{false, true} {
		u, err := url.Parse(c.authorizeURL("st", "verifier", selectAccount))
		if err != nil {
			t.Fatal(err)
		}
		want := url.Values{
			"response_type": {"code"}, "client_id": {"cid"}, "redirect_uri": {"https://board.example/api/auth/x/callback"},
			"scope": {"tweet.read users.read"}, "state": {"st"}, "code_challenge_method": {"S256"},
			// SHA-256 of "verifier", base64url
			"code_challenge": {"iMnq5o6zALKXGivsnlom_0F5_WYda32GHkxlV7mq7hQ"},
		}
		if u.Scheme+"://"+u.Host+u.Path != "https://x.com/i/oauth2/authorize" || u.Query().Encode() != want.Encode() {
			t.Fatal(u)
		}
	}
}

func TestXSubject(t *testing.T) {
	type reply struct {
		status int
		body   string
	}
	okToken, okUser := reply{200, `{"access_token":"tok-value","token_type":"bearer"}`}, reply{200, `{"data":{"id":"42","username":"private"}}`}
	user := func(id string) reply { return reply{200, `{"data":{"id":` + id + `}}`} }
	problem := `{"title":"private","type":"https://api.x.com/2/problems/private"}`
	for name, tc := range map[string]struct {
		token, user reply
		want        string // the subject, or what the error ends with
		ok          bool
	}{
		"ok":              {okToken, okUser, "42", true},
		"longest ID":      {okToken, user(`"1234567890123456789"`), "1234567890123456789", true},
		"ID too long":     {okToken, user(`"12345678901234567890"`), "no user id", false},
		"ID empty":        {okToken, user(`""`), "no user id", false},
		"ID a name":       {okToken, user(`"private"`), "no user id", false},
		"ID with a line":  {okToken, user(`"42\n"`), "no user id", false},
		"ID a number":     {okToken, user(`42`), "invalid response", false},
		"only errors":     {okToken, reply{200, `{"errors":[` + problem + `]}`}, "no user id", false},
		"no credits":      {okToken, reply{402, problem}, "x user lookup: status 402", false},
		"user refused":    {okToken, reply{401, `{"data":{"id":"42"}}`}, "x user lookup: status 401", false},
		"user redirect":   {okToken, reply{307, ``}, "x user lookup: status 307", false},
		"token refused":   {reply{400, `{"error":"invalid_request","error_description":"private"}`}, okUser, "x token exchange: status 400 (invalid_request)", false},
		"token error 200": {reply{200, `{"error":"invalid_grant"}`}, okUser, "no access token (invalid_grant)", false},
		"token missing":   {reply{200, `{}`}, okUser, "no access token", false},
		"token status":    {reply{500, okToken.body}, okUser, "status 500", false},
		"token redirect":  {reply{307, ``}, okUser, "x token exchange: status 307", false},
	} {
		t.Run(name, func(t *testing.T) {
			var paths []string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				paths = append(paths, r.Method+" "+r.URL.String())
				res := okUser // a followed redirect would end up here
				switch r.URL.Path {
				case "/2/oauth2/token":
					res = tc.token
					_ = r.ParseForm()
					want := url.Values{
						"grant_type": {"authorization_code"}, "code": {"code-value"}, "code_verifier": {"verifier"},
						"redirect_uri": {"https://board.example/api/auth/x/callback"},
					}
					id, secret, _ := r.BasicAuth()
					if id != "cid" || secret != "top-secret" || r.PostForm.Encode() != want.Encode() ||
						r.Header.Get("Content-Type") != "application/x-www-form-urlencoded" {
						t.Error("bad token request", id, r.PostForm)
					}
				case "/2/users/me":
					res = tc.user
					if r.Header.Get("Authorization") != "Bearer tok-value" {
						t.Error("bad user request")
					}
				}
				if res.status == 307 {
					w.Header().Set("Location", "/elsewhere")
				}
				w.WriteHeader(res.status)
				_, _ = w.Write([]byte(res.body))
			}))
			defer srv.Close()
			c := newXOAuthClient("cid", "top-secret", "https://board.example")
			c.webBase, c.apiBase = "http://unused.invalid", srv.URL
			got, err := c.subject(context.Background(), "code-value", "verifier")
			// The paid lookup only follows a successful exchange.
			wantPaths := "POST /2/oauth2/token"
			if tc.token == okToken {
				wantPaths += ",GET /2/users/me"
			}
			if strings.Join(paths, ",") != wantPaths {
				t.Fatal(paths)
			}
			if tc.ok {
				if err != nil || got != tc.want {
					t.Fatal(got, err)
				}
				return
			}
			if err == nil || got != "" || !strings.HasSuffix(err.Error(), tc.want) {
				t.Fatal(got, err)
			}
			for _, secret := range []string{"top-secret", "code-value", "tok-value", "verifier", "private"} {
				if strings.Contains(err.Error(), secret) {
					t.Fatal("leak", err)
				}
			}
		})
	}
}
