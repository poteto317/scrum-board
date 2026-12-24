package kanban

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

const gitHubCallbackPath = "/api/auth/github/callback"

// gitHubOAuthClient talks to GitHub for the authorization-code flow with PKCE.
type gitHubOAuthClient struct {
	clientID, clientSecret, redirectURI, webBase, apiBase string
	http                                                  *http.Client
}

func newGitHubOAuthClient(clientID, clientSecret, publicOrigin string) gitHubOAuthClient {
	return gitHubOAuthClient{
		clientID: clientID, clientSecret: clientSecret,
		redirectURI: publicOrigin + gitHubCallbackPath,
		webBase:     "https://github.com", apiBase: "https://api.github.com",
		http: newOAuthHTTPClient(),
	}
}

func (c gitHubOAuthClient) authorizeURL(state, verifier string, selectAccount bool) string {
	q := url.Values{
		"client_id":             {c.clientID},
		"redirect_uri":          {c.redirectURI},
		"state":                 {state},
		"code_challenge":        {sha256Base64URL(verifier)},
		"code_challenge_method": {"S256"},
	}
	if selectAccount {
		q.Set("prompt", "select_account")
	}
	return c.webBase + "/login/oauth/authorize?" + q.Encode()
}

// subject returns the numeric GitHub user ID. The access token is used for this one lookup
// and then discarded.
func (c gitHubOAuthClient) subject(ctx context.Context, code, verifier string) (string, error) {
	form := url.Values{
		"client_id":     {c.clientID},
		"client_secret": {c.clientSecret},
		"code":          {code},
		"redirect_uri":  {c.redirectURI},
		"code_verifier": {verifier},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.webBase+"/login/oauth/access_token", strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var token struct {
		oauthErrorCode
		AccessToken string `json:"access_token"`
	}
	if err := doOAuthJSON(c.http, req, &token); err != nil {
		return "", fmt.Errorf("github token exchange: %w", err)
	}
	if token.AccessToken == "" {
		return "", fmt.Errorf("github token exchange: no access token%s", token.oauthErrorCode)
	}
	req, err = http.NewRequestWithContext(ctx, http.MethodGet, c.apiBase+"/user", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+token.AccessToken)
	var user struct {
		ID int64 `json:"id"`
	}
	if err := doOAuthJSON(c.http, req, &user); err != nil {
		return "", fmt.Errorf("github user lookup: %w", err)
	}
	if user.ID <= 0 {
		return "", errors.New("github user lookup: no user id")
	}
	return strconv.FormatInt(user.ID, 10), nil
}
