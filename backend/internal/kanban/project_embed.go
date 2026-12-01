package kanban

import (
	"net/url"
	"strings"
)

const maxDrawMyMapEmbedURLLen = 2048

// validateDrawMyMapEmbedURL accepts empty/whitespace (clear). Non-empty must be https
// with "/share/" in the URL path (query/fragment alone do not qualify).
func validateDrawMyMapEmbedURL(raw string) bool {
	s := strings.TrimSpace(raw)
	if s == "" {
		return true
	}
	return isAllowedDrawMyMapEmbedURL(s)
}

func isAllowedDrawMyMapEmbedURL(raw string) bool {
	s := strings.TrimSpace(raw)
	if s == "" || len(s) > maxDrawMyMapEmbedURLLen {
		return false
	}
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return false
	}
	return strings.Contains(u.Path, "/share/")
}

// sanitizeStoredDrawMyMapEmbedURL returns the stored URL only when it still passes
// embed rules; otherwise nil (treat as unset for GET responses).
func sanitizeStoredDrawMyMapEmbedURL(raw *string) *string {
	if raw == nil {
		return nil
	}
	if !isAllowedDrawMyMapEmbedURL(*raw) {
		return nil
	}
	return raw
}
