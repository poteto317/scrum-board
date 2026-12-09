package kanban

import (
	"context"
	"net/http"
	"strings"
	"time"
)

type ctxKey int

const currentUserKey ctxKey = 1

// CurrentUser returns the authenticated user from request context.
func CurrentUser(ctx context.Context) (User, bool) {
	u, ok := ctx.Value(currentUserKey).(User)
	return u, ok
}

func withUser(ctx context.Context, u User) context.Context {
	return context.WithValue(ctx, currentUserKey, u)
}

func sessionExempt(r *http.Request) bool {
	path := r.URL.Path
	switch {
	case r.Method == http.MethodPost && path == "/api/auth/login":
		return true
	case r.Method == http.MethodPost && path == "/api/auth/firebase":
		return true
	case r.Method == http.MethodPost && path == "/api/auth/logout":
		return true
	case r.Method == http.MethodPost && path == "/api/trash/purge":
		return true
	case r.Method == http.MethodPost && path == "/api/sessions/purge":
		return true
	case r.Method == http.MethodPost && path == "/api/ai-chat-images/purge":
		return true
	case r.Method == http.MethodPost && path == "/api/recurring/run":
		return true
	case r.Method == http.MethodPost && path == "/api/sprints/run-weekly":
		return true
	case r.Method == http.MethodPost && path == "/api/archive/auto-archive":
		return true
	case r.Method == http.MethodGet && path == "/api/public-config":
		return true
	case r.Method == http.MethodGet && path == "/api/health":
		return true
	default:
		return false
	}
}

// sessionOptional: item detail GET may proceed without a cookie; handler enforces public vs 401.
// Paths are NOT added to sessionExempt (L-462).
func sessionOptional(r *http.Request) bool {
	if r.Method != http.MethodGet {
		return false
	}
	path := r.URL.Path
	if strings.HasPrefix(path, "/api/items/by-number/") {
		rest := strings.TrimPrefix(path, "/api/items/by-number/")
		// bare by-number/{n}, or attachment list/content (ACL enforced in handler)
		if !strings.Contains(rest, "/") {
			return true
		}
		parts := strings.Split(rest, "/")
		if len(parts) == 2 && parts[1] == "attachments" {
			return true
		}
		if len(parts) == 4 && parts[1] == "attachments" && parts[3] == "content" {
			return true
		}
		return false
	}
	if strings.HasPrefix(path, "/api/items/") {
		rest := strings.TrimPrefix(path, "/api/items/")
		if rest == "" || strings.Contains(rest, "/") || rest == "order" || rest == "refined" {
			return false
		}
		// numeric id only
		for _, ch := range rest {
			if ch < '0' || ch > '9' {
				return false
			}
		}
		return true
	}
	if path == "/api/roadmap-embed" || path == "/api/roadmap-export" {
		return true
	}
	return false
}

// userFromBasicAuth accepts Authorization Basic when it matches a users row.
// Browsers (Sec-Fetch-Site) are included: mobile Safari resends nginx Basic on
// XHR; ignoring it forced a second login form that many clients never POST.
// Edge Basic that differs from the app password still fails verifyCredentials (L-1001).
// Failures are rate limited like POST /api/auth/login but on separate counters
// (h.basicAttempts) so resent edge Basic cannot lock the login form.
func (h handler) userFromBasicAuth(r *http.Request) (User, bool) {
	userName, pass, ok := r.BasicAuth()
	loginName := strings.TrimSpace(userName)
	if !ok || loginName == "" || pass == "" {
		return User{}, false
	}
	// Locked and rejected both fall back to anonymous (sessionOptional), never 429.
	user, result := h.verifyCredentials(r, h.basicAttempts, loginName, pass, "basic", time.Now().UTC())
	return user, result == credentialAccepted
}

// extractAPIKeyPlaintext returns the presented API key if any.
// X-Api-Key wins; otherwise Bearer with sbk_ prefix. Non-sbk Bearer is ignored.
func extractAPIKeyPlaintext(r *http.Request) (plaintext string, ok bool) {
	if raw := strings.TrimSpace(r.Header.Get("X-Api-Key")); raw != "" {
		return raw, true
	}
	auth := r.Header.Get("Authorization")
	const bearer = "Bearer "
	if len(auth) > len(bearer) && strings.EqualFold(auth[:len(bearer)], bearer) {
		token := strings.TrimSpace(auth[len(bearer):])
		if strings.HasPrefix(token, apiKeyPrefix) {
			return token, true
		}
	}
	return "", false
}

// userFromAPIKey accepts X-Api-Key or Bearer sbk_ keys.
// Failures are rate limited on h.apiKeyAttempts (separate from login/Basic).
// On required auth paths the caller turns reject into 401; sessionOptional continues anonymous.
// Does not update last_used_at; callers invoke recordAPIKeyUse after auth success.
func (h handler) userFromAPIKey(r *http.Request) (User, int64, bool) {
	plaintext, ok := extractAPIKeyPlaintext(r)
	if !ok {
		return User{}, 0, false
	}
	now := time.Now().UTC()
	ip := clientIP(r)
	prefix := plaintext
	if len(prefix) > apiKeyPrefixLen {
		prefix = plaintext[:apiKeyPrefixLen]
	}
	loginKey := strings.ToLower(prefix)
	if !h.apiKeyAttempts.Allow(loginKey, ip, now) {
		auditAuthLoginWarn("locked", "api_key", loginKey, ip)
		return User{}, 0, false
	}
	user, key, err := h.repo.UserByAPIKeyHash(r.Context(), hashAPIKeyPlaintext(plaintext))
	if err != nil || user.Disabled {
		h.apiKeyAttempts.RecordFailure(loginKey, ip, now)
		auditAuthLoginWarn("failure", "api_key", loginKey, ip)
		return User{}, 0, false
	}
	h.apiKeyAttempts.RecordSuccess(loginKey, ip)
	return user, key.ID, true
}

// recordAPIKeyUse updates last_used_at after successful API-key auth (best-effort).
func (h handler) recordAPIKeyUse(ctx context.Context, keyID int64, now time.Time) {
	_ = h.repo.TouchAPIKeyLastUsed(ctx, keyID, now)
}

func requireAdmin(w http.ResponseWriter, r *http.Request) (User, bool) {
	actor, ok := CurrentUser(r.Context())
	if !ok {
		reply(w, 401, map[string]string{"message": msgLoginRequired})
		return User{}, false
	}
	if actor.Role != RoleAdmin {
		reply(w, 403, map[string]string{"message": msgForbidden})
		return User{}, false
	}
	return actor, true
}

// requireCookieUser re-resolves the actor from sb_session only (COOKIE_ONLY).
// withSessionAuth also accepts Basic / API key, so handlers that must not accept
// those fall back here.
func (h handler) requireCookieUser(w http.ResponseWriter, r *http.Request) (User, bool) {
	c, err := r.Cookie(SessionCookieName)
	if err != nil || c.Value == "" {
		reply(w, 401, map[string]string{"message": msgLoginRequired})
		return User{}, false
	}
	actor, err := h.repo.UserBySessionID(r.Context(), c.Value, time.Now().UTC())
	if err != nil {
		reply(w, 401, map[string]string{"message": msgLoginRequired})
		return User{}, false
	}
	return actor, true
}

func (h handler) withSessionAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if sessionExempt(r) {
			next.ServeHTTP(w, r)
			return
		}
		c, err := r.Cookie(SessionCookieName)
		if err == nil && c.Value != "" {
			user, err := h.repo.UserBySessionID(r.Context(), c.Value, time.Now().UTC())
			if err == nil {
				next.ServeHTTP(w, r.WithContext(withUser(r.Context(), user)))
				return
			}
		}
		if user, keyID, ok := h.userFromAPIKey(r); ok {
			h.recordAPIKeyUse(r.Context(), keyID, time.Now().UTC())
			next.ServeHTTP(w, r.WithContext(withUser(r.Context(), user)))
			return
		}
		if user, ok := h.userFromBasicAuth(r); ok {
			next.ServeHTTP(w, r.WithContext(withUser(r.Context(), user)))
			return
		}
		if sessionOptional(r) {
			next.ServeHTTP(w, r)
			return
		}
		reply(w, 401, map[string]string{"message": msgLoginRequired})
	})
}

const (
	msgLoginRequired           = "ログインが必要です。"
	msgLoginFailed             = "ログインに失敗しました。"
	msgLoginRateLimited        = "試行回数が上限に達しました。しばらくしてから再度お試しください。"
	msgForbidden               = "権限がありません。"
	msgViewForbidden           = "閲覧権限がありません。"
	msgEditForbidden           = "編集権限がありません。"
	msgLastAdmin               = "最後の有効な管理者は無効化または降格できません。"
	msgSelfDisable             = "自分自身を無効化できません。"
	msgUserInvalid             = "入力内容を確認してください。"
	msgPasswordEqualsEdgeBasic = "入口の Basic 認証と同じパスワードは使えません。"
	msgCurrentPassword         = "現在のパスワードが正しくありません。"
	msgLoginTaken              = "そのログイン名は既に使われています。"
	msgACLInvalid              = "アクセス設定の内容を確認してください。"
)

func setSessionCookie(w http.ResponseWriter, r *http.Request, sessionID string, expires time.Time) {
	c := &http.Cookie{
		Name:     SessionCookieName,
		Value:    sessionID,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Expires:  expires,
	}
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		c.Secure = true
	}
	http.SetCookie(w, c)
}

func clearSessionCookie(w http.ResponseWriter, r *http.Request) {
	c := &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
		Expires:  time.Unix(0, 0).UTC(),
	}
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		c.Secure = true
	}
	http.SetCookie(w, c)
}
