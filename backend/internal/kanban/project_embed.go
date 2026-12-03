package kanban

import (
	"net"
	"net/url"
	"os"
	"strings"
)

const maxDrawMyMapEmbedURLLen = 2048

// defaultDrawMyMapEmbedHosts are the only iframe origins allowed unless
// DRAW_MY_MAP_EMBED_HOSTS (comma-separated hostnames) overrides at process start.
var defaultDrawMyMapEmbedHosts = []string{
	"draw-my-map.example",
}

func normalizeDrawMyMapEmbedHost(host string) string {
	host = strings.ToLower(strings.TrimSpace(host))
	if host == "" {
		return ""
	}
	// host:port and [ipv6]:port — bare hostnames / IPv6 without port stay intact.
	if h, _, err := net.SplitHostPort(host); err == nil {
		return h
	}
	return strings.Trim(host, "[]")
}

func isDrawMyMapEmbedHostAllowed(host string) bool {
	host = normalizeDrawMyMapEmbedHost(host)
	if host == "" {
		return false
	}
	for _, allowed := range resolvedDrawMyMapEmbedHosts() {
		if host == normalizeDrawMyMapEmbedHost(allowed) {
			return true
		}
	}
	return false
}

func resolvedDrawMyMapEmbedHosts() []string {
	if raw := strings.TrimSpace(os.Getenv("DRAW_MY_MAP_EMBED_HOSTS")); raw != "" {
		parts := strings.Split(raw, ",")
		out := make([]string, 0, len(parts))
		for _, p := range parts {
			p = strings.TrimSpace(p)
			if p != "" {
				out = append(out, p)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	return defaultDrawMyMapEmbedHosts
}

// validateDrawMyMapEmbedURL accepts empty/whitespace (clear). Non-empty must be https
// with "/share/" in the URL path (query/fragment alone do not qualify) and an allowlisted host.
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
	if !isDrawMyMapEmbedHostAllowed(u.Hostname()) {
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
