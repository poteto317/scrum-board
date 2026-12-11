package kanban

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"net/http"
	"strings"
	"testing"
	"time"

	jose "github.com/go-jose/go-jose/v4"
)

// countingTransport answers every request with the same JWKS body and counts the fetches.
type countingTransport struct {
	calls int
	body  string
}

func (c *countingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if err := req.Context().Err(); err != nil {
		return nil, err // as the real client: a cancelled request fails
	}
	c.calls++
	return &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(c.body)),
		Header:     make(http.Header),
	}, nil
}

// A request with an unknown kid must not make Google's keys be fetched on every call:
// after one fetch, the next unknown kids within the gap are refused without a fetch.
func TestFirebaseUnknownKidDoesNotRefetchKeysOnEveryCall(t *testing.T) {
	tr := &countingTransport{body: `{"keys":[]}`}
	v := &googleFirebaseVerifier{projectID: "my-project", client: &http.Client{Transport: tr}}
	for i := 0; i < 5; i++ {
		if _, err := v.publicKey(context.Background(), "forged-kid"); err == nil {
			t.Fatal("an unknown kid must be refused")
		}
	}
	if tr.calls != 1 {
		t.Fatalf("keys fetched %d times for 5 unknown kids, want 1", tr.calls)
	}
}

// jwksBody builds a JWKS document with one RSA key, as Google publishes it.
func jwksBody(t *testing.T, kid string, pub *rsa.PublicKey) string {
	t.Helper()
	doc := map[string]any{"keys": []map[string]string{{
		"kid": kid,
		"kty": "RSA",
		"n":   base64.RawURLEncoding.EncodeToString(pub.N.Bytes()),
		"e":   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(pub.E)).Bytes()),
	}}}
	b, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// A successful fetch also counts toward the gap: a later unknown kid is refused without a fetch.
func TestFirebaseUnknownKidAfterSuccessfulFetchWithinGapIsNotFetched(t *testing.T) {
	signer, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tr := &countingTransport{body: jwksBody(t, "known-kid", &signer.PublicKey)}
	v := &googleFirebaseVerifier{projectID: "my-project", client: &http.Client{Transport: tr}}
	if _, err := v.publicKey(context.Background(), "known-kid"); err != nil {
		t.Fatalf("known kid after the first fetch: %v", err)
	}
	if _, err := v.publicKey(context.Background(), "forged-kid"); err == nil {
		t.Fatal("an unknown kid must be refused")
	}
	if tr.calls != 1 {
		t.Fatalf("keys fetched %d times, want 1", tr.calls)
	}
}

// A known kid whose keys are older than an hour still uses the keys it has while the gap lasts.
func TestFirebaseStaleKnownKidWithinGapUsesCachedKeyWithoutFetch(t *testing.T) {
	signer, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tr := &countingTransport{body: `{"keys":[]}`}
	v := &googleFirebaseVerifier{
		projectID:     "my-project",
		client:        &http.Client{Transport: tr},
		keys:          map[string]*rsa.PublicKey{"known-kid": &signer.PublicKey},
		fetchedAt:     time.Now().UTC().Add(-2 * time.Hour),
		nextRefreshAt: time.Now().UTC().Add(firebaseKeyRefreshGap),
	}
	key, err := v.publicKey(context.Background(), "known-kid")
	if err != nil || key == nil {
		t.Fatalf("stale known kid within the gap: key=%v err=%v", key, err)
	}
	if tr.calls != 0 {
		t.Fatalf("keys fetched %d times inside the gap, want 0", tr.calls)
	}
}

// When Google cannot be reached, a known kid still verifies with the keys it has (the existing fallback).
func TestFirebaseKnownKidFallsBackToCachedKeyWhenFetchFails(t *testing.T) {
	signer, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tr := &countingTransport{body: `{"keys":[]}`} // "empty jwks": the fetch fails
	v := &googleFirebaseVerifier{
		projectID: "my-project",
		client:    &http.Client{Transport: tr},
		keys:      map[string]*rsa.PublicKey{"known-kid": &signer.PublicKey},
		fetchedAt: time.Now().UTC().Add(-2 * time.Hour),
	}
	key, err := v.publicKey(context.Background(), "known-kid")
	if err != nil || key == nil {
		t.Fatalf("known kid after a failed fetch: key=%v err=%v", key, err)
	}
	if tr.calls != 1 {
		t.Fatalf("keys fetched %d times, want 1", tr.calls)
	}
}

// The client going away must not make the key fetch fail: the fetch runs on its own time limit,
// so an attacker cannot open the refresh gap just by closing the connection.
func TestFirebaseKeyFetchSurvivesCallerCancellation(t *testing.T) {
	signer, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tr := &countingTransport{body: jwksBody(t, "new-kid", &signer.PublicKey)}
	v := &googleFirebaseVerifier{projectID: "my-project", client: &http.Client{Transport: tr}}
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // the request is already gone
	if _, err := v.publicKey(ctx, "new-kid"); err != nil {
		t.Fatalf("a cancelled caller must not fail the key fetch: %v", err)
	}
	if tr.calls != 1 {
		t.Fatalf("keys fetched %d times, want 1", tr.calls)
	}
}

// After the gap has passed, an unknown kid fetches the keys again and can verify (recovery after rotation).
func TestFirebaseUnknownKidAfterGapFetchesAgain(t *testing.T) {
	signer, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tr := &countingTransport{body: jwksBody(t, "new-kid", &signer.PublicKey)}
	v := &googleFirebaseVerifier{
		projectID:     "my-project",
		client:        &http.Client{Transport: tr},
		nextRefreshAt: time.Now().UTC().Add(-6 * time.Minute),
	}
	if _, err := v.publicKey(context.Background(), "new-kid"); err != nil {
		t.Fatalf("a new kid after the gap: %v", err)
	}
	if tr.calls != 1 {
		t.Fatalf("keys fetched %d times after the gap, want 1", tr.calls)
	}
}

// firebaseKeyRefreshDue is a pure judgment: the table pins the gap boundary with time passed in.
func TestFirebaseKeyRefreshDue(t *testing.T) {
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		name          string
		nextRefreshAt time.Time
		wantDue       bool
	}{
		{"never fetched", time.Time{}, true},
		{"next fetch in one second", now.Add(time.Second), false},
		{"next fetch exactly now", now, true},
		{"next fetch passed", now.Add(-time.Minute), true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := firebaseKeyRefreshDue(c.nextRefreshAt, now); got != c.wantDue {
				t.Errorf("firebaseKeyRefreshDue = %v, want %v", got, c.wantDue)
			}
		})
	}
}

// A failed fetch must not refresh fetchedAt: the keys stay as old as they were.
func TestFirebaseFailedFetchKeepsFetchedAt(t *testing.T) {
	signer, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	old := time.Now().UTC().Add(-2 * time.Hour)
	tr := &countingTransport{body: `{"keys":[]}`} // the fetch fails
	v := &googleFirebaseVerifier{
		projectID: "my-project",
		client:    &http.Client{Transport: tr},
		keys:      map[string]*rsa.PublicKey{"known-kid": &signer.PublicKey},
		fetchedAt: old,
	}
	if _, err := v.publicKey(context.Background(), "known-kid"); err != nil {
		t.Fatalf("known kid after a failed fetch: %v", err)
	}
	if !v.fetchedAt.Equal(old) {
		t.Fatalf("fetchedAt moved on a failed fetch: %v, want %v", v.fetchedAt, old)
	}
}

// The key fetch carries its own deadline, so it cannot wait forever even though it is detached.
func TestFirebaseKeyFetchHasDeadline(t *testing.T) {
	var hasDeadline bool
	tr := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		_, hasDeadline = req.Context().Deadline()
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"keys":[]}`))}, nil
	})
	v := &googleFirebaseVerifier{projectID: "my-project", client: &http.Client{Transport: tr}}
	_, _ = v.publicKey(context.Background(), "new-kid")
	if !hasDeadline {
		t.Fatal("the key fetch must run with a deadline")
	}
}

// A known kid that is gone after a successful fetch is refused, with the same error as an unknown kid.
func TestFirebaseKidRemovedAfterFetchIsRefused(t *testing.T) {
	signer, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tr := &countingTransport{body: jwksBody(t, "other-kid", &signer.PublicKey)}
	v := &googleFirebaseVerifier{
		projectID: "my-project",
		client:    &http.Client{Transport: tr},
		keys:      map[string]*rsa.PublicKey{"revoked-kid": &signer.PublicKey},
		fetchedAt: time.Now().UTC().Add(-2 * time.Hour),
	}
	if _, err := v.publicKey(context.Background(), "revoked-kid"); !errors.Is(err, errFirebaseKeyUnknown) {
		t.Fatalf("a kid removed by Google must be refused, got %v", err)
	}
}

// Through VerifyIDToken, an unknown kid is refused as an invalid token (the 401 the handler returns).
func TestFirebaseUnknownKidIsInvalidTokenThroughVerify(t *testing.T) {
	forger, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	const projectID = "my-project"
	now := time.Now().UTC()
	payload, err := json.Marshal(firebaseIDTokenPayload{
		Aud: projectID, Iss: firebaseIssuerPrefix + projectID, Sub: "uid-1",
		Iat: now.Add(-time.Minute).Unix(), Exp: now.Add(time.Hour).Unix(),
		AuthTime: now.Add(-2 * time.Minute).Unix(),
	})
	if err != nil {
		t.Fatal(err)
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: forger}, &jose.SignerOptions{
		ExtraHeaders: map[jose.HeaderKey]interface{}{"kid": "forged-kid"},
	})
	if err != nil {
		t.Fatal(err)
	}
	jws, err := signer.Sign(payload)
	if err != nil {
		t.Fatal(err)
	}
	compact, err := jws.CompactSerialize()
	if err != nil {
		t.Fatal(err)
	}
	tr := &countingTransport{body: `{"keys":[]}`}
	v := &googleFirebaseVerifier{projectID: projectID, client: &http.Client{Transport: tr}}
	if _, err := v.VerifyIDToken(context.Background(), compact); !errors.Is(err, errFirebaseTokenInvalid) {
		t.Fatalf("an unknown kid must be an invalid token, got %v", err)
	}
}

// With no keys cached, a failed first fetch must not reject valid tokens for the whole gap.
func TestFirebaseEmptyCacheFailureRetriesSoon(t *testing.T) {
	tr := &countingTransport{body: `{"keys":[]}`} // the fetch fails
	v := &googleFirebaseVerifier{projectID: "my-project", client: &http.Client{Transport: tr}}
	// publicKey reads the clock itself: compare with a time taken before it (for "not yet") and one
	// taken after it (for "allowed"), so the check does not depend on the clock's resolution.
	before := time.Now().UTC()
	if _, err := v.publicKey(context.Background(), "new-kid"); err == nil {
		t.Fatal("a failed fetch must be an error")
	}
	after := time.Now().UTC()
	if firebaseKeyRefreshDue(v.nextRefreshAt, before.Add(time.Second)) {
		t.Fatal("a retry must not wait the full gap after a failure with no keys cached")
	}
	if !firebaseKeyRefreshDue(v.nextRefreshAt, after.Add(firebaseKeyEmptyRetryGap)) {
		t.Fatal("the retry must be allowed after firebaseKeyEmptyRetryGap")
	}
}
