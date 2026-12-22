package kanban

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	gitHubStateTTL    = 10 * time.Minute
	gitHubReturnLimit = 512
)

// gitHubStateCookie is Lax, not Strict: it must come back on the navigation from GitHub.
func gitHubStateCookie(r *http.Request, link bool) *http.Cookie {
	name := "sb_github_login"
	if link {
		name = "sb_github_link"
	}
	secure := r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
	if secure {
		name = "__Host-" + name
	}
	return &http.Cookie{Name: name, Path: "/", HttpOnly: true, Secure: secure, SameSite: http.SameSiteLaxMode}
}

// sentGitHubState is the state given to GitHub. A link flow binds it to the
// session that started it, so another session cannot finish the flow.
func sentGitHubState(state, session string) string {
	if session == "" {
		return state
	}
	sum := sha256.Sum256([]byte(state + "\x00" + session))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// newGitHubState starts a flow. An empty session starts a login, otherwise a link.
func newGitHubState(w http.ResponseWriter, r *http.Request, session, returnURL string, now time.Time) (sent, verifier string) {
	state := rand.Text()
	verifier = rand.Text() + rand.Text() // PKCE needs at least 43 characters.
	if len(returnURL) > gitHubReturnLimit {
		returnURL = ""
	}
	c := gitHubStateCookie(r, session != "")
	c.Value = strconv.FormatInt(now.Unix(), 10) + "." + state + "." + verifier + "." +
		base64.RawURLEncoding.EncodeToString([]byte(returnURL))
	c.MaxAge = int(gitHubStateTTL.Seconds())
	http.SetCookie(w, c)
	return sentGitHubState(state, session), verifier
}

// takeGitHubState finds the flow that state belongs to and consumes its cookie.
// Without a match, link reports whether a link flow was pending, to pick the page to return to.
// Cookies are left alone on a mismatch, so a forged callback cannot break a flow in progress.
func takeGitHubState(w http.ResponseWriter, r *http.Request, state, session string, now time.Time) (verifier, returnURL string, link, ok bool) {
	for _, link := range []bool{false, true} {
		if link && session == "" {
			break
		}
		c := gitHubStateCookie(r, link)
		sent, err := r.Cookie(c.Name)
		if err != nil {
			continue
		}
		parts := strings.Split(sent.Value, ".")
		if len(parts) != 4 {
			continue
		}
		issued, err := strconv.ParseInt(parts[0], 10, 64)
		if err != nil || issued > now.Unix() || issued <= now.Add(-gitHubStateTTL).Unix() {
			continue
		}
		bound := ""
		if link {
			bound = session
		}
		if subtle.ConstantTimeCompare([]byte(sentGitHubState(parts[1], bound)), []byte(state)) != 1 {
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
	_, err := r.Cookie(gitHubStateCookie(r, true).Name)
	return "", "", err == nil, false
}

func clearGitHubLinkState(w http.ResponseWriter, r *http.Request) {
	c := gitHubStateCookie(r, true)
	if _, err := r.Cookie(c.Name); err != nil {
		return
	}
	c.MaxAge = -1
	http.SetCookie(w, c)
}
