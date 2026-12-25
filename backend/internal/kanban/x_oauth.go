package kanban

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

const xCallbackPath = "/api/auth/x/callback"

// xUserIDPattern is the UserId pattern of X's OpenAPI document.
var xUserIDPattern = regexp.MustCompile(`^[0-9]{1,19}$`)

// xOAuthClient talks to X for the authorization-code flow with PKCE, as a confidential client.
type xOAuthClient struct {
	clientID, clientSecret, redirectURI, webBase, apiBase string
	http                                                  *http.Client
}

func newXOAuthClient(clientID, clientSecret, publicOrigin string) xOAuthClient {
	return xOAuthClient{
		clientID: clientID, clientSecret: clientSecret,
		redirectURI: publicOrigin + xCallbackPath,
		webBase:     "https://x.com", apiBase: "https://api.x.com",
		http: newOAuthHTTPClient(),
	}
}

// authorizeURL ignores selectAccount: X documents no way to ask for an account choice.
func (c xOAuthClient) authorizeURL(state, verifier string, _ bool) string {
	return c.webBase + "/i/oauth2/authorize?" + url.Values{
		"response_type": {"code"},
		"client_id":     {c.clientID},
		"redirect_uri":  {c.redirectURI},
		// Looking up the user needs both, though no post is read.
		"scope":                 {"tweet.read users.read"},
		"state":                 {state},
		"code_challenge":        {sha256Base64URL(verifier)},
		"code_challenge_method": {"S256"},
	}.Encode()
}

// subject returns the X user ID. The access token is used for this one lookup, which X charges for,
// and then discarded.
func (c xOAuthClient) subject(ctx context.Context, code, verifier string) (string, error) {
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {c.redirectURI},
		"code_verifier": {verifier},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.apiBase+"/2/oauth2/token", strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth(c.clientID, c.clientSecret)
	var token struct {
		oauthErrorCode
		AccessToken string `json:"access_token"`
	}
	if err := doOAuthJSON(c.http, req, &token); err != nil {
		return "", fmt.Errorf("x token exchange: %w", err)
	}
	if token.AccessToken == "" {
		return "", fmt.Errorf("x token exchange: no access token%s", token.oauthErrorCode)
	}
	req, err = http.NewRequestWithContext(ctx, http.MethodGet, c.apiBase+"/2/users/me", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+token.AccessToken)
	var user struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := doOAuthJSON(c.http, req, &user); err != nil {
		return "", fmt.Errorf("x user lookup: %w", err)
	}
	if !xUserIDPattern.MatchString(user.Data.ID) {
		return "", errors.New("x user lookup: no user id")
	}
	return user.Data.ID, nil
}
