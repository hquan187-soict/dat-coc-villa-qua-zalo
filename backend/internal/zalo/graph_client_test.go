package zalo

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const (
	testSecret = "app-secret-for-tests"
	testToken  = "zalo-access-token-abc"
)

// graphStub records what the client sent and answers with a canned status + body.
type graphStub struct {
	status int
	body   string
	gotReq *http.Request
	delay  time.Duration
}

func (g *graphStub) server(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		g.gotReq = r.Clone(context.Background())
		if g.delay > 0 {
			select {
			case <-time.After(g.delay):
			case <-r.Context().Done():
				return
			}
		}
		w.WriteHeader(g.status)
		if _, err := w.Write([]byte(g.body)); err != nil {
			t.Errorf("stub write: %v", err)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func newClient(t *testing.T, baseURL string, timeout time.Duration) *GraphClient {
	t.Helper()
	c, err := NewGraphClient(baseURL, []byte(testSecret), &http.Client{Timeout: timeout})
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	return c
}

func TestAppSecretProof_IsHexHMACSHA256(t *testing.T) {
	mac := hmac.New(sha256.New, []byte(testSecret))
	mac.Write([]byte(testToken))
	want := hex.EncodeToString(mac.Sum(nil))
	if got := AppSecretProof([]byte(testSecret), testToken); got != want {
		t.Fatalf("proof = %q, want %q", got, want)
	}
}

func TestMe_SendsTokenAndProofInHeadersOnly(t *testing.T) {
	g := &graphStub{status: http.StatusOK, body: `{"id":"1234567890123456789","error":0,"message":"Success"}`}
	c := newClient(t, g.server(t).URL, 5*time.Second)
	id, err := c.Me(context.Background(), testToken)
	if err != nil || id != "1234567890123456789" {
		t.Fatalf("Me = %q, %v", id, err)
	}
	r := g.gotReq
	if r.Method != http.MethodGet || r.URL.Path != "/v2.0/me" || r.URL.Query().Get("fields") != "id" {
		t.Fatalf("request = %s %s", r.Method, r.URL.String())
	}
	if r.Header.Get("access_token") != testToken || r.Header.Get("appsecret_proof") != AppSecretProof([]byte(testSecret), testToken) {
		t.Fatalf("headers = %v", r.Header)
	}
	if strings.Contains(r.URL.RawQuery, testToken) || strings.Contains(r.URL.RawQuery, testSecret) {
		t.Fatalf("token or secret leaked into the URL: %q", r.URL.RawQuery)
	}
}

func TestMe_MapsGraphOutcomes(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
		want   error
	}{
		{"graph error code in 200 body", http.StatusOK, `{"error":-124,"message":"Access token is invalid"}`, ErrZaloTokenInvalid},
		{"http 401", http.StatusUnauthorized, `{}`, ErrZaloTokenInvalid},
		{"http 400", http.StatusBadRequest, `{}`, ErrZaloTokenInvalid},
		{"http 500", http.StatusInternalServerError, `oops`, ErrZaloUnavailable},
		{"http 503", http.StatusServiceUnavailable, ``, ErrZaloUnavailable},
		{"not json", http.StatusOK, `<html>`, ErrZaloUnavailable},
		{"missing id", http.StatusOK, `{"error":0}`, ErrZaloUnavailable},
		{"non digit id", http.StatusOK, `{"id":"12a"}`, ErrZaloUnavailable},
		{"numeric id", http.StatusOK, `{"id":123}`, ErrZaloUnavailable},
		{"oversized body", http.StatusOK, `{"id":"1","pad":"` + strings.Repeat("x", 70<<10) + `"}`, ErrZaloUnavailable},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := &graphStub{status: tc.status, body: tc.body}
			c := newClient(t, g.server(t).URL, 5*time.Second)
			id, err := c.Me(context.Background(), testToken)
			if !errors.Is(err, tc.want) || id != "" {
				t.Fatalf("Me = %q, %v; want %v", id, err, tc.want)
			}
			if strings.Contains(err.Error(), testToken) || strings.Contains(err.Error(), testSecret) || strings.Contains(err.Error(), "Access token is invalid") {
				t.Fatalf("error echoes secret material or Graph text: %v", err)
			}
		})
	}
}

func TestMe_HonoursContextDeadline(t *testing.T) {
	g := &graphStub{status: http.StatusOK, body: `{"id":"1"}`, delay: 2 * time.Second}
	c := newClient(t, g.server(t).URL, 5*time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := c.Me(ctx, testToken)
	if !errors.Is(err, ErrZaloUnavailable) || time.Since(start) > time.Second {
		t.Fatalf("Me = %v after %v; want fast ErrZaloUnavailable", err, time.Since(start))
	}
}

// A redirect would re-send the custom access_token header to the new host: never follow.
func TestMe_DoesNotFollowRedirects(t *testing.T) {
	target := &graphStub{status: http.StatusOK, body: `{"id":"1"}`}
	targetSrv := target.server(t)
	redir := httptest.NewServer(http.RedirectHandler(targetSrv.URL+"/v2.0/me?fields=id", http.StatusFound))
	t.Cleanup(redir.Close)
	c := newClient(t, redir.URL, 5*time.Second)
	if _, err := c.Me(context.Background(), testToken); !errors.Is(err, ErrZaloUnavailable) {
		t.Fatalf("Me via redirect = %v; want ErrZaloUnavailable", err)
	}
	if target.gotReq != nil {
		t.Fatalf("redirect target received the access token")
	}
}

func TestNewGraphClient_RejectsBadConfig(t *testing.T) {
	for _, base := range []string{"", "ftp://graph.zalo.me", "https://", "https://graph.zalo.me?x=1", "https://u:p@graph.zalo.me"} {
		if _, err := NewGraphClient(base, []byte(testSecret), &http.Client{Timeout: time.Second}); err == nil {
			t.Errorf("base %q accepted", base)
		}
	}
	if _, err := NewGraphClient("https://graph.zalo.me", nil, &http.Client{Timeout: time.Second}); err == nil {
		t.Errorf("empty secret accepted")
	}
	if _, err := NewGraphClient("https://graph.zalo.me", []byte(testSecret), &http.Client{}); err == nil {
		t.Errorf("client without timeout accepted")
	}
}

func TestProbe_ReportsShapeOnly(t *testing.T) {
	g := &graphStub{status: http.StatusOK, body: `{"error":-124,"message":"x"}`}
	c := newClient(t, g.server(t).URL, 5*time.Second)
	res, err := c.Probe(context.Background(), testToken)
	if err != nil || res.HTTPStatus != 200 || res.ErrorCode == nil || *res.ErrorCode != -124 || res.HasID || res.IDLen != 0 {
		t.Fatalf("probe = %+v, %v", res, err)
	}
	g2 := &graphStub{status: http.StatusOK, body: `{"id":"98765","error":0}`}
	res, err = newClient(t, g2.server(t).URL, 5*time.Second).Probe(context.Background(), testToken)
	if err != nil || !res.HasID || res.IDLen != 5 || res.ErrorCode == nil || *res.ErrorCode != 0 {
		t.Fatalf("probe ok = %+v, %v", res, err)
	}
}
