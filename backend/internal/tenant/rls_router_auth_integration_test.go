package tenant_test

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/auth"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/pricing"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/server"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

type authRouterIT struct {
	h    http.Handler
	priv ed25519.PrivateKey
	logs *bytes.Buffer
}

// Real router + real auth middleware + real pricing handler on the RLS fixture DB.
func setupAuthRouterIT(t *testing.T) *authRouterIT {
	t.Helper()
	e := setupPaymentIT(t)
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	keys, err := auth.ParseKeySet("it:" + base64.StdEncoding.EncodeToString(pub))
	if err != nil {
		t.Fatalf("keys: %v", err)
	}
	logs := &bytes.Buffer{}
	log := slog.New(slog.NewTextHandler(logs, nil))
	h := server.NewRouter(server.RouterConfig{
		Verifier: auth.NewVerifier(keys),
		Log:      log,
		API:      []server.Registrar{pricing.NewHandler(e.pool, log), auth.NewMeHandler(log)},
	})
	return &authRouterIT{h: h, priv: priv, logs: logs}
}

func (a *authRouterIT) get(t *testing.T, path string, host int64, role tenant.Role) (int, string) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	tok := ""
	if host > 0 {
		var err error
		tok, err = auth.IssueToken(a.priv, "it", auth.Principal{Subject: "u_it", HostID: host, Role: role}, time.Now(), 5*time.Minute)
		if err != nil {
			t.Fatalf("issue: %v", err)
		}
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	rec := httptest.NewRecorder()
	a.h.ServeHTTP(rec, req)
	return rec.Code, tok
}

func TestAuthRouter_PricingRoleGate(t *testing.T) {
	a := setupAuthRouterIT(t)
	cases := []struct {
		name string
		host int64
		role tenant.Role
		want int
	}{
		{"no token", 0, "", http.StatusUnauthorized},
		{"ctv of host A", 1, tenant.RoleCTV, http.StatusForbidden},
		{"host A own property", 1, tenant.RoleHost, http.StatusOK},
		{"host B on A's property", 2, tenant.RoleHost, http.StatusNotFound},
	}
	for _, c := range cases {
		if code, _ := a.get(t, "/api/properties/11/pricing", c.host, c.role); code != c.want {
			t.Errorf("%s: code=%d want %d", c.name, code, c.want)
		}
	}
}

// Successful and rejected requests alike never write the bearer token into logs.
func TestAuthRouter_LogsNeverContainToken(t *testing.T) {
	a := setupAuthRouterIT(t)
	_, okTok := a.get(t, "/api/properties/11/pricing", 1, tenant.RoleHost)
	_, ctvTok := a.get(t, "/api/properties/11/pricing", 1, tenant.RoleCTV)
	req := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	req.Header.Set("Authorization", "Bearer "+okTok+"x") // tampered -> 401 path logs too
	a.h.ServeHTTP(httptest.NewRecorder(), req)
	out := a.logs.String()
	for _, tok := range []string{okTok, ctvTok} {
		for _, part := range strings.Split(tok, ".") {
			if strings.Contains(out, part) {
				t.Fatalf("log leaks token segment: %q", out)
			}
		}
	}
}
