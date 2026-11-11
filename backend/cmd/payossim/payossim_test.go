package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/payment"
)

const (
	simKey   = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	otherKey = "ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff"
)

var simNow = time.Date(2026, 11, 13, 10, 0, 0, 0, time.UTC)

func stagingEnv(key string) string {
	if key == "APP_ENV" {
		return "staging"
	}
	return ""
}

// refuseAll fails the test if the simulator opens a connection at all.
type refuseAll struct{ t *testing.T }

func (r refuseAll) RoundTrip(req *http.Request) (*http.Response, error) {
	r.t.Errorf("a request was sent to %s", req.URL.Host)
	return nil, errors.New("no request may be sent in this test")
}

func baseArgs(url string) []string {
	return []string{"-url", url, "-amount", "360000", "-description", "VS7K2M9QPA", "-account", "0011001234567"}
}

func TestSignedBody_AcceptedByTheRealVerifier(t *testing.T) {
	tr := transfer{Amount: 360000, Description: "CK VS7K2M9QPA", Account: "0011001234567", Reference: "SIMREF01", At: simNow, OrderCode: 77}
	body, err := signedBody([]byte(simKey), tr)
	if err != nil {
		t.Fatalf("signedBody: %v", err)
	}
	dep, err := payment.VerifyPayOSWebhook(context.Background(), []byte(simKey), body, simNow.Add(time.Minute))
	if err != nil {
		t.Fatalf("the API verifier refused the simulated webhook: %v", err)
	}
	if dep.Amount != 360000 || dep.Reference != "SIMREF01" || dep.AccountNumber != "0011001234567" || dep.OrderCode != 77 {
		t.Fatalf("fields changed on the way: %+v", dep)
	}
	if !dep.TransactionAt.Equal(simNow) {
		t.Fatalf("transaction time = %v, want %v (sent as Vietnam local time)", dep.TransactionAt, simNow)
	}
	if ref, ok := payment.FindPaymentRef(dep.Description); !ok || ref != "VS7K2M9QPA" {
		t.Fatalf("payment ref not found in description %q", dep.Description)
	}
}

func TestSignedBody_WrongKeyIsRefusedByTheVerifier(t *testing.T) {
	body, err := signedBody([]byte(otherKey), transfer{Amount: 1, Description: "x", Reference: "r", At: simNow})
	if err != nil {
		t.Fatalf("signedBody: %v", err)
	}
	_, err = payment.VerifyPayOSWebhook(context.Background(), []byte(simKey), body, simNow)
	if !errors.Is(err, payment.ErrInvalidSignature) {
		t.Fatalf("err = %v, want ErrInvalidSignature", err)
	}
}

// Hard fence 1: anything that is not this machine (or the compose-internal api) is refused, and
// nothing is sent.
func TestRun_RefusesNonLoopbackTargets(t *testing.T) {
	urls := []string{
		"https://127.0.0.1:8080/webhooks/payos/tok",
		"http://example.com/webhooks/payos/tok",
		"http://127.0.0.1.example.com/webhooks/payos/tok",
		"http://127.0.0.1@example.com/webhooks/payos/tok",
		"http://localhost.example.com:8080/webhooks/payos/tok",
		"http://192.168.1.10:8080/webhooks/payos/tok",
		"http://10.0.0.5:8080/webhooks/payos/tok",
		"http://[::1]:8080/webhooks/payos/tok",
		"http://api:9090/webhooks/payos/tok",
		"http://api/webhooks/payos/tok",
		"http://api.internal:8080/webhooks/payos/tok",
		"http://macbook-air.tailnet.ts.net/webhooks/payos/tok",
		"http://127.0.0.1:8080/api/holds",
		"http://127.0.0.1:8080/",
		"ftp://127.0.0.1/webhooks/payos/tok",
		"//127.0.0.1:8080/webhooks/payos/tok",
		"",
	}
	for _, u := range urls {
		t.Run(u, func(t *testing.T) {
			var out bytes.Buffer
			err := run(context.Background(), baseArgs(u), stagingEnv, strings.NewReader(simKey), &out, refuseAll{t})
			if !errors.Is(err, errRefused) {
				t.Fatalf("err = %v, want errRefused", err)
			}
		})
	}
}

// Hard fence 2: only APP_ENV=dev or staging. prod, an unset value and a typo are all refused.
func TestRun_RefusesOutsideDevAndStaging(t *testing.T) {
	for _, env := range []string{"prod", "PROD", "production", "", "stagin", " staging "} {
		t.Run("APP_ENV="+env, func(t *testing.T) {
			getenv := func(string) string { return env }
			var out bytes.Buffer
			err := run(context.Background(), baseArgs("http://127.0.0.1:8080/webhooks/payos/tok"), getenv, strings.NewReader(simKey), &out, refuseAll{t})
			if !errors.Is(err, errRefused) {
				t.Fatalf("err = %v, want errRefused", err)
			}
		})
	}
}

func TestRun_RefusesBadInput(t *testing.T) {
	ok := "http://127.0.0.1:8080/webhooks/payos/tok"
	cases := []struct {
		name  string
		args  []string
		stdin string
	}{
		{"no key on stdin", baseArgs(ok), ""},
		{"key too short", baseArgs(ok), "abc"},
		{"zero amount", []string{"-url", ok, "-amount", "0", "-description", "VS7K2M9QPA"}, simKey},
		{"no description", []string{"-url", ok, "-amount", "1000"}, simKey},
		{"bad -at", append(baseArgs(ok), "-at", "yesterday"), simKey},
		{"key as a flag", append(baseArgs(ok), "-checksum-key", simKey), simKey},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			err := run(context.Background(), tc.args, stagingEnv, strings.NewReader(tc.stdin), &out, refuseAll{t})
			if err == nil {
				t.Fatal("run = nil, want an error")
			}
			if strings.Contains(err.Error(), simKey) || strings.Contains(out.String(), simKey) {
				t.Fatal("the checksum key was echoed")
			}
		})
	}
}

// End to end against a local server that verifies exactly as the API does.
func TestRun_SendsOneVerifiableWebhookToLoopback(t *testing.T) {
	var bodies [][]byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read body: %v", err)
		}
		bodies = append(bodies, b)
		if _, err := payment.VerifyPayOSWebhook(r.Context(), []byte(simKey), b, time.Now()); err != nil {
			http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
			return
		}
		if _, err := io.WriteString(w, `{"status":"CONFIRMED"}`); err != nil {
			t.Errorf("write: %v", err)
		}
	}))
	defer srv.Close()
	url := srv.URL + "/webhooks/payos/secret-token-value"

	var out bytes.Buffer
	if err := run(context.Background(), append(baseArgs(url), "-reference", "REF1"), stagingEnv, strings.NewReader(simKey+"\n"), &out, nil); err != nil {
		t.Fatalf("run: %v (output %q)", err, out.String())
	}
	if len(bodies) != 1 {
		t.Fatalf("%d requests sent, want exactly 1", len(bodies))
	}
	var env struct {
		Data struct {
			Reference string `json:"reference"`
			Code      string `json:"code"`
		} `json:"data"`
	}
	if err := json.Unmarshal(bodies[0], &env); err != nil || env.Data.Reference != "REF1" || env.Data.Code != "00" {
		t.Fatalf("unexpected body shape (err=%v, data=%+v)", err, env.Data)
	}
	got := out.String()
	if !strings.Contains(got, "http_status=200") || !strings.Contains(got, "reference=REF1") || !strings.Contains(got, `"CONFIRMED"`) {
		t.Fatalf("output = %q", got)
	}
	for _, secret := range []string{simKey, "secret-token-value"} {
		if strings.Contains(got, secret) {
			t.Fatalf("output leaks %q", secret)
		}
	}

	// The wrong key reaches the server and is refused there: non-zero exit, status shown.
	out.Reset()
	err := run(context.Background(), baseArgs(url), stagingEnv, strings.NewReader(otherKey), &out, nil)
	if !errors.Is(err, errNotAccepted) || !strings.Contains(out.String(), "http_status=401") {
		t.Fatalf("err = %v, output = %q; want errNotAccepted with http_status=401", err, out.String())
	}
}

func TestParseAt(t *testing.T) {
	now := simNow
	if got, err := parseAt("", now); err != nil || !got.Equal(now) {
		t.Fatalf("empty -> %v, %v; want now", got, err)
	}
	if got, err := parseAt("-20m", now); err != nil || !got.Equal(now.Add(-20*time.Minute)) {
		t.Fatalf("-20m -> %v, %v", got, err)
	}
	want := time.Date(2026, 11, 13, 9, 30, 0, 0, time.UTC) // 16:30 Vietnam time
	if got, err := parseAt("2026-11-13 16:30:00", now); err != nil || !got.Equal(want) {
		t.Fatalf("absolute -> %v, %v; want %v", got, err, want)
	}
	if _, err := parseAt("16:30", now); err == nil {
		t.Fatal("a bare clock time was accepted")
	}
}

func TestDialAllowed(t *testing.T) {
	for addr, want := range map[string]bool{
		"127.0.0.1:8080":   true,
		"172.18.0.5:8080":  true, // the api container on the compose network
		"8.8.8.8:80":       false,
		"100.64.1.2:80":    false, // tailnet (CGNAT) range: not this machine
		"[2001:db8::1]:80": false,
		"not-an-ip:80":     false,
	} {
		err := dialAllowed(addr)
		if (err == nil) != want {
			t.Errorf("dialAllowed(%q) = %v, want allowed=%v", addr, err, want)
		}
	}
	// The guarded dialer really refuses before connecting.
	d := guardedDialer()
	conn, err := d.DialContext(context.Background(), "tcp", "8.8.8.8:80")
	if err == nil {
		if cErr := conn.Close(); cErr != nil {
			t.Logf("close: %v", cErr)
		}
		t.Fatal("dial to a public address succeeded")
	}
	var opErr *net.OpError
	if !errors.As(err, &opErr) {
		t.Fatalf("err = %v, want a net.OpError from the dial control", err)
	}
}
