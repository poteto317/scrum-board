package kanban

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	jose "github.com/go-jose/go-jose/v4"
	"google.golang.org/api/idtoken"
	"google.golang.org/api/option"
)

type googleCertTransport string

func (keys googleCertTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(string(keys)))}, nil
}

func TestVerifyGoogleToken(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	jwk := jose.JSONWebKey{Key: key, KeyID: "test", Algorithm: "RS256", Use: "sig"}
	keys, err := json.Marshal(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{jwk.Public()}})
	if err != nil {
		t.Fatal(err)
	}
	validator, err := idtoken.NewValidator(context.Background(), option.WithHTTPClient(&http.Client{Transport: googleCertTransport(keys)}))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	ts := now.Unix()
	for _, tc := range []struct {
		name, claim string
		value       any
		valid       bool
	}{
		{"valid", "iss", "https://accounts.google.com", true},
		{"legacy", "iss", "accounts.google.com", true},
		{"issuer", "iss", "example.org", false},
		{"audience", "aud", "wrong", false},
		{"expired", "exp", ts, false},
		{"missing expiry", "exp", nil, false},
		{"future boundary", "iat", ts + 60, true},
		{"future", "iat", ts + 61, false},
		{"age boundary", "iat", ts - 300, true},
		{"old", "iat", ts - 301, false},
		{"missing iat", "iat", nil, false},
		{"missing sub", "sub", nil, false},
		{"blank sub", "sub", " ", false},
		{"missing nonce", "nonce", nil, false},
		{"nonce", "nonce", "wrong", false},
		{"nonce type", "nonce", 123, false},
		{"bad signature", "", nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			claims := map[string]any{"iss": "accounts.google.com", "aud": "client", "sub": "123", "iat": ts, "exp": ts + 3600, "nonce": "expected"}
			if tc.value == nil {
				delete(claims, tc.claim)
			} else {
				claims[tc.claim] = tc.value
			}
			payload, err := json.Marshal(claims)
			if err != nil {
				t.Fatal(err)
			}
			signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: jwk}, nil)
			if err != nil {
				t.Fatal(err)
			}
			signed, err := signer.Sign(payload)
			if err != nil {
				t.Fatal(err)
			}
			raw, err := signed.CompactSerialize()
			if err != nil {
				t.Fatal(err)
			}
			if tc.name == "bad signature" {
				raw = raw[:strings.LastIndexByte(raw, '.')+1] + "AAAA"
			}
			sub, err := verifyGoogleTokenWith(context.Background(), raw, "client", "expected", now, validator.Validate)
			if tc.valid && (sub != "123" || err != nil) || !tc.valid && (sub != "" || err == nil) {
				t.Fatalf("sub=%q err=%v", sub, err)
			}
		})
	}
}

func TestVerifyGoogleTokenRejectsIncompleteInput(t *testing.T) {
	for _, tc := range []struct{ raw, client, nonce string }{
		{"malformed", "client", "nonce"},
		{"e30.e30.AAAA", "", "nonce"},
		{"e30.e30.AAAA", "client", ""},
		{"eyJhbGciOiJub25lIn0.e30.", "client", "nonce"},
	} {
		if sub, err := verifyGoogleToken(context.Background(), tc.raw, tc.client, tc.nonce, time.Now()); err == nil || sub != "" {
			t.Fatal("accepted invalid input")
		}
	}
}
