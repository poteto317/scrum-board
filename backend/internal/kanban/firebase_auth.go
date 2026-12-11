package kanban

import (
	"context"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/go-jose/go-jose/v4"
)

// FirebaseTokenVerifier validates a Firebase ID token and returns UID + email.
type FirebaseTokenVerifier interface {
	VerifyIDToken(ctx context.Context, idToken string) (FirebaseTokenClaims, error)
}

// FirebaseTokenClaims is the subset of ID-token claims we need for session exchange.
type FirebaseTokenClaims struct {
	UID   string
	Email string
}

var errFirebaseTokenInvalid = errors.New("firebase token invalid")

const (
	firebaseCertsURL       = "https://www.googleapis.com/service_accounts/v1/jwk/securetoken@system.gserviceaccount.com"
	firebaseIssuerPrefix   = "https://securetoken.google.com/"
	msgFirebaseUnavailable = "Firebase 認証は現在利用できません。"
)

// googleFirebaseVerifier verifies Firebase ID tokens via Google's JWKS (stdlib + go-jose).
type googleFirebaseVerifier struct {
	projectID string
	client    *http.Client
	mu        sync.Mutex
	keys      map[string]*rsa.PublicKey
	fetchedAt time.Time
	// nextRefreshAt is the earliest time another fetch of Google's keys may start.
	nextRefreshAt time.Time
}

// firebaseKeyRefreshGap is the least time between two attempts to fetch Google's keys. Each
// attempt is an outside request, so a token with an unknown kid must not start one every time.
const firebaseKeyRefreshGap = 5 * time.Minute

// firebaseKeyEmptyRetryGap is the wait before retrying a failed fetch while no keys are cached at all.
// Without it, one failed first fetch would reject every valid token for the whole firebaseKeyRefreshGap.
const firebaseKeyEmptyRetryGap = 10 * time.Second

// firebaseKeyFetchTimeout bounds one fetch of Google's keys, which runs detached from the request.
const firebaseKeyFetchTimeout = 10 * time.Second

// firebaseKeyMaxAge is how long keys fetched successfully may be used without a new fetch.
const firebaseKeyMaxAge = time.Hour

var errFirebaseKeyUnknown = errors.New("unknown kid")

// NewGoogleFirebaseVerifier returns a JWKS-backed verifier for projectID.
func NewGoogleFirebaseVerifier(projectID string) FirebaseTokenVerifier {
	return &googleFirebaseVerifier{
		projectID: projectID,
		client:    &http.Client{},
	}
}

func (v *googleFirebaseVerifier) VerifyIDToken(ctx context.Context, idToken string) (FirebaseTokenClaims, error) {
	idToken = strings.TrimSpace(idToken)
	if idToken == "" || v.projectID == "" {
		return FirebaseTokenClaims{}, errFirebaseTokenInvalid
	}
	tok, err := jose.ParseSigned(idToken, []jose.SignatureAlgorithm{jose.RS256})
	if err != nil {
		return FirebaseTokenClaims{}, errFirebaseTokenInvalid
	}
	if len(tok.Signatures) == 0 {
		return FirebaseTokenClaims{}, errFirebaseTokenInvalid
	}
	kid := tok.Signatures[0].Protected.KeyID
	if kid == "" {
		kid = tok.Signatures[0].Header.KeyID
	}
	if kid == "" {
		return FirebaseTokenClaims{}, errFirebaseTokenInvalid
	}
	key, err := v.publicKey(ctx, kid)
	if err != nil {
		return FirebaseTokenClaims{}, errFirebaseTokenInvalid
	}
	payload, err := tok.Verify(key)
	if err != nil {
		return FirebaseTokenClaims{}, errFirebaseTokenInvalid
	}
	var claims firebaseIDTokenPayload
	if err := json.Unmarshal(payload, &claims); err != nil {
		return FirebaseTokenClaims{}, errFirebaseTokenInvalid
	}
	if err := validateFirebaseIDTokenClaims(claims, v.projectID, time.Now().UTC()); err != nil {
		return FirebaseTokenClaims{}, err
	}
	return FirebaseTokenClaims{UID: claims.Sub, Email: claims.Email}, nil
}

// firebaseIDTokenPayload is the JWT claim set needed for Firebase ID-token checks.
type firebaseIDTokenPayload struct {
	Aud      string `json:"aud"`
	Iss      string `json:"iss"`
	Sub      string `json:"sub"`
	Iat      int64  `json:"iat"`
	Exp      int64  `json:"exp"`
	AuthTime int64  `json:"auth_time"`
	Email    string `json:"email"`
}

// firebaseTokenClockSkew tolerates small clock drift for iat / auth_time (future) checks.
const firebaseTokenClockSkew = 5 * time.Minute

// validateFirebaseIDTokenClaims checks aud, iss, sub, iat, exp, and auth_time on a verified JWT payload.
func validateFirebaseIDTokenClaims(payload firebaseIDTokenPayload, projectID string, now time.Time) error {
	if payload.Aud != projectID || payload.Iss != firebaseIssuerPrefix+projectID {
		return errFirebaseTokenInvalid
	}
	if payload.Sub == "" {
		return errFirebaseTokenInvalid
	}
	nowUnix := now.UTC().Unix()
	skewSec := int64(firebaseTokenClockSkew / time.Second)
	if payload.Iat == 0 || payload.Iat > nowUnix+skewSec {
		return errFirebaseTokenInvalid
	}
	if payload.Exp <= nowUnix {
		return errFirebaseTokenInvalid
	}
	// Firebase requires auth_time present and not in the future (beyond clock skew).
	if payload.AuthTime == 0 || payload.AuthTime > nowUnix+skewSec {
		return errFirebaseTokenInvalid
	}
	return nil
}

// publicKey returns the key for kid. It fetches Google's keys only when the cached keys are too old
// or kid is unknown, and never more than once per firebaseKeyRefreshGap.
func (v *googleFirebaseVerifier) publicKey(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	now := time.Now().UTC()
	key, known := v.keys[kid]
	if known && firebaseKeyFresh(v.fetchedAt, now) {
		return key, nil
	}
	if err := v.refreshKeysIfDueLocked(ctx, now); err != nil {
		if known {
			return key, nil
		}
		return nil, err
	}
	key, known = v.keys[kid]
	if !known {
		return nil, errFirebaseKeyUnknown
	}
	return key, nil
}

// firebaseKeyFresh reports whether keys fetched at fetchedAt may still be used without a new fetch at now.
func firebaseKeyFresh(fetchedAt, now time.Time) bool {
	return now.Sub(fetchedAt) < firebaseKeyMaxAge
}

// firebaseKeyRefreshDue reports whether a fetch of Google's keys may start at now, given the earliest
// time nextRefreshAt. It only computes; it has no side effects.
func firebaseKeyRefreshDue(nextRefreshAt, now time.Time) bool {
	return !now.Before(nextRefreshAt)
}

// refreshKeysIfDueLocked fetches Google's keys unless the next fetch is not due yet. It returns the
// fetch error, and nil when it skipped.
func (v *googleFirebaseVerifier) refreshKeysIfDueLocked(ctx context.Context, now time.Time) error {
	if !firebaseKeyRefreshDue(v.nextRefreshAt, now) {
		return nil
	}
	v.nextRefreshAt = now.Add(firebaseKeyRefreshGap)
	err := v.fetchKeysLocked(ctx, now)
	if err != nil && len(v.keys) == 0 {
		// Nothing cached: allow a retry after firebaseKeyEmptyRetryGap instead of the full gap.
		v.nextRefreshAt = now.Add(firebaseKeyEmptyRetryGap)
	}
	return err
}

// fetchKeysLocked gets Google's keys and stores them with fetchedAt = now. The fetch is not cancelled
// with the caller: a closed connection must not count as a failed fetch (which would open the gap for
// free). Its own firebaseKeyFetchTimeout still bounds it.
func (v *googleFirebaseVerifier) fetchKeysLocked(ctx context.Context, now time.Time) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), firebaseKeyFetchTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, firebaseCertsURL, nil)
	if err != nil {
		return err
	}
	res, err := v.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("jwks status %d", res.StatusCode)
	}
	var doc struct {
		Keys []struct {
			Kid string `json:"kid"`
			Kty string `json:"kty"`
			N   string `json:"n"`
			E   string `json:"e"`
		} `json:"keys"`
	}
	if err := json.NewDecoder(res.Body).Decode(&doc); err != nil {
		return err
	}
	keys := make(map[string]*rsa.PublicKey, len(doc.Keys))
	for _, k := range doc.Keys {
		if k.Kty != "RSA" || k.Kid == "" {
			continue
		}
		pub, err := jwkToRSA(k.N, k.E)
		if err != nil {
			continue
		}
		keys[k.Kid] = pub
	}
	if len(keys) == 0 {
		return fmt.Errorf("empty jwks")
	}
	v.keys = keys
	v.fetchedAt = now
	return nil
}

func jwkToRSA(nB64, eB64 string) (*rsa.PublicKey, error) {
	nb, err := base64.RawURLEncoding.DecodeString(nB64)
	if err != nil {
		return nil, err
	}
	eb, err := base64.RawURLEncoding.DecodeString(eB64)
	if err != nil {
		return nil, err
	}
	var eInt int
	for _, b := range eb {
		eInt = eInt<<8 + int(b)
	}
	if eInt == 0 {
		return nil, fmt.Errorf("bad exponent")
	}
	return &rsa.PublicKey{N: new(big.Int).SetBytes(nb), E: eInt}, nil
}
