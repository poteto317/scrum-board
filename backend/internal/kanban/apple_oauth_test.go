package kanban

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	jose "github.com/go-jose/go-jose/v4"
)

// testAppleConfig has a key made for this test run: no private key belongs in the repository.
var testAppleConfig = sync.OnceValue(func() AppleLoginConfig {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		panic(err)
	}
	return AppleLoginConfig{clientID: "services.id", teamID: "TEAM123456", keyID: "KEY1234567", key: key}
})

func fakeIDToken(claims map[string]any) string {
	payload, err := json.Marshal(claims)
	if err != nil {
		panic(err)
	}
	return "header." + base64.RawURLEncoding.EncodeToString(payload) + ".signature"
}

func TestAppleAuthorizeURL(t *testing.T) {
	c := newAppleOAuthClient(testAppleConfig(), "https://board.example", time.Now)
	for _, selectAccount := range []bool{false, true} {
		u, err := url.Parse(c.authorizeURL("st", "verifier", selectAccount))
		if err != nil {
			t.Fatal(err)
		}
		want := url.Values{
			"client_id": {"services.id"}, "redirect_uri": {"https://board.example/api/auth/apple/callback"},
			"response_type": {"code"}, "response_mode": {"query"}, "state": {"st"},
			// SHA-256 of "verifier", base64url
			"nonce": {"iMnq5o6zALKXGivsnlom_0F5_WYda32GHkxlV7mq7hQ"},
		}
		if u.Scheme+"://"+u.Host+u.Path != "https://appleid.apple.com/auth/authorize" || u.Query().Encode() != want.Encode() {
			t.Fatal(u)
		}
	}
}

type appleReply struct {
	status int
	body   string
}

// appleExchange runs one code exchange against a fake Apple, which checks the whole request.
func appleExchange(t *testing.T, now time.Time, reply appleReply) (string, error) {
	t.Helper()
	cfg := testAppleConfig()
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		_ = r.ParseForm()
		secret := r.PostForm.Get("client_secret")
		r.PostForm.Del("client_secret")
		want := url.Values{
			"client_id": {"services.id"}, "grant_type": {"authorization_code"}, "code": {"code-value"},
			"redirect_uri": {"https://board.example/api/auth/apple/callback"},
		}
		if r.Method != "POST" || r.URL.Path != "/auth/token" || r.Header.Get("Content-Type") != "application/x-www-form-urlencoded" ||
			r.PostForm.Encode() != want.Encode() {
			t.Error("bad token request", r.Method, r.URL.Path, r.PostForm)
		}
		signed, err := jose.ParseSignedCompact(secret, []jose.SignatureAlgorithm{jose.ES256})
		if err != nil {
			t.Error(err)
			return
		}
		payload, err := signed.Verify(&cfg.key.PublicKey)
		if err != nil || signed.Signatures[0].Header.KeyID != "KEY1234567" {
			t.Error(err, signed.Signatures[0].Header.KeyID)
		}
		var claims map[string]any
		if err := json.Unmarshal(payload, &claims); err != nil {
			t.Error(err)
		}
		wantClaims := map[string]any{
			"iss": "TEAM123456", "sub": "services.id", "aud": "https://appleid.apple.com",
			"iat": float64(now.Unix()), "exp": float64(now.Unix() + 300),
		}
		if !maps.Equal(claims, wantClaims) {
			t.Error(claims)
		}
		if reply.status == 307 {
			w.Header().Set("Location", "/elsewhere") // following it would send the secret and the code again
		}
		w.WriteHeader(reply.status)
		_, _ = w.Write([]byte(reply.body))
	}))
	defer srv.Close()
	c := newAppleOAuthClient(cfg, "https://board.example", func() time.Time { return now })
	if c.base != "https://appleid.apple.com" {
		t.Fatal(c.base)
	}
	c.base = srv.URL
	subject, err := c.subject(context.Background(), "code-value", "verifier")
	if requests != 1 {
		t.Fatal("requests", requests)
	}
	return subject, err
}

func TestAppleSubject(t *testing.T) {
	now := time.Now().AddDate(-1, 0, 0).Truncate(time.Second)
	with := func(changes map[string]any) appleReply {
		claims := map[string]any{
			"iss": "https://appleid.apple.com", "aud": "services.id", "exp": now.Unix() + 1,
			"nonce": sha256Base64URL("verifier"), "sub": "private-sub",
		}
		for k, v := range changes {
			if claims[k] = v; v == nil {
				delete(claims, k)
			}
		}
		body, _ := json.Marshal(map[string]string{"id_token": fakeIDToken(claims), "access_token": "private-token"})
		return appleReply{200, string(body)}
	}
	token := func(raw string) appleReply { return appleReply{200, `{"id_token":"` + raw + `"}`} }
	payload := base64.RawURLEncoding.EncodeToString([]byte(`private`))
	long := strings.Repeat("s", 255)
	for name, tc := range map[string]struct {
		reply appleReply
		want  string // the subject, or what the error ends with
		ok    bool
	}{
		"ok":               {with(nil), "private-sub", true},
		"longest sub":      {with(map[string]any{"sub": long}), long, true},
		"iss other":        {with(map[string]any{"iss": "https://appleid.apple.com.evil.example"}), "wrong iss", false},
		"iss missing":      {with(map[string]any{"iss": nil}), "wrong iss", false},
		"aud other":        {with(map[string]any{"aud": "private-aud"}), "wrong aud", false},
		"aud missing":      {with(map[string]any{"aud": nil}), "wrong aud", false},
		"aud list":         {with(map[string]any{"aud": []string{"services.id"}}), "malformed", false},
		"exp now":          {with(map[string]any{"exp": now.Unix()}), "expired", false},
		"exp past":         {with(map[string]any{"exp": now.Unix() - 3600}), "expired", false},
		"exp missing":      {with(map[string]any{"exp": nil}), "expired", false},
		"nonce other":      {with(map[string]any{"nonce": "private-nonce"}), "wrong nonce", false},
		"nonce raw":        {with(map[string]any{"nonce": "verifier"}), "wrong nonce", false},
		"nonce missing":    {with(map[string]any{"nonce": nil}), "wrong nonce", false},
		"sub empty":        {with(map[string]any{"sub": ""}), "unusable sub", false},
		"sub missing":      {with(map[string]any{"sub": nil}), "unusable sub", false},
		"sub spaces":       {with(map[string]any{"sub": " private-sub"}), "unusable sub", false},
		"sub too long":     {with(map[string]any{"sub": long + "s"}), "unusable sub", false},
		"two parts":        {token("a." + payload), "malformed", false},
		"four parts":       {token("a." + payload + ".b.c"), "malformed", false},
		"not base64":       {token("a.private!.b"), "malformed", false},
		"not JSON":         {token("a." + payload + ".b"), "malformed", false},
		"no id token":      {appleReply{200, `{"access_token":"private-token"}`}, "no id token", false},
		"error with 200":   {appleReply{200, `{"error":"invalid_grant"}`}, "no id token (invalid_grant)", false},
		"error with 400":   {appleReply{400, `{"error":"invalid_client","error_description":"private"}`}, "status 400 (invalid_client)", false},
		"token with a 500": {appleReply{500, with(nil).body}, "status 500", false},
		"redirect":         {appleReply{307, ""}, "status 307", false},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := appleExchange(t, now, tc.reply)
			if tc.ok {
				if err != nil || got != tc.want {
					t.Fatal(got, err)
				}
				return
			}
			if err == nil || got != "" || !strings.HasSuffix(err.Error(), tc.want) {
				t.Fatal(got, err)
			}
			for _, secret := range []string{"private", "code-value", "verifier"} {
				if strings.Contains(err.Error(), secret) {
					t.Fatal("leak", err)
				}
			}
		})
	}
}
