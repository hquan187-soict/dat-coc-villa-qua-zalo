// OAuth code exchange for the Host admin web login. The request shape matches the published
// Zalo SDKs: POST {base}/v4/access_token, secret in the `secret_key` header, form
// grant_type=authorization_code with app_id + code + code_verifier, and NO redirect_uri (it is
// only part of the /v4/permission authorize URL). Assumption pending verification with a real Zalo
// login. The secret and the access token never reach a log or error.
package zalo

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

const oauthTokenPath = "/v4/access_token"

// OAuthClient exchanges an authorization code for a Zalo access token.
type OAuthClient struct {
	hc        *http.Client
	baseURL   string
	appID     string
	appSecret []byte
}

func NewOAuthClient(baseURL, appID string, appSecret []byte, hc *http.Client) (*OAuthClient, error) {
	u, err := url.Parse(baseURL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" ||
		(u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.User != nil {
		return nil, fmt.Errorf("%w: oauth base url", errClientConfig)
	}
	if appID == "" || len(appSecret) == 0 || hc == nil || hc.Timeout <= 0 {
		return nil, fmt.Errorf("%w: appID, secret and client timeout required", errClientConfig)
	}
	noRedirect := *hc
	noRedirect.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &OAuthClient{hc: &noRedirect, baseURL: u.Scheme + "://" + u.Host, appID: appID, appSecret: appSecret}, nil
}

// Error is kept raw: graph /me answers with a NUMBER (verified), but the v4 token endpoint
// is only documented second-hand and OAuth2 servers commonly answer with a string code such as
// "invalid_grant". Decoding into a fixed type would fail on the other shape and report a bad code
// as "Zalo unavailable", which is the wrong thing to retry and the wrong thing to tell the Host.
type oauthTokenBody struct {
	AccessToken string          `json:"access_token"`
	Error       json.RawMessage `json:"error"`
}

// hasZaloError reports a set, non-zero error field, accepting either JSON shape. An absent, null,
// 0 or empty value is "no error"; anything it cannot read is treated AS an error (fail closed).
func hasZaloError(raw json.RawMessage) bool {
	t := strings.TrimSpace(string(raw))
	if t == "" || t == "null" {
		return false
	}
	if t == "0" {
		return false
	}
	var num json.Number
	if json.Unmarshal(raw, &num) == nil {
		f, err := num.Float64()
		return err != nil || f != 0
	}
	var str string
	if json.Unmarshal(raw, &str) == nil {
		trimmed := strings.TrimSpace(str)
		return trimmed != "" && trimmed != "0"
	}
	return true
}

func (c *OAuthClient) ExchangeCode(ctx context.Context, code, verifier string) (string, error) {
	form := url.Values{
		"app_id":        {c.appID},
		"code":          {code},
		"code_verifier": {verifier},
		"grant_type":    {"authorization_code"},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+oauthTokenPath, strings.NewReader(form.Encode()))
	if err != nil {
		return "", fmt.Errorf("%w: build request", ErrZaloUnavailable)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("secret_key", string(c.appSecret))
	resp, err := c.hc.Do(req)
	if err != nil {
		return "", errors.Join(ErrZaloUnavailable, err)
	}
	raw, readErr := io.ReadAll(io.LimitReader(resp.Body, maxGraphBody+1))
	if closeErr := resp.Body.Close(); closeErr != nil {
		readErr = errors.Join(readErr, closeErr)
	}
	if readErr != nil || len(raw) > maxGraphBody {
		return "", fmt.Errorf("%w: body", ErrZaloUnavailable)
	}
	if resp.StatusCode >= 400 && resp.StatusCode < 500 {
		return "", ErrZaloTokenInvalid
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%w: http %d", ErrZaloUnavailable, resp.StatusCode)
	}
	var body oauthTokenBody
	if err := json.Unmarshal(raw, &body); err != nil {
		return "", fmt.Errorf("%w: body not json", ErrZaloUnavailable)
	}
	if hasZaloError(body.Error) {
		return "", ErrZaloTokenInvalid
	}
	if body.AccessToken == "" {
		return "", fmt.Errorf("%w: no access token", ErrZaloUnavailable)
	}
	return body.AccessToken, nil
}
