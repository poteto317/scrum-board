package kanban

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"time"
)

// errOAuthLinkConflict: the user or the outside account is linked already.
var errOAuthLinkConflict = errors.New("OAuth account link conflict")

// oauthClient talks to one provider for the authorization-code flow.
type oauthClient interface {
	authorizeURL(state, verifier string, selectAccount bool) string
	// subject exchanges code and returns the provider's stable ID of the person. Nothing it receives is kept.
	subject(ctx context.Context, code, verifier string) (string, error)
}

// oauthAccounts stores which outside account belongs to which user.
type oauthAccounts interface {
	linked(ctx context.Context, userID int64) (bool, error)
	link(ctx context.Context, userID int64, subject string) error
	user(ctx context.Context, subject string) (User, error)
}

type oauthProvider struct {
	key      string      // in paths, cookies, the result parameter and the audit log
	name     string      // in messages
	client   oauthClient // nil while the provider is not configured
	accounts oauthAccounts
	attempts LoginAttemptLimiter
}

// oauthLogin handles login and account linking with one provider.
type oauthLogin struct {
	handler
	provider oauthProvider
}

func (o oauthLogin) enabled(w http.ResponseWriter) bool {
	if o.provider.client == nil {
		reply(w, 503, map[string]string{"message": o.provider.name + "ログインは設定されていません。"})
		return false
	}
	return true
}

// redirectOAuth sends the browser to the provider or to a fixed path of this app.
func redirectOAuth(w http.ResponseWriter, r *http.Request, location string) {
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, location, http.StatusFound)
}

func (o oauthLogin) loginStart(w http.ResponseWriter, r *http.Request) {
	if !o.enabled(w) {
		return
	}
	// A link left unfinished must not decide where a failed login returns to.
	clearOAuthLinkState(w, r, o.provider.key)
	state, verifier := newOAuthState(w, r, o.provider.key, "", r.URL.Query().Get("returnUrl"), o.now())
	redirectOAuth(w, r, o.provider.client.authorizeURL(state, verifier, false))
}

func (o oauthLogin) linkStart(w http.ResponseWriter, r *http.Request) {
	if _, ok := o.requireCookieUser(w, r); !ok || !o.enabled(w) {
		return
	}
	session, _ := r.Cookie(SessionCookieName)
	state, verifier := newOAuthState(w, r, o.provider.key, session.Value, "", o.now())
	reply(w, 200, map[string]string{"url": o.provider.client.authorizeURL(state, verifier, true)})
}

func (o oauthLogin) linkStatus(w http.ResponseWriter, r *http.Request) {
	actor, ok := o.requireCookieUser(w, r)
	if !ok || !o.enabled(w) {
		return
	}
	linked, err := o.provider.accounts.linked(r.Context(), actor.ID)
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, map[string]bool{"linked": linked})
}

// callback finishes a login or a link. It always answers with a redirect, and it
// can be requested by any page, so nothing is counted or called until the state matches.
func (o oauthLogin) callback(w http.ResponseWriter, r *http.Request) {
	p := o.provider
	if p.client == nil {
		redirectOAuth(w, r, "/login?"+p.key+"=failed")
		return
	}
	now := o.now().UTC()
	session := ""
	if c, err := r.Cookie(SessionCookieName); err == nil {
		session = c.Value
	}
	query := r.URL.Query()
	verifier, returnURL, link, ok := takeOAuthState(w, r, p.key, query.Get("state"), session, now)
	page := "/login"
	if link {
		page = "/settings"
	}
	// returnURL is empty for a link and for an unmatched state.
	finish := func(result string) {
		location := page + "?" + p.key + "=" + result
		if returnURL != "" {
			location += "&returnUrl=" + url.QueryEscape(returnURL)
		}
		redirectOAuth(w, r, location)
	}
	if !ok {
		finish("failed")
		return
	}
	ip := clientIP(r)
	if !p.attempts.Allow("", ip, now) {
		auditAuthLoginWarn("locked", p.key, "", ip)
		finish("limited")
		return
	}
	reject := func() {
		p.attempts.RecordFailure("", ip, now)
		auditAuthLoginWarn("failure", p.key, "", ip)
		finish("failed")
	}
	code := query.Get("code")
	if code == "" || query.Has("error") {
		reject()
		return
	}
	if link {
		// Anyone can make up a session and its state cookie, so check it before calling the provider:
		// X charges for each lookup. linkAccount checks again, as the session can end meanwhile.
		if _, err := o.linkActor(r, session, now); err != nil {
			finish("failed")
			return
		}
	}
	subject, err := p.client.subject(r.Context(), code, verifier)
	if err != nil {
		slog.Warn(p.key+" oauth failed", "error", err)
		reject()
		return
	}
	if link {
		finish(o.linkAccount(r, session, subject, now))
		return
	}
	user, err := p.accounts.user(r.Context(), subject)
	if errors.Is(err, ErrNotFound) || (err == nil && user.Disabled) {
		reject()
		return
	}
	var sess Session
	if err == nil {
		sess, err = o.startSession(r, user, p.key, now)
	}
	if err != nil {
		slog.Error(p.key+" login", "error", err)
		finish("failed")
		return
	}
	p.attempts.RecordSuccess("", ip)
	setSessionCookie(w, r, sess.ID, sess.ExpiresAt)
	redirectOAuth(w, r, loginLocation(returnURL))
}

// loginLocation goes through the login page, which checks returnURL before using it.
func loginLocation(returnURL string) string {
	if returnURL == "" {
		return "/login"
	}
	return "/login?returnUrl=" + url.QueryEscape(returnURL)
}

// linkActor is who the session belongs to. A trial may link nothing: the callback does not go through
// trialGate, which refuses the start of a link.
func (o oauthLogin) linkActor(r *http.Request, session string, now time.Time) (User, error) {
	actor, err := o.repo.UserBySessionID(r.Context(), session, now)
	if err == nil && actor.Trial != nil {
		return User{}, ErrUnauthorized
	}
	return actor, err
}

// linkAccount links the outside account to the session's user and returns the result to show.
func (o oauthLogin) linkAccount(r *http.Request, session, subject string, now time.Time) string {
	p := o.provider
	actor, err := o.linkActor(r, session, now)
	if err != nil {
		return "failed"
	}
	err = p.accounts.link(r.Context(), actor.ID, subject)
	if errors.Is(err, errOAuthLinkConflict) {
		return "conflict"
	}
	if err != nil {
		slog.Error(p.key+" link", "error", err)
		return "failed"
	}
	p.attempts.RecordSuccess("", clientIP(r))
	securityAudit(slog.LevelInfo, p.key+".link", "success", "actor_user_id", actor.ID, "client_ip", clientIP(r))
	return "linked"
}
