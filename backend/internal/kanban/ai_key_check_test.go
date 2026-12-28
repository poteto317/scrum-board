package kanban

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type keyTransport func(*http.Request) (*http.Response, error)

func (f keyTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestAIKeyProbe(t *testing.T) {
	for _, tc := range []struct {
		provider string
		code     int
		body     string
		want     keyState
	}{
		{"claude", 200, `{"data":[]}`, keyActive},
		{"openai", 200, `{"data":[]}`, keyActive},
		{"openai", 401, `{"error":{"code":"invalid_api_key"}}`, keyInvalid},
		{"openai", 401, `{"error":{"code":"ip_not_authorized"}}`, keyUnknown},
		{"claude", 401, `{"error":{"type":"authentication_error","message":"invalid x-api-key"}}`, keyInvalid},
		{"claude", 401, `{"error":{"type":"authentication_error","message":"CORS request denied"}}`, keyUnknown},
		{"openai", 403, "", keyUnknown}, {"claude", 429, "", keyUnknown}, {"openai", 500, "", keyUnknown},
		{"claude", 200, "bad", keyUnknown}, {"openai", 302, "", keyUnknown}, {"claude", 0, "", keyUnknown},
	} {
		probe := newKeyProbe(keyTransport(func(r *http.Request) (*http.Response, error) {
			if r.Method != "GET" || r.URL.Path != "/v1/models" || r.URL.Scheme != "https" {
				t.Fatal("unexpected endpoint")
			}
			if tc.provider == "claude" {
				if r.Host != "api.anthropic.com" || r.Header.Get("x-api-key") != "sample" || r.Header.Get("Authorization") != "" || r.Header.Get("anthropic-version") == "" {
					t.Fatal("Claude headers")
				}
			} else if r.Host != "api.openai.com" || r.Header.Get("Authorization") != "Bearer sample" || r.Header.Get("x-api-key") != "" {
				t.Fatal("OpenAI headers")
			}
			if tc.code == 0 {
				return nil, context.DeadlineExceeded
			}
			return &http.Response{StatusCode: tc.code, Body: io.NopCloser(strings.NewReader(tc.body)), Header: http.Header{"Location": {"https://example.org/"}}}, nil
		}))
		if got := probe(context.Background(), tc.provider, "sample"); got != tc.want {
			t.Errorf("%s %d = %s", tc.provider, tc.code, got)
		}
	}
}
