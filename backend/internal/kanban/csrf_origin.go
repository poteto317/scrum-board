package kanban

import (
	"mime"
	"net/http"
	"strings"
)

const (
	SchedulerTokenHeader      = "X-Scheduler-Token"
	HandlerTestSchedulerToken = "handler-test-scheduler-token"
	msgUnsupportedContentType = "Content-Typeはapplication/jsonにしてください。"
	msgForbiddenOrigin        = "リクエスト元が不正です。"
)

func requireJSONContentType(w http.ResponseWriter, r *http.Request) bool {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		reply(w, http.StatusUnsupportedMediaType, map[string]string{"message": msgUnsupportedContentType})
		return false
	}
	return true
}

// requestOriginURL is the canonical browser origin for this request (scheme + host).
func requestOriginURL(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	host := r.Host
	if host == "" {
		host = "localhost"
	}
	return scheme + "://" + host
}

// originAllowed reports whether a non-empty Origin matches PUBLIC_ORIGIN (or the request's own origin).
func (h handler) originAllowed(origin string, r *http.Request) bool {
	want := h.publicOrigin
	if want == "" {
		want = requestOriginURL(r)
	}
	return strings.EqualFold(origin, want)
}

// withOriginGuard rejects state-changing requests from other origins before session auth (#172).
// Browsers send Origin on POST/PUT/PATCH/DELETE; non-browser clients (curl, MCP, Cloud Scheduler)
// send neither Origin nor Sec-Fetch-Site and are not CSRF targets, so they pass.
func (h handler) withOriginGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if stateChangingMethod(r.Method) && !h.requestFromAllowedOrigin(r) {
			reply(w, http.StatusForbidden, map[string]string{"message": msgForbiddenOrigin})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func stateChangingMethod(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	default:
		return true
	}
}

// requestFromAllowedOrigin: Origin present → must match (originAllowed); absent → reject only
// cross-site / same-site fetch metadata (sibling subdomains are rejected too).
func (h handler) requestFromAllowedOrigin(r *http.Request) bool {
	if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" {
		return h.originAllowed(origin, r)
	}
	switch strings.ToLower(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site"))) {
	case "cross-site", "same-site":
		return false
	default:
		return true
	}
}
