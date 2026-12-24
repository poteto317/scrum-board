package kanban

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"time"
)

const oauthResponseLimit = 64 << 10

// newOAuthHTTPClient does not follow redirects: none is expected, and credentials must never be resent.
func newOAuthHTTPClient() *http.Client {
	return &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
}

func sha256Base64URL(s string) string {
	sum := sha256.Sum256([]byte(s))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// oauthErrorCode is the error field of a provider's answer. Some providers send it with status 200.
type oauthErrorCode struct {
	Code string `json:"error"`
}

var oauthErrorCodePattern = regexp.MustCompile(`^[a-z_]{1,40}$`)

// String is safe to log: it is empty unless the value looks like an error code.
func (e oauthErrorCode) String() string {
	if !oauthErrorCodePattern.MatchString(e.Code) {
		return ""
	}
	return " (" + e.Code + ")"
}

// doOAuthJSON sends req and decodes the answer into out. Errors never quote the answer, except for its error code.
func doOAuthJSON(client *http.Client, req *http.Request, out any) error {
	req.Header.Set("Accept", "application/json")
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, oauthResponseLimit+1))
	if res.StatusCode != http.StatusOK {
		var failure oauthErrorCode
		_ = json.Unmarshal(body, &failure) // Without a readable code, the status is all there is.
		return fmt.Errorf("status %d%s", res.StatusCode, failure)
	}
	if err != nil {
		return err
	}
	if len(body) > oauthResponseLimit {
		return errors.New("response too large")
	}
	// The decode error is dropped: it can quote parts of the response.
	if json.Unmarshal(body, out) != nil {
		return errors.New("invalid response")
	}
	return nil
}
