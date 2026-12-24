package kanban

import (
	"context"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	jose "github.com/go-jose/go-jose/v4"
)

const (
	appleCallbackPath = "/api/auth/apple/callback"
	// appleIssuer is the issuer of ID tokens and the audience of client secrets.
	appleIssuer          = "https://appleid.apple.com"
	appleClientSecretTTL = 5 * time.Minute
)

// appleOAuthClient talks to Apple for the authorization-code flow. Apple documents no PKCE, so
// the ID token's nonce ties the code to the browser that started the flow.
type appleOAuthClient struct {
	config            AppleLoginConfig
	redirectURI, base string
	http              *http.Client
	now               func() time.Time
}

func newAppleOAuthClient(config AppleLoginConfig, publicOrigin string, now func() time.Time) appleOAuthClient {
	return appleOAuthClient{
		config: config, redirectURI: publicOrigin + appleCallbackPath,
		base: "https://appleid.apple.com", http: newOAuthHTTPClient(), now: now,
	}
}

// authorizeURL asks for no scope: a scope would make Apple return by a cross-site POST, without
// our cookies. Apple has no way to ask for an account choice.
func (c appleOAuthClient) authorizeURL(state, verifier string, _ bool) string {
	return c.base + "/auth/authorize?" + url.Values{
		"client_id":     {c.config.clientID},
		"redirect_uri":  {c.redirectURI},
		"response_type": {"code"},
		"response_mode": {"query"},
		"state":         {state},
		"nonce":         {sha256Base64URL(verifier)},
	}.Encode()
}

// subject returns the sub claim, Apple's stable ID of the person.
func (c appleOAuthClient) subject(ctx context.Context, code, verifier string) (string, error) {
	now := c.now()
	secret, err := c.clientSecret(now)
	if err != nil {
		return "", errors.New("apple client secret: signing failed")
	}
	form := url.Values{
		"client_id":     {c.config.clientID},
		"client_secret": {secret},
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {c.redirectURI},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/auth/token", strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var token struct {
		oauthErrorCode
		IDToken string `json:"id_token"`
	}
	if err := doOAuthJSON(c.http, req, &token); err != nil {
		return "", fmt.Errorf("apple token exchange: %w", err)
	}
	if token.IDToken == "" {
		return "", fmt.Errorf("apple token exchange: no id token%s", token.oauthErrorCode)
	}
	return appleSubject(token.IDToken, c.config.clientID, sha256Base64URL(verifier), now)
}

// clientSecret is a short-lived JWT signed with the key registered at Apple.
func (c appleOAuthClient) clientSecret(now time.Time) (string, error) {
	signer, err := jose.NewSigner(jose.SigningKey{
		Algorithm: jose.ES256, Key: jose.JSONWebKey{Key: c.config.key, KeyID: c.config.keyID},
	}, nil)
	if err != nil {
		return "", err
	}
	claims, err := json.Marshal(map[string]any{
		"iss": c.config.teamID, "iat": now.Unix(), "exp": now.Add(appleClientSecretTTL).Unix(),
		"aud": appleIssuer, "sub": c.config.clientID,
	})
	if err != nil {
		return "", err
	}
	signed, err := signer.Sign(claims)
	if err != nil {
		return "", err
	}
	return signed.CompactSerialize()
}

// appleSubject checks the claims of an ID token and returns its subject. The signature is not
// checked, so raw must come directly from Apple's token endpoint over TLS (OpenID Connect Core
// 3.1.3.7, item 6), never from a browser.
func appleSubject(raw, clientID, nonce string, now time.Time) (string, error) {
	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		return "", errors.New("apple id token: malformed")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return "", errors.New("apple id token: malformed")
	}
	var claims struct {
		Issuer   string `json:"iss"`
		Audience string `json:"aud"`
		Expires  int64  `json:"exp"`
		Nonce    string `json:"nonce"`
		Subject  string `json:"sub"`
	}
	if json.Unmarshal(payload, &claims) != nil {
		return "", errors.New("apple id token: malformed")
	}
	switch {
	case claims.Issuer != appleIssuer:
		return "", errors.New("apple id token: wrong iss")
	case claims.Audience != clientID:
		return "", errors.New("apple id token: wrong aud")
	case claims.Expires <= now.Unix():
		return "", errors.New("apple id token: expired")
	case subtle.ConstantTimeCompare([]byte(claims.Nonce), []byte(nonce)) != 1:
		return "", errors.New("apple id token: wrong nonce")
	case !validOAuthSubject(claims.Subject) || strings.TrimSpace(claims.Subject) != claims.Subject:
		return "", errors.New("apple id token: unusable sub")
	}
	return claims.Subject, nil
}
