package kanban

import (
	"net/url"
	"strings"
	"unicode/utf8"
)

const maxRepositoryURLLen = 2048

// validateRepositoryURL accepts empty/whitespace (clear). Non-empty must be https,
// with a non-empty host, no userinfo, and length ≤ maxRepositoryURLLen. No host allowlist.
func validateRepositoryURL(raw string) bool {
	s := strings.TrimSpace(raw)
	if s == "" {
		return true
	}
	return isAllowedRepositoryURL(s)
}

func isAllowedRepositoryURL(raw string) bool {
	s := strings.TrimSpace(raw)
	if s == "" || utf8.RuneCountInString(s) > maxRepositoryURLLen {
		return false
	}
	// Keep in sync with FE isAllowedRepositoryUrl: require a literal https://
	// prefix and a non-empty authority without '@' before url.Parse, so
	// https:/host and https:///host are rejected the same way on both sides.
	if !strings.HasPrefix(s, "https://") {
		return false
	}
	authority := s[len("https://"):]
	if i := strings.IndexByte(authority, '/'); i >= 0 {
		authority = authority[:i]
	}
	if authority == "" || strings.Contains(authority, "@") {
		return false
	}
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return false
	}
	return true
}
