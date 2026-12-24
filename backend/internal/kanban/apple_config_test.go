package kanban

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"maps"
	"strings"
	"testing"
)

func pemKey(t *testing.T, key any) string {
	t.Helper()
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
}

func TestParseAppleLoginConfig(t *testing.T) {
	key := pemKey(t, testAppleConfig().key)
	p384, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	full := map[string]string{
		"APPLE_LOGIN_CLIENT_ID": "services.id", "APPLE_LOGIN_TEAM_ID": "TEAM123456", "APPLE_LOGIN_KEY_ID": "KEY1234567",
		"APPLE_LOGIN_PRIVATE_KEY": key, "PUBLIC_ORIGIN": "https://board.example",
	}
	const missing, origin, badKey = "must all be set", "PUBLIC_ORIGIN must be https", "not a P-256 private key"
	for name, tc := range map[string]struct {
		changes map[string]string
		warning string // empty: accepted
	}{
		"complete":             {nil, ""},
		"key on one line":      {map[string]string{"APPLE_LOGIN_PRIVATE_KEY": strings.ReplaceAll(key, "\n", `\n`)}, ""},
		"spaces around":        {map[string]string{"APPLE_LOGIN_CLIENT_ID": " services.id\n", "APPLE_LOGIN_TEAM_ID": "\tTEAM123456 ", "APPLE_LOGIN_KEY_ID": "KEY1234567\r\n", "APPLE_LOGIN_PRIVATE_KEY": "\n " + key + " \n"}, ""},
		"origin with a port":   {map[string]string{"PUBLIC_ORIGIN": "https://board.example:8443/"}, ""},
		"no client":            {map[string]string{"APPLE_LOGIN_CLIENT_ID": ""}, missing},
		"blank team":           {map[string]string{"APPLE_LOGIN_TEAM_ID": " \n"}, missing},
		"no key ID":            {map[string]string{"APPLE_LOGIN_KEY_ID": ""}, missing},
		"no key":               {map[string]string{"APPLE_LOGIN_PRIVATE_KEY": ""}, missing},
		"only the key":         {map[string]string{"APPLE_LOGIN_CLIENT_ID": "", "APPLE_LOGIN_TEAM_ID": "", "APPLE_LOGIN_KEY_ID": ""}, missing},
		"not a key":            {map[string]string{"APPLE_LOGIN_PRIVATE_KEY": strings.Split(key, "\n")[1]}, badKey},
		"broken key":           {map[string]string{"APPLE_LOGIN_PRIVATE_KEY": strings.Replace(key, "\nM", "\nA", 1)}, badKey},
		"P-384":                {map[string]string{"APPLE_LOGIN_PRIVATE_KEY": pemKey(t, p384)}, badKey},
		"RSA":                  {map[string]string{"APPLE_LOGIN_PRIVATE_KEY": pemKey(t, rsaKey)}, badKey},
		"no origin":            {map[string]string{"PUBLIC_ORIGIN": ""}, origin},
		"http":                 {map[string]string{"PUBLIC_ORIGIN": "http://board.example"}, origin},
		"localhost":            {map[string]string{"PUBLIC_ORIGIN": "https://LOCALHOST:4200"}, origin},
		"localhost with dot":   {map[string]string{"PUBLIC_ORIGIN": "https://localhost."}, origin},
		"name under localhost": {map[string]string{"PUBLIC_ORIGIN": "https://board.localhost"}, origin},
		"IPv4":                 {map[string]string{"PUBLIC_ORIGIN": "https://192.0.2.1"}, origin},
		"IPv6":                 {map[string]string{"PUBLIC_ORIGIN": "https://[2001:db8::1]:443"}, origin},
	} {
		t.Run(name, func(t *testing.T) {
			env := maps.Clone(full)
			maps.Copy(env, tc.changes)
			log := withAuditLog(t)
			cfg := ParseAppleLoginConfig(func(k string) string { return env[k] })
			if tc.warning == "" {
				if cfg.clientID != "services.id" || cfg.teamID != "TEAM123456" || cfg.keyID != "KEY1234567" ||
					!cfg.key.Equal(testAppleConfig().key) || log.Len() != 0 {
					t.Fatal(cfg.clientID, cfg.teamID, cfg.keyID, log)
				}
				return
			}
			if cfg != (AppleLoginConfig{}) || strings.Count(log.String(), "\n") != 1 || !strings.Contains(log.String(), tc.warning) {
				t.Fatal(log)
			}
			for line := range strings.Lines(strings.ReplaceAll(env["APPLE_LOGIN_PRIVATE_KEY"], `\n`, "\n")) {
				if line = strings.TrimSpace(line); line != "" && strings.Contains(log.String(), line) {
					t.Fatal("the warning quotes the key")
				}
			}
		})
	}
	t.Run("nothing set", func(t *testing.T) {
		log := withAuditLog(t)
		cfg := ParseAppleLoginConfig(func(k string) string { return map[string]string{"PUBLIC_ORIGIN": "http://localhost"}[k] })
		if cfg != (AppleLoginConfig{}) || log.Len() != 0 {
			t.Fatal(log)
		}
	})
}
