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
	"github.com/hquan187-soict/villasync-truststay/backend/internal/members"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/ratelimit"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/server"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/zalo"
)

const (
	itZaloToken  = "it-zalo-access-token-0001"
	itZaloSecret = "it-zalo-app-secret"
)

// Real router + rate limit (miniredis) + Graph client against a fake Graph + RLS membership
// lookup on the fixture DB; user 5550001 is CTV of host 1 and Host of host 2.
func TestZaloExchange_EndToEndOnRealDB(t *testing.T) {
	pool := setupMemberLookupIT(t)
	graph := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := `{"error":-124,"message":"invalid"}`
		if r.Header.Get("access_token") == itZaloToken && r.Header.Get("appsecret_proof") == zalo.AppSecretProof([]byte(itZaloSecret), itZaloToken) {
			body = `{"id":"5550001","error":0}`
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Errorf("graph write: %v", err)
		}
	}))
	t.Cleanup(graph.Close)
	gc, err := zalo.NewGraphClient(graph.URL, []byte(itZaloSecret), &http.Client{Timeout: 5 * time.Second})
	if err != nil {
		t.Fatalf("graph client: %v", err)
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("key: %v", err)
	}
	keys := auth.KeySet{"it": pub}
	issuer, err := auth.ParseSigningKey("it:"+base64.StdEncoding.EncodeToString(priv.Seed()), keys)
	if err != nil {
		t.Fatalf("issuer: %v", err)
	}
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("miniredis: %v", err)
	}
	t.Cleanup(mr.Close)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	logs := &bytes.Buffer{}
	log := slog.New(slog.NewJSONHandler(logs, nil))
	limiter := ratelimit.NewFixedWindow(rdb, "test", "auth_zalo", 20, time.Minute)
	h := server.NewRouter(server.RouterConfig{
		Verifier: auth.NewVerifier(keys),
		Log:      log,
		API:      []server.Registrar{auth.NewMeHandler(log)},
		Auth:     []server.Registrar{auth.NewZaloExchangeHandler(gc, members.NewMembershipStore(pool), issuer, log)},
		AuthGuard: func(next http.Handler) http.Handler {
			return ratelimit.Middleware(limiter, ratelimit.NewClientIP(nil), log, next)
		},
	})
	post := func(body string) (int, map[string]any) {
		req := httptest.NewRequest(http.MethodPost, "/auth/zalo/exchange", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = "203.0.113.50:5000"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		out := map[string]any{}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode %q: %v", rec.Body.String(), err)
		}
		return rec.Code, out
	}

	code, out := post(`{"accessToken":"` + itZaloToken + `"}`)
	if code != http.StatusOK || out["kind"] != "choose_host" {
		t.Fatalf("first exchange = %d %v", code, out)
	}
	code, out = post(`{"accessToken":"` + itZaloToken + `","hostId":1}`)
	tok, _ := out["token"].(string)
	if code != http.StatusOK || out["role"] != "ctv" {
		t.Fatalf("chosen exchange = %d %v", code, out)
	}
	if p, err := auth.NewVerifier(keys).Verify(tok); err != nil || p != (auth.Principal{Subject: "5550001", HostID: 1, Role: tenant.RoleCTV}) {
		t.Fatalf("token = %+v, %v", p, err)
	}
	if code, out = post(`{"accessToken":"forged"}`); code != http.StatusUnauthorized || out["error"] != "zalo_token_invalid" {
		t.Fatalf("forged = %d %v", code, out)
	}
	for i := 4; i <= 20; i++ {
		post(`{"accessToken":""}`)
	}
	if code, out = post(`{"accessToken":"` + itZaloToken + `"}`); code != http.StatusTooManyRequests || out["error"] != "rate_limited" {
		t.Fatalf("21st = %d %v", code, out)
	}
	for _, s := range []string{itZaloToken, itZaloSecret, "eyJ", "5550001", "203.0.113.50"} {
		if strings.Contains(logs.String(), s) {
			t.Fatalf("logs contain %q", s)
		}
	}
}
