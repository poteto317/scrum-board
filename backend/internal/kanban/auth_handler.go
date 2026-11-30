package kanban

import (
	"errors"
	"net"
	"net/http"
	"strings"
	"time"
)

// login relies on withOriginGuard for Origin and on decode for Content-Type (#172).
func (h handler) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		LoginName string `json:"loginName"`
		Password  string `json:"password"`
	}
	if !decode(w, r, &in) {
		return
	}
	loginName := strings.TrimSpace(in.LoginName)
	ip := clientIP(r)
	if loginName == "" || in.Password == "" {
		auditAuthLoginWarn("failure", "login", "", ip)
		reply(w, 401, map[string]string{"message": msgLoginFailed})
		return
	}
	now := time.Now().UTC()
	// verifyCredentials clears login-key failures once credentials are accepted (before session I/O),
	// so a transient CreateSession failure does not push a valid user toward 429.
	user, result := h.verifyCredentials(r, h.loginAttempts, loginName, in.Password, "login", now)
	switch result {
	case credentialLocked:
		reply(w, 429, map[string]string{"message": msgLoginRateLimited})
		return
	case credentialRejected:
		reply(w, 401, map[string]string{"message": msgLoginFailed})
		return
	}
	sess, err := h.repo.CreateSession(r.Context(), user.ID, now)
	if err != nil {
		fail(w, err)
		return
	}
	auditAuthLoginSuccess(user.LoginName, ip, user.ID)
	// Opportunistic expired-session cleanup; failure is best-effort and must not block login.
	h.purgeExpiredSessionsBestEffort(r.Context(), now)
	pub, err := h.userPublic(r.Context(), user)
	if err != nil {
		_ = h.repo.DeleteSession(r.Context(), sess.ID)
		fail(w, err)
		return
	}
	setSessionCookie(w, r, sess.ID, sess.ExpiresAt)
	reply(w, 200, pub)
}

// credentialResult is the outcome of verifyCredentials.
type credentialResult int

const (
	credentialAccepted credentialResult = iota
	credentialRejected                  // unknown/disabled user, lookup error, or wrong password (failure recorded)
	credentialLocked                    // limiter refused: no lookup, no compare, nothing recorded
)

// verifyCredentials is the rate-limited password check shared by POST /api/auth/login and
// Authorization: Basic. loginName must already be trimmed and non-empty; callers decide how
// to reply. Order: Allow → lookup → success-cache hit (skip compare) or one compare
// (dummy hash when missing/disabled/lookup error — do not short-circuit reject paths, L-085)
// → RecordFailure or RecordSuccess on the given limiter. A successful cache hit skips bcrypt;
// reject paths and first-time success still compare once. authMethod is "login" or "basic"
// for security audit attrs. Success is not audited here (form login audits after CreateSession;
// Basic success is not audited per request).
func (h handler) verifyCredentials(r *http.Request, limiter LoginAttemptLimiter, loginName, password, authMethod string, now time.Time) (User, credentialResult) {
	loginKey := strings.ToLower(loginName)
	ip := clientIP(r)
	if !limiter.Allow(loginKey, ip, now) {
		auditAuthLoginWarn("locked", authMethod, loginKey, ip)
		return User{}, credentialLocked
	}
	user, err := h.repo.GetUserByLoginName(r.Context(), loginName)
	okUser := err == nil && !user.Disabled
	hash := loginPasswordHash(user, err)
	if okUser && h.credSuccessCache.get(loginKey, password, hash, now) {
		limiter.RecordSuccess(loginKey, ip)
		return user, credentialAccepted
	}
	match := h.checkPassword(hash, password)
	if !okUser || !match {
		limiter.RecordFailure(loginKey, ip, now)
		auditAuthLoginWarn("failure", authMethod, loginKey, ip)
		return User{}, credentialRejected
	}
	h.credSuccessCache.put(loginKey, password, hash, now)
	limiter.RecordSuccess(loginKey, ip)
	return user, credentialAccepted
}

func clientIP(r *http.Request) string {
	// Prefer X-Real-IP from our nginx (set from $remote_addr), not client-supplied XFF.
	if rip := strings.TrimSpace(r.Header.Get("X-Real-IP")); rip != "" {
		return rip
	}
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		if i := strings.IndexByte(xff, ','); i >= 0 {
			return strings.TrimSpace(xff[:i])
		}
		return strings.TrimSpace(xff)
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (h handler) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(SessionCookieName); err == nil && c.Value != "" {
		_ = h.repo.DeleteSession(r.Context(), c.Value)
	}
	clearSessionCookie(w, r)
	w.Header().Set("Clear-Site-Data", `"cache"`)
	w.WriteHeader(204)
}

// logoutAll requires a valid session Cookie (Basic alone is not enough).
// withSessionAuth also accepts Basic, so we re-resolve the actor from the Cookie here (COOKIE_ONLY).
func (h handler) logoutAll(w http.ResponseWriter, r *http.Request) {
	c, err := r.Cookie(SessionCookieName)
	if err != nil || c.Value == "" {
		reply(w, 401, map[string]string{"message": msgLoginRequired})
		return
	}
	now := time.Now().UTC()
	actor, err := h.repo.UserBySessionID(r.Context(), c.Value, now)
	if err != nil {
		reply(w, 401, map[string]string{"message": msgLoginRequired})
		return
	}
	if err := h.repo.DeleteSessionsForUser(r.Context(), actor.ID); err != nil {
		fail(w, err)
		return
	}
	clearSessionCookie(w, r)
	w.Header().Set("Clear-Site-Data", `"cache"`)
	w.WriteHeader(204)
}

func (h handler) me(w http.ResponseWriter, r *http.Request) {
	user, ok := CurrentUser(r.Context())
	if !ok {
		reply(w, 401, map[string]string{"message": msgLoginRequired})
		return
	}
	pub, err := h.userPublic(r.Context(), user)
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, pub)
}

// changePassword requires a valid session Cookie (Basic alone is not enough).
// withSessionAuth also accepts Basic, so we re-resolve the actor from the Cookie here (COOKIE_ONLY).
func (h handler) changePassword(w http.ResponseWriter, r *http.Request) {
	c, err := r.Cookie(SessionCookieName)
	if err != nil || c.Value == "" {
		reply(w, 401, map[string]string{"message": msgLoginRequired})
		return
	}
	now := time.Now().UTC()
	actor, err := h.repo.UserBySessionID(r.Context(), c.Value, now)
	if err != nil {
		reply(w, 401, map[string]string{"message": msgLoginRequired})
		return
	}
	var in struct {
		CurrentPassword string `json:"currentPassword"`
		NewPassword     string `json:"newPassword"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.CurrentPassword == "" || in.NewPassword == "" {
		invalid(w, msgUserInvalid)
		return
	}
	user, ok := h.changeOwnPasswordAndReissue(w, r, actor, in.CurrentPassword, in.NewPassword, now)
	if !ok {
		return
	}
	pub, err := h.userPublic(r.Context(), user)
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, pub)
}

// changeOwnPasswordAndReissue rate-limits, updates the password (clearing all sessions),
// then issues a new Cookie. Shared by POST /api/auth/change-password and self PATCH.
// On success it returns the updated user and true (caller writes the JSON body).
// On failure it writes the error response and returns false. RecordSuccess runs before CreateSession (L-213).
func (h handler) changeOwnPasswordAndReissue(w http.ResponseWriter, r *http.Request, actor User, currentPassword, newPassword string, now time.Time) (User, bool) {
	loginKey := strings.ToLower(actor.LoginName)
	ip := clientIP(r)
	if !h.loginAttempts.Allow(loginKey, ip, now) {
		reply(w, 429, map[string]string{"message": msgLoginRateLimited})
		return User{}, false
	}
	user, err := h.repo.ChangeOwnPassword(r.Context(), actor.ID, currentPassword, newPassword, now)
	if err != nil {
		if errors.Is(err, ErrCurrentPassword) {
			h.loginAttempts.RecordFailure(loginKey, ip, now)
			reply(w, 401, map[string]string{"message": msgCurrentPassword})
			return User{}, false
		}
		failUserWrite(w, err)
		return User{}, false
	}
	// Same order as login: clear attempt counters before session I/O.
	// If CreateSession fails after ChangeOwnPassword, all sessions are already gone (same class of risk as login after credential accept).
	h.loginAttempts.RecordSuccess(loginKey, ip)
	// Password change already persisted; audit even if CreateSession fails below.
	auditUserUpdateSuccess(actor.ID, ip, user, false, false, true)
	persistPasswordChangeAudit(r.Context(), h.repo, actor.ID, user.ID, ip)
	sess, err := h.repo.CreateSession(r.Context(), user.ID, now)
	if err != nil {
		fail(w, err)
		return User{}, false
	}
	setSessionCookie(w, r, sess.ID, sess.ExpiresAt)
	return user, true
}
