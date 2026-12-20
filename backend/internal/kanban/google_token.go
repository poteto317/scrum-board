package kanban

import (
	"context"
	"crypto/subtle"
	"errors"
	"strings"
	"time"

	jose "github.com/go-jose/go-jose/v4"
	"google.golang.org/api/idtoken"
)

func verifyGoogleToken(ctx context.Context, raw, clientID, nonce string, now time.Time) (string, error) {
	return verifyGoogleTokenWith(ctx, raw, clientID, nonce, now, idtoken.Validate)
}

func verifyGoogleTokenWith(ctx context.Context, raw, clientID, nonce string, now time.Time, validate func(context.Context, string, string) (*idtoken.Payload, error)) (string, error) {
	invalid := errors.New("invalid Google ID token")
	if strings.TrimSpace(clientID) == "" || nonce == "" {
		return "", invalid
	}
	// Restrict validation to Google's OAuth keys. idtoken also supports IAP ES256 tokens.
	if _, err := jose.ParseSignedCompact(raw, []jose.SignatureAlgorithm{jose.RS256}); err != nil {
		return "", invalid
	}
	p, err := validate(ctx, raw, clientID)
	if err != nil {
		return "", invalid
	}
	if p.Issuer != "https://accounts.google.com" && p.Issuer != "accounts.google.com" {
		return "", invalid
	}
	if p.Audience != clientID || strings.TrimSpace(p.Subject) == "" || p.Subject != strings.TrimSpace(p.Subject) {
		return "", invalid
	}
	ts := now.Unix()
	if p.Expires <= ts || p.IssuedAt <= 0 || p.IssuedAt >= p.Expires || p.IssuedAt < ts-300 || p.IssuedAt > ts+60 {
		return "", invalid
	}
	actual, _ := p.Claims["nonce"].(string)
	if subtle.ConstantTimeCompare([]byte(nonce), []byte(actual)) != 1 {
		return "", invalid
	}
	return p.Subject, nil
}
