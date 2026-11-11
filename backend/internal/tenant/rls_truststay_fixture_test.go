package tenant_test

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/auth"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/ratelimit"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/server"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/truststay"
)

const trustBaseURL = "https://verify.example.vn"

// trustIT = shared fixture (verified STKs 970436/111111 for host 1, /222222 for host 2, holds
// API) + badge/ticket handlers on the tenant mux + /public/ through the real router.
type trustIT struct {
	*w4Env
	public http.Handler
	logs   *bytes.Buffer
}

func setupTrustIT(t *testing.T) *trustIT {
	t.Helper()
	e := setupWeek4IT(t)
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("key: %v", err)
	}
	signer, verifier, err := truststay.ParseKeys("ts1:"+base64.StdEncoding.EncodeToString(priv.Seed()), "ts1:"+auth.EncodePublicKey(pub), auth.KeySet{})
	if err != nil {
		t.Fatalf("truststay keys: %v", err)
	}
	logs := &bytes.Buffer{}
	log := slog.New(slog.NewJSONHandler(logs, nil))
	truststay.NewBadgeHandler(e.pool, signer, trustBaseURL, log).Register(e.api)
	truststay.NewTicketHandler(e.pool, signer, trustBaseURL, log).Register(e.api)
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("miniredis: %v", err)
	}
	t.Cleanup(mr.Close)
	limiter := ratelimit.NewFixedWindow(redis.NewClient(&redis.Options{Addr: mr.Addr()}), "test", "public", 60, time.Minute)
	h := server.NewRouter(server.RouterConfig{
		Verifier: auth.NewVerifier(auth.KeySet{}), Log: log,
		Public: []server.Registrar{truststay.NewPublicHandler(e.pool, verifier, log)},
		PublicGuard: func(next http.Handler) http.Handler {
			return ratelimit.Middleware(limiter, ratelimit.NewClientIP(nil), log, next)
		},
	})
	return &trustIT{w4Env: e, public: h, logs: logs}
}

// link calls an /api/ endpoint returning {url, token} and checks the URL shape.
func (e *trustIT) link(t *testing.T, c caller, method, path string) (int, string) {
	t.Helper()
	code, out := e.call(t, c, method, path, "")
	tok, _ := out["token"].(string)
	if code == http.StatusOK && out["url"] != trustBaseURL+"/v/"+tok {
		t.Fatalf("url %v does not carry token %q", out["url"], tok)
	}
	return code, tok
}

// check fetches the public report for token; raw is the body as text for leak scans.
func (e *trustIT) check(t *testing.T, token string) (int, map[string]any, string) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/public/truststay/"+token, nil)
	req.RemoteAddr = "198.51.100.77:4000"
	rec := httptest.NewRecorder()
	e.public.ServeHTTP(rec, req)
	out := map[string]any{}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	if rec.Header().Get("Cache-Control") != "no-store" || !strings.Contains(rec.Header().Get("X-Robots-Tag"), "noindex") {
		t.Fatalf("public headers = %v", rec.Header())
	}
	return rec.Code, out, rec.Body.String()
}
