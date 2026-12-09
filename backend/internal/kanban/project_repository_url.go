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
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return false
	}
	return true
}
