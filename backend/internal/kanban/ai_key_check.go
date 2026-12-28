package kanban

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"
)

type keyState string

const (
	keyActive   keyState = "active"
	keyInvalid  keyState = "invalid"
	keyUnknown  keyState = "unknown"
	keyMissing  keyState = "missing"
	keyDisabled keyState = "disabled"
)

type keyProbe func(context.Context, string, string) keyState

// Never forward an API credential to a redirect or expose a provider error.
func newKeyProbe(transport http.RoundTripper) keyProbe {
	client := http.Client{Timeout: 5 * time.Second, Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return func(ctx context.Context, provider, key string) keyState {
		url := "https://api.openai.com/v1/models"
		if provider == AIProviderClaude {
			url = "https://api.anthropic.com/v1/models"
		} else if provider != AIProviderOpenAI {
			return keyUnknown
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return keyUnknown
		}
		if provider == AIProviderClaude {
			req.Header.Set("x-api-key", key)
			req.Header.Set("anthropic-version", "2023-06-01")
		} else {
			req.Header.Set("Authorization", "Bearer "+key)
		}
		resp, err := client.Do(req)
		if err != nil {
			return keyUnknown
		}
		defer resp.Body.Close()
		return classifyKey(provider, resp.StatusCode, resp.Body)
	}
}

func classifyKey(provider string, status int, body io.Reader) keyState {
	if status != 200 && status != 401 {
		return keyUnknown
	}
	var result struct {
		Data  []json.RawMessage
		Error struct{ Type, Code, Message string }
	}
	if json.NewDecoder(io.LimitReader(body, 2<<20)).Decode(&result) != nil {
		return keyUnknown
	}
	if status == 200 && result.Data != nil {
		return keyActive
	}
	if status != 401 {
		return keyUnknown
	}
	e := result.Error
	switch strings.ToLower(e.Code) {
	case "invalid_api_key", "expired_api_key", "api_key_expired", "api_key_revoked":
		return keyInvalid
	}
	if provider == AIProviderClaude && e.Type == "authentication_error" {
		switch strings.ToLower(strings.TrimSpace(e.Message)) {
		case "invalid x-api-key", "invalid api key", "api key expired", "api key has expired", "api key has been revoked":
			return keyInvalid
		}
	}
	return keyUnknown
}
