package zalo

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

const (
	oauthSecret = "oauth-app-secret-0123456789"
	oauthAppID  = "2882exampleappid"
)

func newOAuthClient(t *testing.T, baseURL string) *OAuthClient {
	t.Helper()
	c, err := NewOAuthClient(baseURL, oauthAppID, []byte(oauthSecret), &http.Client{Timeout: 5 * time.Second})
	if err != nil {
		t.Fatalf("new oauth client: %v", err)
	}
	return c
}

func TestExchangeCode_SendsCodeVerifierAndSecret(t *testing.T) {
	var gotForm url.Values
	var gotSecret string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		gotForm = r.PostForm
		gotSecret = r.Header.Get("secret_key")
		_, _ = w.Write([]byte(`{"access_token":"zalo-at-xyz","refresh_token":"r","expires_in":"3600"}`))
	}))
	defer srv.Close()
	tok, err := newOAuthClient(t, srv.URL).ExchangeCode(context.Background(), "the-code", "the-verifier")
	if err != nil || tok != "zalo-at-xyz" {
		t.Fatalf("token = %q, %v", tok, err)
	}
	if gotForm.Get("code") != "the-code" || gotForm.Get("code_verifier") != "the-verifier" ||
		gotForm.Get("app_id") != oauthAppID || gotForm.Get("grant_type") != "authorization_code" {
		t.Fatalf("form = %v", gotForm)
	}
	if gotSecret != oauthSecret {
		t.Fatalf("secret_key header = %q", gotSecret)
	}
}

func TestExchangeCode_Errors(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
	}{
		{"zalo error", http.StatusOK, `{"error":-14001,"error_description":"invalid code"}`},
		{"no token", http.StatusOK, `{"error":0}`},
		{"http 400", http.StatusBadRequest, `{}`},
		{"not json", http.StatusOK, `<html>`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(c.status)
				_, _ = w.Write([]byte(c.body))
			}))
			defer srv.Close()
			tok, err := newOAuthClient(t, srv.URL).ExchangeCode(context.Background(), "c", "v")
			if err == nil || tok != "" {
				t.Fatalf("got %q, %v", tok, err)
			}
			if strings.Contains(err.Error(), oauthSecret) || strings.Contains(err.Error(), "invalid code") {
				t.Fatalf("error leaks secret/body: %v", err)
			}
		})
	}
}

func TestNewOAuthClient_RejectsBadConfig(t *testing.T) {
	for _, base := range []string{"", "ftp://x", "https://oauth.zaloapp.com/v4"} {
		if _, err := NewOAuthClient(base, oauthAppID, []byte(oauthSecret), &http.Client{Timeout: time.Second}); err == nil {
			t.Errorf("base %q accepted", base)
		}
	}
	if _, err := NewOAuthClient("https://oauth.zaloapp.com", "", []byte(oauthSecret), &http.Client{Timeout: time.Second}); err == nil {
		t.Error("empty appID accepted")
	}
	var _ = errors.New
}

// Zalo's v4 token endpoint is documented only second-hand; both JSON shapes of `error` must map to
// ErrZaloTokenInvalid, so a bad code is never reported to the Host as "Zalo unavailable".
func TestExchangeCode_ErrorFieldShapes(t *testing.T) {
	invalid := []struct{ name, body string }{
		{"error số", `{"error":-14001,"error_description":"invalid code"}`},
		{"error chuỗi OAuth2", `{"error":"invalid_grant","error_description":"code expired"}`},
		{"error chuỗi số", `{"error":"-14001"}`},
		{"error object lạ", `{"error":{"code":-14001}}`},
		{"error true", `{"error":true}`},
	}
	for _, c := range invalid {
		t.Run(c.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(c.body))
			}))
			defer srv.Close()
			_, err := newOAuthClient(t, srv.URL).ExchangeCode(context.Background(), "c", "v")
			if !errors.Is(err, ErrZaloTokenInvalid) {
				t.Fatalf("err = %v, want ErrZaloTokenInvalid", err)
			}
		})
	}

	// A token answered alongside a zero/absent/empty error must still be accepted.
	ok := []struct{ name, body string }{
		{"không có error", `{"access_token":"at"}`},
		{"error 0", `{"access_token":"at","error":0}`},
		{"error null", `{"access_token":"at","error":null}`},
		{"error chuỗi rỗng", `{"access_token":"at","error":""}`},
		{"error chuỗi 0", `{"access_token":"at","error":"0"}`},
	}
	for _, c := range ok {
		t.Run(c.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(c.body))
			}))
			defer srv.Close()
			tok, err := newOAuthClient(t, srv.URL).ExchangeCode(context.Background(), "c", "v")
			if err != nil || tok != "at" {
				t.Fatalf("token = %q, err = %v", tok, err)
			}
		})
	}
}
