package kanban

import (
	"context"
	"strconv"
	"strings"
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
	o := oauthLogin{h, h.gitHubProvider()}
	mux.HandleFunc("GET /api/auth/github/start", o.loginStart)
	mux.HandleFunc("GET /api/auth/github/callback", o.callback)
	mux.HandleFunc("GET /api/users/me/github", o.linkStatus)
	mux.HandleFunc("POST /api/users/me/github/start", o.linkStart)
}

func (h handler) gitHubConfigured() bool {
	return h.github.clientID != "" && h.github.clientSecret != "" && h.publicOrigin != ""
}

func (h handler) gitHubProvider() oauthProvider {
	p := oauthProvider{key: "github", name: "GitHub", accounts: gitHubAccounts{h.repo}, attempts: h.github.attempts}
	if h.gitHubConfigured() {
		c := newGitHubOAuthClient(h.github.clientID, h.github.clientSecret, h.publicOrigin)
		if h.github.webBase != "" {
			c.webBase, c.apiBase = h.github.webBase, h.github.apiBase
		}
		p.client = c
	}
	return p
}

// gitHubAccounts keeps GitHub's numeric user IDs in their own table.
type gitHubAccounts struct{ repo Repository }

func (a gitHubAccounts) linked(ctx context.Context, userID int64) (bool, error) {
	return a.repo.GitHubLinked(ctx, userID)
}

func (a gitHubAccounts) link(ctx context.Context, userID int64, subject string) error {
	id, err := strconv.ParseInt(subject, 10, 64)
	if err != nil {
		return ErrNotFound
	}
	return a.repo.LinkGitHub(ctx, userID, id)
}

func (a gitHubAccounts) user(ctx context.Context, subject string) (User, error) {
	id, err := strconv.ParseInt(subject, 10, 64)
	if err != nil {
		return User{}, ErrNotFound
	}
	return a.repo.UserByGitHubID(ctx, id)
}
