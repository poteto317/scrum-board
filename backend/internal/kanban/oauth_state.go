package kanban

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	oauthStateTTL    = 10 * time.Minute
	oauthReturnLimit = 512
)

// oauthStateCookie is Lax, not Strict: it must come back on the navigation from the provider.
func oauthStateCookie(r *http.Request, provider string, link bool) *http.Cookie {
	name := "sb_" + provider + "_login"
	if link {
		name = "sb_" + provider + "_link"
	}
	secure := r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
	if secure {
		name = "__Host-" + name
	}
	return &http.Cookie{Name: name, Path: "/", HttpOnly: true, Secure: secure, SameSite: http.SameSiteLaxMode}
}

// sentOAuthState is the state given to the provider. A link flow binds it to the
// session that started it, so another session cannot finish the flow.
func sentOAuthState(state, session string) string {
	if session == "" {
		return state
	}
	return sha256Base64URL(state + "\x00" + session)
}

// newOAuthState starts a flow. An empty session starts a login, otherwise a link.
func newOAuthState(w http.ResponseWriter, r *http.Request, provider, session, returnURL string, now time.Time) (sent, verifier string) {
	state := rand.Text()
	verifier = rand.Text() + rand.Text() // PKCE needs at least 43 characters.
	if len(returnURL) > oauthReturnLimit {
		returnURL = ""
	}
	c := oauthStateCookie(r, provider, session != "")
	c.Value = strconv.FormatInt(now.Unix(), 10) + "." + state + "." + verifier + "." +
		base64.RawURLEncoding.EncodeToString([]byte(returnURL))
	c.MaxAge = int(oauthStateTTL.Seconds())
	http.SetCookie(w, c)
	return sentOAuthState(state, session), verifier
}

// takeOAuthState finds the provider's flow that state belongs to and consumes its cookie.
// Without a match, link reports whether a link flow was pending, to pick the page to return to.
// Cookies are left alone on a mismatch, so a forged callback cannot break a flow in progress.
func takeOAuthState(w http.ResponseWriter, r *http.Request, provider, state, session string, now time.Time) (verifier, returnURL string, link, ok bool) {
	for _, link := range []bool{false, true} {
		if link && session == "" {
			break
		}
		c := oauthStateCookie(r, provider, link)
		sent, err := r.Cookie(c.Name)
		if err != nil {
			continue
		}
		parts := strings.Split(sent.Value, ".")
		if len(parts) != 4 {
			continue
		}
		issued, err := strconv.ParseInt(parts[0], 10, 64)
		if err != nil || issued > now.Unix() || issued <= now.Add(-oauthStateTTL).Unix() {
			continue
		}
		bound := ""
		if link {
			bound = session
		}
		if subtle.ConstantTimeCompare([]byte(sentOAuthState(parts[1], bound)), []byte(state)) != 1 {
			continue
		}
		returned, err := base64.RawURLEncoding.DecodeString(parts[3])
		if err != nil {
			continue
		}
		c.MaxAge = -1
		http.SetCookie(w, c)
		return parts[2], string(returned), link, true
	}
	_, err := r.Cookie(oauthStateCookie(r, provider, true).Name)
	return "", "", err == nil, false
}

func clearOAuthLinkState(w http.ResponseWriter, r *http.Request, provider string) {
	c := oauthStateCookie(r, provider, true)
	if _, err := r.Cookie(c.Name); err != nil {
		return
	}
	c.MaxAge = -1
	http.SetCookie(w, c)
}
