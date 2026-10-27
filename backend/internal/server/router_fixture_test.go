package server

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/auth"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

const testOrigin = "https://h5.zdn.vn"

// registrarFunc adapts a function to Registrar for stub routes.
type registrarFunc func(mux *http.ServeMux)

func (f registrarFunc) Register(mux *http.ServeMux) { f(mux) }

type routerFixture struct {
	h    http.Handler
	priv ed25519.PrivateKey
	// deadline records whether the API handler saw a request deadline.
	deadline bool
}

func newRouterFixture(t *testing.T) *routerFixture {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	keys, err := auth.ParseKeySet("k1:" + base64.StdEncoding.EncodeToString(pub))
	if err != nil {
		t.Fatalf("keys: %v", err)
	}
	f := &routerFixture{priv: priv}
	api := registrarFunc(func(mux *http.ServeMux) {
		mux.HandleFunc("GET /api/ping", func(w http.ResponseWriter, r *http.Request) {
			_, f.deadline = r.Context().Deadline()
			w.WriteHeader(http.StatusNoContent)
		})
	})
	wh := registrarFunc(func(mux *http.ServeMux) {
		mux.HandleFunc("POST /webhooks/payos/{channel}", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		})
	})
	f.h = NewRouter(RouterConfig{
		Verifier:       auth.NewVerifier(keys),
		Log:            slog.New(slog.NewTextHandler(io.Discard, nil)),
		API:            []Registrar{api, auth.NewMeHandler(slog.New(slog.NewTextHandler(io.Discard, nil)))},
		Webhooks:       []Registrar{wh},
		AllowedOrigins: []string{testOrigin},
	})
	return f
}

func (f *routerFixture) token(t *testing.T, role tenant.Role) string {
	t.Helper()
	raw, err := auth.IssueToken(f.priv, "k1", auth.Principal{Subject: "u1", HostID: 1, Role: role}, time.Now(), 5*time.Minute)
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	return raw
}

func (f *routerFixture) do(method, path string, hdr map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)
	return rec
}
