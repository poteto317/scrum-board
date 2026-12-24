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

// withUser makes u the caller of ctx, limited to the projects of u.
func withUser(ctx context.Context, u User) context.Context {
	return withProjectAccess(context.WithValue(ctx, currentUserKey, u), u.projects())
}

func sessionExempt(r *http.Request) bool {
	path := r.URL.Path
	switch {
	case r.Method == http.MethodGet && path == "/api/auth/google/challenge", r.Method == http.MethodPost && path == "/api/auth/google":
		return true
	case r.Method == http.MethodGet && (path == "/api/auth/github/start" || path == gitHubCallbackPath):
		return true
	case r.Method == http.MethodGet && (path == "/api/auth/apple/start" || path == appleCallbackPath):
		return true
	case r.Method == http.MethodGet && (path == "/api/auth/x/start" || path == xCallbackPath):
		return true
	case r.Method == http.MethodPost && path == "/api/auth/login":
		return true
	case r.Method == http.MethodPost && path == "/api/auth/signup":
		return true
	case r.Method == http.MethodPost && path == "/api/auth/trial":
		return true
	case r.Method == http.MethodPost && path == "/api/auth/firebase":
		return true
	case r.Method == http.MethodPost && path == "/api/auth/logout":
		return true
	case r.Method == http.MethodPost && path == "/api/trash/purge":
		return true
	case r.Method == http.MethodPost && path == "/api/sessions/purge":
		return true
	case r.Method == http.MethodPost && path == "/api/trials/purge":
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
// Failures are rate limited on h.apiKeyAttempts (separate from login).
// Rejection results in 401.
// Does not update last_used_at; callers invoke recordAPIKeyUse after auth success.
func (h handler) userFromAPIKey(r *http.Request) (User, APIKey, bool) {
	plaintext, ok := extractAPIKeyPlaintext(r)
	if !ok {
		return User{}, APIKey{}, false
	}
	now := h.now().UTC()
	ip := clientIP(r)
	prefix := plaintext
	if len(prefix) > apiKeyPrefixLen {
		prefix = plaintext[:apiKeyPrefixLen]
	}
	loginKey := strings.ToLower(prefix)
	if !h.apiKeyAttempts.Allow(loginKey, ip, now) {
		auditAuthLoginWarn("locked", "api_key", loginKey, ip)
		return User{}, APIKey{}, false
	}
	user, key, err := h.repo.UserByAPIKeyHash(r.Context(), hashAPIKeyPlaintext(plaintext))
	if err != nil || user.Disabled || key.ProjectID < 0 || (key.ProjectID != 0) != strings.HasPrefix(plaintext, projectAPIKeyPrefix) {
		h.apiKeyAttempts.RecordFailure(loginKey, ip, now)
		auditAuthLoginWarn("failure", "api_key", loginKey, ip)
		return User{}, APIKey{}, false
	}
	h.apiKeyAttempts.RecordSuccess(loginKey, ip)
	return user, key, true
}

// recordAPIKeyUse updates last_used_at after successful API-key auth (best-effort).
func (h handler) recordAPIKeyUse(ctx context.Context, keyID int64, now time.Time) {
	_ = h.repo.TouchAPIKeyLastUsed(ctx, keyID, now)
}

// requireUser returns the logged in user. It answers 401 itself.
func requireUser(w http.ResponseWriter, r *http.Request) (User, bool) {
	user, ok := CurrentUser(r.Context())
	if !ok {
		reply(w, 401, map[string]string{"message": msgLoginRequired})
		return User{}, false
	}
	return user, true
}

func requireAdmin(w http.ResponseWriter, r *http.Request) (User, bool) {
	actor, ok := requireUser(w, r)
	if !ok {
		return User{}, false
	}
	if actor.Role != RoleAdmin {
		reply(w, 403, map[string]string{"message": msgForbidden})
		return User{}, false
	}
	return actor, true
}

// requireCookieUser re-resolves the actor from sb_session only (COOKIE_ONLY).
// withSessionAuth also accepts API keys, so handlers that must not accept
// those fall back here.
func (h handler) requireCookieUser(w http.ResponseWriter, r *http.Request) (User, bool) {
	c, err := r.Cookie(SessionCookieName)
	if err != nil || c.Value == "" {
		reply(w, 401, map[string]string{"message": msgLoginRequired})
		return User{}, false
	}
	actor, err := h.repo.UserBySessionID(r.Context(), c.Value, h.now().UTC())
	if err != nil {
		reply(w, 401, map[string]string{"message": msgLoginRequired})
		return User{}, false
	}
	return actor, true
}

func (h handler) withSessionAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		plain, _ := extractAPIKeyPlaintext(r)
		limited := strings.HasPrefix(plain, projectAPIKeyPrefix)
		if sessionExempt(r) && (!limited || r.Method == http.MethodGet) {
			next.ServeHTTP(w, r)
			return
		}
		c, err := r.Cookie(SessionCookieName)
		if err == nil && c.Value != "" && !limited {
			user, err := h.repo.UserBySessionID(r.Context(), c.Value, h.now().UTC())
			if err == nil {
				if h.trialGate(w, r, user) {
					next.ServeHTTP(w, r.WithContext(withUser(r.Context(), user)))
				}
				return
			}
		}
		if user, key, ok := h.userFromAPIKey(r); ok {
			h.recordAPIKeyUse(r.Context(), key.ID, h.now().UTC())
			ctx := withUser(r.Context(), user)
			if key.ProjectID != 0 {
				ctx = context.WithValue(ctx, keyProject, key.ProjectID)
			}
			next.ServeHTTP(w, r.WithContext(ctx))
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
	msgPasswordEqualsEdgeBasic = "以前の共通パスワードは使えません。"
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
