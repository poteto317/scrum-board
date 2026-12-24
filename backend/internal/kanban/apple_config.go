package kanban

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/x509"
	"encoding/pem"
	"log/slog"
	"net"
	"net/url"
	"strings"
)

// AppleLoginConfig holds what "Sign in with Apple" needs. The zero value is off.
type AppleLoginConfig struct {
	clientID, teamID, keyID string
	key                     *ecdsa.PrivateKey
}

// ParseAppleLoginConfig reads the APPLE_LOGIN_* settings. If they are incomplete or unusable, it logs
// why and returns the zero value. The private key is never logged.
func ParseAppleLoginConfig(getenv func(string) string) AppleLoginConfig {
	get := func(name string) string { return strings.TrimSpace(getenv(name)) }
	cfg := AppleLoginConfig{
		clientID: get("APPLE_LOGIN_CLIENT_ID"), teamID: get("APPLE_LOGIN_TEAM_ID"), keyID: get("APPLE_LOGIN_KEY_ID"),
	}
	privateKey := get("APPLE_LOGIN_PRIVATE_KEY")
	if cfg == (AppleLoginConfig{}) && privateKey == "" {
		return AppleLoginConfig{}
	}
	off := func(reason string) AppleLoginConfig {
		slog.Warn("APPLE_LOGIN_* ignored; Apple login stays off", "reason", reason)
		return AppleLoginConfig{}
	}
	if cfg.clientID == "" || cfg.teamID == "" || cfg.keyID == "" || privateKey == "" {
		return off("APPLE_LOGIN_CLIENT_ID, APPLE_LOGIN_TEAM_ID, APPLE_LOGIN_KEY_ID and APPLE_LOGIN_PRIVATE_KEY must all be set")
	}
	if !appleAcceptsOrigin(NormalizePublicOrigin(getenv("PUBLIC_ORIGIN"))) {
		return off("PUBLIC_ORIGIN must be https with a domain name; Apple refuses localhost and IP addresses")
	}
	if cfg.key = parseAppleKey(privateKey); cfg.key == nil {
		return off("APPLE_LOGIN_PRIVATE_KEY is not a P-256 private key in PEM (PKCS#8)")
	}
	return cfg
}

// parseAppleKey returns nil when raw is unusable. It drops the parse error, which could quote the key.
// Line breaks may be written as \n, to fit the key into a one-line setting.
func parseAppleKey(raw string) *ecdsa.PrivateKey {
	block, _ := pem.Decode([]byte(strings.ReplaceAll(raw, `\n`, "\n")))
	if block == nil {
		return nil
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil
	}
	key, ok := parsed.(*ecdsa.PrivateKey)
	if !ok || key.Curve != elliptic.P256() {
		return nil
	}
	return key
}

func appleAcceptsOrigin(origin string) bool {
	u, err := url.Parse(origin)
	if err != nil || u.Scheme != "https" {
		return false
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	return host != "" && host != "localhost" && !strings.HasSuffix(host, ".localhost") && net.ParseIP(host) == nil
}
