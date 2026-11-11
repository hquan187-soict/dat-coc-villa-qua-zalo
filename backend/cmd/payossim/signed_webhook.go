package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/payment"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/vntime"
)

// payOSTimeLayout: data.transactionDateTime is Vietnam local time with no zone.
const payOSTimeLayout = "2006-01-02 15:04:05"

const (
	maxKeyInput   = 512
	maxAnswerSize = 512
)

var (
	vietnamTime        = vntime.Location
	checksumKeyPattern = regexp.MustCompile(`^[A-Za-z0-9+/=_-]{32,128}$`)
)

// transfer is one simulated bank transfer into the Host's account.
type transfer struct {
	Amount      int64
	Description string
	Account     string
	Reference   string
	At          time.Time
	OrderCode   int64
}

// payOSData mirrors the `data` object PayOS signs (payment/payos_webhook_verifier.go).
type payOSData struct {
	OrderCode           int64  `json:"orderCode"`
	Amount              int64  `json:"amount"`
	Description         string `json:"description"`
	AccountNumber       string `json:"accountNumber"`
	Reference           string `json:"reference"`
	TransactionDateTime string `json:"transactionDateTime"`
	Currency            string `json:"currency"`
	Code                string `json:"code"`
	Desc                string `json:"desc"`
}

type payOSEnvelope struct {
	Code      string          `json:"code"`
	Desc      string          `json:"desc"`
	Success   bool            `json:"success"`
	Data      json.RawMessage `json:"data"`
	Signature string          `json:"signature"`
}

// signedBody builds the webhook body and signs `data` with the API's own signing function.
func signedBody(checksumKey []byte, tr transfer) ([]byte, error) {
	data, err := json.Marshal(payOSData{
		OrderCode: tr.OrderCode, Amount: tr.Amount, Description: tr.Description, AccountNumber: tr.Account,
		Reference: tr.Reference, TransactionDateTime: tr.At.In(vietnamTime).Format(payOSTimeLayout),
		Currency: "VND", Code: "00", Desc: "success",
	})
	if err != nil {
		return nil, fmt.Errorf("encode data: %w", err)
	}
	sig, err := payment.PayOSSignature(checksumKey, data)
	if err != nil {
		return nil, fmt.Errorf("sign: %w", err)
	}
	return json.Marshal(payOSEnvelope{Code: "00", Desc: "success", Success: true, Data: data, Signature: sig})
}

// readChecksumKey takes the key from stdin, trimmed. Its errors never repeat what was read.
func readChecksumKey(stdin io.Reader) ([]byte, error) {
	raw, err := io.ReadAll(io.LimitReader(stdin, maxKeyInput+1))
	if err != nil {
		return nil, fmt.Errorf("read checksum key on stdin: %w", err)
	}
	defer clear(raw)
	key := bytes.TrimSpace(raw)
	if len(raw) > maxKeyInput || !checksumKeyPattern.Match(key) {
		return nil, errors.New("checksum key on stdin must be 32-128 characters of [A-Za-z0-9+/=_-], nothing else")
	}
	return bytes.Clone(key), nil
}

func randomReference() (string, error) {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("random reference: %w", err)
	}
	return "SIM" + strings.ToUpper(hex.EncodeToString(b)), nil
}

// newClient never follows a redirect and ignores proxy settings, so a request addressed to
// loopback cannot be carried anywhere else. rt is the test seam; nil = the guarded dialer.
func newClient(rt http.RoundTripper) *http.Client {
	if rt == nil {
		rt = &http.Transport{Proxy: nil, DialContext: guardedDialer().DialContext, DisableKeepAlives: true}
	}
	return &http.Client{
		Transport:     rt,
		Timeout:       10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// post sends the body once and returns the status with a short, single-line copy of the answer.
// The URL (it carries the channel token) is never part of an error.
func post(ctx context.Context, client *http.Client, target *url.URL, body []byte) (status int, answer string, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target.String(), bytes.NewReader(body))
	if err != nil {
		return 0, "", errors.New("build request failed")
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		var uErr *url.Error
		if errors.As(err, &uErr) {
			return 0, "", fmt.Errorf("send to %s: %w", target.Host, uErr.Err)
		}
		return 0, "", fmt.Errorf("send to %s failed", target.Host)
	}
	defer func() {
		if cErr := resp.Body.Close(); cErr != nil {
			err = errors.Join(err, fmt.Errorf("close response: %w", cErr))
		}
	}()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswerSize))
	if err != nil {
		return resp.StatusCode, "", fmt.Errorf("read response: %w", err)
	}
	return resp.StatusCode, strings.Join(strings.Fields(string(raw)), " "), nil
}
