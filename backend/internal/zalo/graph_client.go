// Package zalo talks to the Zalo Graph API to prove who a Mini App user is.
// Assumption pending Zalo API verification with cmd/zaloprobe: GET {base}/v2.0/me?fields=id with headers
// access_token + appsecret_proof = hex(HMAC-SHA256(app_secret, access_token)); errors come back
// as HTTP 200 with a non-zero "error" field. The access token and secret never appear in a URL,
// a log line or an error; Graph's own message text is never echoed.
package zalo

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
)

const (
	mePath       = "/v2.0/me?fields=id"
	maxGraphBody = 64 << 10
)

var (
	ErrZaloTokenInvalid = errors.New("zalo: access token rejected")
	ErrZaloUnavailable  = errors.New("zalo: graph unavailable")
	errClientConfig     = errors.New("zalo: invalid graph client config")
	zaloIDPattern       = regexp.MustCompile(`^[0-9]{1,64}$`)
)

// GraphClient is safe for concurrent use.
type GraphClient struct {
	hc        *http.Client
	baseURL   string
	appSecret []byte
}

// NewGraphClient needs an http(s) base URL without path/query/userinfo, a non-empty secret and
// an http.Client with a timeout. Redirects are never followed: the custom access_token header
// would be re-sent to the redirect target.
func NewGraphClient(baseURL string, appSecret []byte, hc *http.Client) (*GraphClient, error) {
	u, err := url.Parse(baseURL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" ||
		(u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.User != nil {
		return nil, fmt.Errorf("%w: base url", errClientConfig)
	}
	if len(appSecret) == 0 || hc == nil || hc.Timeout <= 0 {
		return nil, fmt.Errorf("%w: secret and client timeout required", errClientConfig)
	}
	noRedirect := *hc
	noRedirect.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &GraphClient{hc: &noRedirect, baseURL: u.Scheme + "://" + u.Host, appSecret: appSecret}, nil
}

// AppSecretProof = hex(HMAC-SHA256(appSecret, accessToken)).
func AppSecretProof(appSecret []byte, accessToken string) string {
	mac := hmac.New(sha256.New, appSecret)
	mac.Write([]byte(accessToken))
	return hex.EncodeToString(mac.Sum(nil))
}

// ProbeResult is the shape of a Graph answer with no identifying content (cmd/zaloprobe).
type ProbeResult struct {
	HTTPStatus int
	ErrorCode  *int64
	HasID      bool
	IDLen      int
	id         string
}

type meBody struct {
	ID    *string `json:"id"`
	Error *int64  `json:"error"`
}

// Probe calls `me` once. err != nil only when no parsable answer arrived (ErrZaloUnavailable).
func (c *GraphClient) Probe(ctx context.Context, accessToken string) (ProbeResult, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+mePath, nil)
	if err != nil {
		return ProbeResult{}, fmt.Errorf("%w: build request", ErrZaloUnavailable)
	}
	req.Header.Set("access_token", accessToken)
	req.Header.Set("appsecret_proof", AppSecretProof(c.appSecret, accessToken))
	resp, err := c.hc.Do(req)
	if err != nil {
		// *url.Error carries only method + URL (no header values): safe to wrap.
		return ProbeResult{}, errors.Join(ErrZaloUnavailable, err)
	}
	raw, readErr := io.ReadAll(io.LimitReader(resp.Body, maxGraphBody+1))
	if closeErr := resp.Body.Close(); closeErr != nil {
		readErr = errors.Join(readErr, closeErr)
	}
	res := ProbeResult{HTTPStatus: resp.StatusCode}
	if readErr != nil {
		return res, errors.Join(ErrZaloUnavailable, readErr)
	}
	if len(raw) > maxGraphBody {
		return res, fmt.Errorf("%w: body too large", ErrZaloUnavailable)
	}
	var body meBody
	if resp.StatusCode == http.StatusOK {
		if err := json.Unmarshal(raw, &body); err != nil {
			return res, fmt.Errorf("%w: body not json", ErrZaloUnavailable)
		}
	}
	res.ErrorCode = body.Error
	if body.ID != nil {
		res.HasID, res.IDLen, res.id = true, len(*body.ID), *body.ID
	}
	return res, nil
}

// Me returns the Zalo user id the token belongs to. Rejected token (HTTP 4xx or Graph error
// code) -> ErrZaloTokenInvalid; anything else unexpected -> ErrZaloUnavailable.
func (c *GraphClient) Me(ctx context.Context, accessToken string) (string, error) {
	res, err := c.Probe(ctx, accessToken)
	switch {
	case err != nil:
		return "", err
	case res.HTTPStatus >= 400 && res.HTTPStatus < 500:
		return "", ErrZaloTokenInvalid
	case res.HTTPStatus != http.StatusOK:
		return "", fmt.Errorf("%w: http %d", ErrZaloUnavailable, res.HTTPStatus)
	case res.ErrorCode != nil && *res.ErrorCode != 0:
		return "", ErrZaloTokenInvalid
	case !zaloIDPattern.MatchString(res.id):
		return "", fmt.Errorf("%w: unexpected id", ErrZaloUnavailable)
	}
	return res.id, nil
}
