package kanban

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type googleAuth struct {
	clientID string
	verify   func(context.Context, string, string, string, time.Time) (string, error)
	attempts LoginAttemptLimiter
}

func WithGoogleClientID(id string) Option {
	return func(h *handler) {
		h.google = googleAuth{strings.TrimSpace(id), verifyGoogleToken, NewMemoryLoginAttemptLimiter()}
	}
}

func registerGoogleRoutes(mux routeRegistrar, h handler) {
	mux.HandleFunc("GET /api/auth/google/challenge", h.googleLoginChallenge)
	mux.HandleFunc("POST /api/auth/google", h.googleLogin)
	mux.HandleFunc("GET /api/users/me/google", h.googleLinkStatus)
	mux.HandleFunc("POST /api/users/me/google", h.googleLink)
}

func (h handler) googleEnabled(w http.ResponseWriter) bool {
	if h.google.clientID == "" {
		reply(w, 503, map[string]string{"message": "Googleログインは設定されていません。"})
		return false
	}
	return true
}

func (h handler) googleLoginChallenge(w http.ResponseWriter, r *http.Request) {
	if h.googleEnabled(w) {
		reply(w, 200, map[string]string{"nonce": newGoogleChallenge(w, r, "", h.now())})
	}
}

func (h handler) googleLinkStatus(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.requireCookieUser(w, r)
	if !ok || !h.googleEnabled(w) {
		return
	}
	linked, err := h.repo.GoogleLinked(r.Context(), actor.ID)
	if err != nil {
		fail(w, err)
		return
	}
	out := map[string]any{"linked": linked}
	if !linked {
		session, _ := r.Cookie(SessionCookieName)
		out["nonce"] = newGoogleChallenge(w, r, session.Value, h.now())
	}
	reply(w, 200, out)
}

func (h handler) googleLogin(w http.ResponseWriter, r *http.Request) {
	if !h.googleEnabled(w) {
		return
	}
	now := h.now().UTC()
	sub, ok := h.googleSubject(w, r, "", now)
	if !ok {
		return
	}
	user, err := h.repo.UserByGoogleSubject(r.Context(), sub)
	if err != nil && !errors.Is(err, ErrNotFound) {
		fail(w, err)
		return
	}
	if err != nil || user.Disabled {
		h.rejectGoogle(w, r, false, now)
		return
	}
	h.google.attempts.RecordSuccess("", clientIP(r))
	h.issueSessionAndReply(w, r, user, "google", now, http.StatusOK)
}

func (h handler) googleLink(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.requireCookieUser(w, r)
	if !ok || !h.googleEnabled(w) {
		return
	}
	session, _ := r.Cookie(SessionCookieName)
	sub, ok := h.googleSubject(w, r, session.Value, h.now().UTC())
	if !ok {
		return
	}
	err := h.repo.LinkGoogle(r.Context(), actor.ID, sub)
	if errors.Is(err, ErrGoogleLinkConflict) {
		reply(w, 409, map[string]string{"message": "すでに連携済みです。連携状態を確認してください。"})
		return
	}
	if err != nil {
		fail(w, err)
		return
	}
	h.google.attempts.RecordSuccess("", clientIP(r))
	securityAudit(slog.LevelInfo, "google.link", "success", "actor_user_id", actor.ID, "client_ip", clientIP(r))
	reply(w, 200, map[string]bool{"linked": true})
}

func (h handler) rejectGoogle(w http.ResponseWriter, r *http.Request, link bool, now time.Time) {
	ip := clientIP(r)
	h.google.attempts.RecordFailure("", ip, now)
	auditAuthLoginWarn("failure", "google", "", ip)
	if link {
		reply(w, 400, map[string]string{"message": "Googleアカウントを確認できませんでした。もう一度お試しください。"})
		return
	}
	reply(w, 401, map[string]string{"message": msgLoginFailed})
}

func (h handler) googleSubject(w http.ResponseWriter, r *http.Request, session string, now time.Time) (string, bool) {
	if !h.google.attempts.Allow("", clientIP(r), now) {
		auditAuthLoginWarn("locked", "google", "", clientIP(r))
		reply(w, 429, map[string]string{"message": msgLoginRateLimited})
		return "", false
	}
	var in struct {
		IDToken string `json:"idToken"`
	}
	if !decodeWithLimit(w, r, &in, 16384) {
		return "", false
	}
	nonce := takeGoogleChallenge(w, r, session, now)
	if nonce != "" && in.IDToken != "" {
		if sub, err := h.google.verify(r.Context(), in.IDToken, h.google.clientID, nonce, now); err == nil && sub != "" {
			return sub, true
		}
	}
	h.rejectGoogle(w, r, session != "", now)
	return "", false
}

const googleChallengeTTL = 5 * time.Minute

func googleCookie(r *http.Request, session string) *http.Cookie {
	name := "sb_google_login"
	if session != "" {
		name = "sb_google_link"
	}
	secure := r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
	if secure {
		name = "__Host-" + name
	}
	return &http.Cookie{Name: name, Path: "/", HttpOnly: true, Secure: secure, SameSite: http.SameSiteStrictMode}
}

// The Google ID token covers the nonce, including the challenge creation
// time and the initiating session. Neither cookie value goes to Google.
func googleNonce(value, session string) string {
	sum := sha256.Sum256([]byte(value + "\x00" + session))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func newGoogleChallenge(w http.ResponseWriter, r *http.Request, session string, now time.Time) string {
	c := googleCookie(r, session)
	c.Value = strconv.FormatInt(now.Unix(), 10) + "." + rand.Text()
	c.MaxAge = int(googleChallengeTTL.Seconds())
	http.SetCookie(w, c)
	return googleNonce(c.Value, session)
}

func takeGoogleChallenge(w http.ResponseWriter, r *http.Request, session string, now time.Time) string {
	c := googleCookie(r, session)
	sent, err := r.Cookie(c.Name)
	if err != nil {
		return ""
	}
	c.MaxAge = -1
	http.SetCookie(w, c)
	stamp, secret, ok := strings.Cut(sent.Value, ".")
	issued, err := strconv.ParseInt(stamp, 10, 64)
	if !ok || len(secret) < 20 || err != nil || issued > now.Unix() || issued <= now.Add(-googleChallengeTTL).Unix() {
		return ""
	}
	return googleNonce(sent.Value, session)
}
