package kanban

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	gitHubCallbackPath  = "/api/auth/github/callback"
	gitHubResponseLimit = 64 << 10
)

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
		// A redirect from GitHub's API is not expected; never resend credentials.
		http: &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}},
	}
}

func (c gitHubOAuthClient) authorizeURL(state, verifier string, selectAccount bool) string {
	sum := sha256.Sum256([]byte(verifier))
	q := url.Values{
		"client_id":             {c.clientID},
		"redirect_uri":          {c.redirectURI},
		"state":                 {state},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(sum[:])},
		"code_challenge_method": {"S256"},
	}
	if selectAccount {
		q.Set("prompt", "select_account")
	}
	return c.webBase + "/login/oauth/authorize?" + q.Encode()
}

// userID exchanges code and returns the numeric GitHub user ID. The access token
// is used for this one lookup and then discarded.
func (c gitHubOAuthClient) userID(ctx context.Context, code, verifier string) (int64, error) {
	form := url.Values{
		"client_id":     {c.clientID},
		"client_secret": {c.clientSecret},
		"code":          {code},
		"redirect_uri":  {c.redirectURI},
		"code_verifier": {verifier},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.webBase+"/login/oauth/access_token", strings.NewReader(form.Encode()))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var token struct {
		AccessToken string `json:"access_token"`
	}
	if err := c.doJSON(req, &token); err != nil {
		return 0, fmt.Errorf("github token exchange: %w", err)
	}
	if token.AccessToken == "" {
		return 0, errors.New("github token exchange: no access token")
	}
	req, err = http.NewRequestWithContext(ctx, http.MethodGet, c.apiBase+"/user", nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "Bearer "+token.AccessToken)
	var user struct {
		ID int64 `json:"id"`
	}
	if err := c.doJSON(req, &user); err != nil {
		return 0, fmt.Errorf("github user lookup: %w", err)
	}
	if user.ID <= 0 {
		return 0, errors.New("github user lookup: no user id")
	}
	return user.ID, nil
}

func (c gitHubOAuthClient) doJSON(req *http.Request, out any) error {
	req.Header.Set("Accept", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("status %d", res.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, gitHubResponseLimit+1))
	if err != nil {
		return err
	}
	if len(body) > gitHubResponseLimit {
		return errors.New("response too large")
	}
	// The decode error is dropped: it can quote parts of the response.
	if json.Unmarshal(body, out) != nil {
		return errors.New("invalid response")
	}
	return nil
}
