package kanban

import (
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type gitHubAuth struct {
	clientID, clientSecret string
	// webBase and apiBase replace GitHub's origins in tests.
	webBase, apiBase string
	attempts         LoginAttemptLimiter
}

// WithGitHubLogin enables "log in with GitHub". It also needs WithPublicOrigin, for the callback URL.
func WithGitHubLogin(clientID, clientSecret string) Option {
	return func(h *handler) {
		h.github = gitHubAuth{
			clientID: strings.TrimSpace(clientID), clientSecret: strings.TrimSpace(clientSecret),
			attempts: NewMemoryLoginAttemptLimiter(),
		}
	}
}

func registerGitHubRoutes(mux routeRegistrar, h handler) {
	mux.HandleFunc("GET /api/auth/github/start", h.gitHubLoginStart)
	mux.HandleFunc("GET /api/auth/github/callback", h.gitHubCallback)
	mux.HandleFunc("GET /api/users/me/github", h.gitHubLinkStatus)
	mux.HandleFunc("POST /api/users/me/github/start", h.gitHubLinkStart)
}

func (h handler) gitHubConfigured() bool {
	return h.github.clientID != "" && h.github.clientSecret != "" && h.publicOrigin != ""
}

func (h handler) gitHubEnabled(w http.ResponseWriter) bool {
	if !h.gitHubConfigured() {
		reply(w, 503, map[string]string{"message": "GitHubログインは設定されていません。"})
		return false
	}
	return true
}

func (h handler) gitHubClient() gitHubOAuthClient {
	c := newGitHubOAuthClient(h.github.clientID, h.github.clientSecret, h.publicOrigin)
	if h.github.webBase != "" {
		c.webBase, c.apiBase = h.github.webBase, h.github.apiBase
	}
	return c
}

// redirectAfterGitHub sends the browser to a fixed path of this app.
func redirectAfterGitHub(w http.ResponseWriter, r *http.Request, location string) {
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, location, http.StatusFound)
}

func (h handler) gitHubLoginStart(w http.ResponseWriter, r *http.Request) {
	if !h.gitHubEnabled(w) {
		return
	}
	// A link left unfinished must not decide where a failed login returns to.
	clearGitHubLinkState(w, r)
	state, verifier := newGitHubState(w, r, "", r.URL.Query().Get("returnUrl"), h.now())
	redirectAfterGitHub(w, r, h.gitHubClient().authorizeURL(state, verifier, false))
}

func (h handler) gitHubLinkStart(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireCookieUser(w, r); !ok || !h.gitHubEnabled(w) {
		return
	}
	session, _ := r.Cookie(SessionCookieName)
	state, verifier := newGitHubState(w, r, session.Value, "", h.now())
	reply(w, 200, map[string]string{"url": h.gitHubClient().authorizeURL(state, verifier, true)})
}

func (h handler) gitHubLinkStatus(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.requireCookieUser(w, r)
	if !ok || !h.gitHubEnabled(w) {
		return
	}
	linked, err := h.repo.GitHubLinked(r.Context(), actor.ID)
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, map[string]bool{"linked": linked})
}

// gitHubCallback finishes a login or a link. It always answers with a redirect, and it
// can be requested by any page, so nothing is counted or called until the state matches.
func (h handler) gitHubCallback(w http.ResponseWriter, r *http.Request) {
	if !h.gitHubConfigured() {
		redirectAfterGitHub(w, r, "/login?github=failed")
		return
	}
	now := h.now().UTC()
	session := ""
	if c, err := r.Cookie(SessionCookieName); err == nil {
		session = c.Value
	}
	query := r.URL.Query()
	verifier, returnURL, link, ok := takeGitHubState(w, r, query.Get("state"), session, now)
	page := "/login"
	if link {
		page = "/settings"
	}
	// returnURL is empty for a link and for an unmatched state.
	finish := func(result string) {
		location := page + "?github=" + result
		if returnURL != "" {
			location += "&returnUrl=" + url.QueryEscape(returnURL)
		}
		redirectAfterGitHub(w, r, location)
	}
	if !ok {
		finish("failed")
		return
	}
	ip := clientIP(r)
	if !h.github.attempts.Allow("", ip, now) {
		auditAuthLoginWarn("locked", "github", "", ip)
		finish("limited")
		return
	}
	reject := func() {
		h.github.attempts.RecordFailure("", ip, now)
		auditAuthLoginWarn("failure", "github", "", ip)
		finish("failed")
	}
	code := query.Get("code")
	if code == "" || query.Has("error") {
		reject()
		return
	}
	githubID, err := h.gitHubClient().userID(r.Context(), code, verifier)
	if err != nil {
		slog.Warn("github oauth failed", "error", err)
		reject()
		return
	}
	if link {
		finish(h.linkGitHubAccount(r, session, githubID, now))
		return
	}
	user, err := h.repo.UserByGitHubID(r.Context(), githubID)
	if errors.Is(err, ErrNotFound) || (err == nil && user.Disabled) {
		reject()
		return
	}
	var sess Session
	if err == nil {
		sess, err = h.startSession(r, user, "github", now)
	}
	if err != nil {
		slog.Error("github login", "error", err)
		finish("failed")
		return
	}
	h.github.attempts.RecordSuccess("", ip)
	setSessionCookie(w, r, sess.ID, sess.ExpiresAt)
	redirectAfterGitHub(w, r, gitHubLoginLocation(returnURL))
}

// gitHubLoginLocation goes through the login page, which checks returnURL before using it.
func gitHubLoginLocation(returnURL string) string {
	if returnURL == "" {
		return "/login"
	}
	return "/login?returnUrl=" + url.QueryEscape(returnURL)
}

// linkGitHubAccount links the account to the session's user and returns the result to show.
func (h handler) linkGitHubAccount(r *http.Request, session string, githubID int64, now time.Time) string {
	actor, err := h.repo.UserBySessionID(r.Context(), session, now)
	if err != nil {
		return "failed"
	}
	err = h.repo.LinkGitHub(r.Context(), actor.ID, githubID)
	if errors.Is(err, ErrGitHubLinkConflict) {
		return "conflict"
	}
	if err != nil {
		slog.Error("github link", "error", err)
		return "failed"
	}
	h.github.attempts.RecordSuccess("", clientIP(r))
	securityAudit(slog.LevelInfo, "github.link", "success", "actor_user_id", actor.ID, "client_ip", clientIP(r))
	return "linked"
}
