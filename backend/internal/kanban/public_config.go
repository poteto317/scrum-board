package kanban

import (
	"net/http"
	"strings"
)

// FirebasePublicConfig is the client-safe Firebase block for GET /api/public-config.
type FirebasePublicConfig struct {
	APIKey     string `json:"apiKey"`
	AuthDomain string `json:"authDomain"`
	ProjectID  string `json:"projectId"`
}

// NormalizePublicOrigin trims space and any trailing slashes. Empty input stays empty.
func NormalizePublicOrigin(raw string) string {
	return strings.TrimRight(strings.TrimSpace(raw), "/")
}

func (h handler) publicConfig(w http.ResponseWriter, _ *http.Request) {
	out := map[string]any{"publicOrigin": h.publicOrigin}
	if h.google.clientID != "" {
		out["googleClientId"] = h.google.clientID
	}
	if h.gitHubConfigured() {
		out["githubLogin"] = true
	}
	if h.appleConfigured() {
		out["appleLogin"] = true
	}
	if h.xConfigured() {
		out["xLogin"] = true
	}
	if h.signUpConfig.Enabled {
		out["signup"] = true
	}
	if h.trialConfig.Enabled {
		out["trial"] = true
	}
	if h.firebasePublic != nil {
		out["firebase"] = h.firebasePublic
	}
	reply(w, 200, out)
}
