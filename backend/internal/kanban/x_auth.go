package kanban

import "strings"

type xAuth struct {
	clientID, clientSecret string
	// webBase and apiBase replace X's origins in tests.
	webBase, apiBase string
	attempts         LoginAttemptLimiter
}

// WithXLogin enables "log in with X". It also needs WithPublicOrigin, for the callback URL.
func WithXLogin(clientID, clientSecret string) Option {
	return func(h *handler) {
		h.x = xAuth{
			clientID: strings.TrimSpace(clientID), clientSecret: strings.TrimSpace(clientSecret),
			attempts: NewMemoryLoginAttemptLimiter(),
		}
	}
}

func registerXRoutes(mux routeRegistrar, h handler) {
	o := oauthLogin{h, h.xProvider()}
	mux.HandleFunc("GET /api/auth/x/start", o.loginStart)
	mux.HandleFunc("GET /api/auth/x/callback", o.callback)
	mux.HandleFunc("GET /api/users/me/x", o.linkStatus)
	mux.HandleFunc("POST /api/users/me/x/start", o.linkStart)
}

func (h handler) xConfigured() bool {
	return h.x.clientID != "" && h.x.clientSecret != "" && h.publicOrigin != ""
}

func (h handler) xProvider() oauthProvider {
	p := oauthProvider{key: "x", name: "X", accounts: storedOAuthAccounts{h.repo, "x"}, attempts: h.x.attempts}
	if h.xConfigured() {
		c := newXOAuthClient(h.x.clientID, h.x.clientSecret, h.publicOrigin)
		if h.x.webBase != "" {
			c.webBase, c.apiBase = h.x.webBase, h.x.apiBase
		}
		p.client = c
	}
	return p
}
