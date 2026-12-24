package kanban

type appleAuth struct {
	config AppleLoginConfig
	// base replaces Apple's origin in tests.
	base     string
	attempts LoginAttemptLimiter
}

// WithAppleLogin enables "Sign in with Apple". It also needs WithPublicOrigin, for the callback URL.
func WithAppleLogin(config AppleLoginConfig) Option {
	return func(h *handler) {
		h.apple = appleAuth{config: config, attempts: NewMemoryLoginAttemptLimiter()}
	}
}

func registerAppleRoutes(mux routeRegistrar, h handler) {
	o := oauthLogin{h, h.appleProvider()}
	mux.HandleFunc("GET /api/auth/apple/start", o.loginStart)
	mux.HandleFunc("GET /api/auth/apple/callback", o.callback)
	mux.HandleFunc("GET /api/users/me/apple", o.linkStatus)
	mux.HandleFunc("POST /api/users/me/apple/start", o.linkStart)
}

func (h handler) appleConfigured() bool { return h.apple.config.key != nil && h.publicOrigin != "" }

func (h handler) appleProvider() oauthProvider {
	p := oauthProvider{key: "apple", name: "Apple", accounts: storedOAuthAccounts{h.repo, "apple"}, attempts: h.apple.attempts}
	if h.appleConfigured() {
		c := newAppleOAuthClient(h.apple.config, h.publicOrigin, h.now)
		if h.apple.base != "" {
			c.base = h.apple.base
		}
		p.client = c
	}
	return p
}
