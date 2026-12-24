package kanban

import (
	"context"
	"crypto/subtle"
	"net/http"
	"strings"
)

const (
	schedulerAuthMethod = "scheduler_token"
	// schedulerLimiterKey is both the limiter key and the audit login_name (there is no per-account name).
	schedulerLimiterKey = "scheduler"
)

// schedulerTokenOK reports whether the request carries the configured X-Scheduler-Token.
// Order matters: nothing is counted when there is no token to guess (server token unset) or no
// header sent; a locked IP is rejected before any comparison; only a real mismatch is a failure.
// Failures and lock-outs are audited as auth.login; the token value is never logged.
func (h handler) schedulerTokenOK(r *http.Request) bool {
	want := h.schedulerJobToken
	if want == "" {
		return false
	}
	got := strings.TrimSpace(r.Header.Get(SchedulerTokenHeader))
	if got == "" {
		return false
	}
	ip := clientIP(r)
	now := h.now().UTC()
	if !h.schedulerAttempts.Allow(schedulerLimiterKey, ip, now) {
		auditAuthLoginWarn("locked", schedulerAuthMethod, schedulerLimiterKey, ip)
		return false
	}
	if subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 {
		h.schedulerAttempts.RecordFailure(schedulerLimiterKey, ip, now)
		auditAuthLoginWarn("failure", schedulerAuthMethod, schedulerLimiterKey, ip)
		return false
	}
	// Clears only the key+IP counter; the IP-only counter stays, so failures still accumulate across a success.
	h.schedulerAttempts.RecordSuccess(schedulerLimiterKey, ip)
	return true
}

// requireJobRunnerAuth guards scheduler-triggered POSTs: JSON, then token or admin session.
// Origin is checked by withOriginGuard; these routes read no body, so decode does not check Content-Type.
// On success it returns the context to work with: a job works on every project.
func (h handler) requireJobRunnerAuth(w http.ResponseWriter, r *http.Request) (context.Context, bool) {
	if !requireJSONContentType(w, r) {
		return nil, false
	}
	ok := h.schedulerTokenOK(r)
	if !ok {
		_, ok = h.jobRunnerAdminFromSession(r)
	}
	if !ok {
		reply(w, http.StatusForbidden, map[string]string{"message": msgForbidden})
		return nil, false
	}
	return withProjectAccess(r.Context(), allProjects()), true
}

// jobRunnerAdminFromSession resolves an admin on session-exempt job routes (middleware skips session).
func (h handler) jobRunnerAdminFromSession(r *http.Request) (User, bool) {
	c, err := r.Cookie(SessionCookieName)
	if err != nil || c.Value == "" {
		return User{}, false
	}
	user, err := h.repo.UserBySessionID(r.Context(), c.Value, h.now().UTC())
	if err != nil || user.Disabled || user.Role != RoleAdmin {
		return User{}, false
	}
	return user, true
}
