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
	firebaseCertsURL     = "https://www.googleapis.com/service_accounts/v1/jwk/securetoken@system.gserviceaccount.com"
	firebaseIssuerPrefix = "https://securetoken.google.com/"
	msgFirebaseUnavailable = "Firebase 認証は現在利用できません。"
)

// googleFirebaseVerifier verifies Firebase ID tokens via Google's JWKS (stdlib + go-jose).
type googleFirebaseVerifier struct {
	projectID string
	client    *http.Client
	mu        sync.Mutex
	keys      map[string]*rsa.PublicKey
	fetchedAt time.Time
}

// NewGoogleFirebaseVerifier returns a JWKS-backed verifier for projectID.
func NewGoogleFirebaseVerifier(projectID string) FirebaseTokenVerifier {
	return &googleFirebaseVerifier{
		projectID: projectID,
		client:    &http.Client{Timeout: 10 * time.Second},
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

func (v *googleFirebaseVerifier) publicKey(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if key, ok := v.keys[kid]; ok && time.Since(v.fetchedAt) < time.Hour {
		return key, nil
	}
	if err := v.refreshKeysLocked(ctx); err != nil {
		if key, ok := v.keys[kid]; ok {
			return key, nil
		}
		return nil, err
	}
	key, ok := v.keys[kid]
	if !ok {
		return nil, fmt.Errorf("unknown kid")
	}
	return key, nil
}

func (v *googleFirebaseVerifier) refreshKeysLocked(ctx context.Context) error {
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
	v.fetchedAt = time.Now().UTC()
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
