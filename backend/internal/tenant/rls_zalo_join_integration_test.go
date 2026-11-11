package tenant_test

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"io"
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

// Fake Graph: token "tok-<id>" belongs to Zalo user <id>.
func fakeGraph(t *testing.T, secret string) *zalo.GraphClient {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tok := r.Header.Get("access_token")
		body := `{"error":-124}`
		if id, ok := strings.CutPrefix(tok, "tok-"); ok && r.Header.Get("appsecret_proof") == zalo.AppSecretProof([]byte(secret), tok) {
			body = `{"id":"` + id + `","error":0}`
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Errorf("graph write: %v", err)
		}
	}))
	t.Cleanup(srv.Close)
	gc, err := zalo.NewGraphClient(srv.URL, []byte(secret), &http.Client{Timeout: 5 * time.Second})
	if err != nil {
		t.Fatalf("graph client: %v", err)
	}
	return gc
}

func TestZaloJoin_InviteToSessionThenRevokeEndToEnd(t *testing.T) {
	e := setupInviteIT(t)
	gc := fakeGraph(t, itZaloSecret)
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
	limiter := ratelimit.NewFixedWindow(redis.NewClient(&redis.Options{Addr: mr.Addr()}), "test", "auth", 20, time.Minute)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := server.NewRouter(server.RouterConfig{
		Verifier: auth.NewVerifier(keys), Log: log,
		Auth: []server.Registrar{
			auth.NewZaloExchangeHandler(gc, members.NewMembershipStore(e.pool), issuer, log),
			auth.NewZaloJoinHandler(gc, e.store, issuer, log),
		},
		AuthGuard: func(next http.Handler) http.Handler {
			return ratelimit.Middleware(limiter, ratelimit.NewClientIP(nil), log, next)
		},
	})
	post := func(path, body string) (int, map[string]any) {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		out := map[string]any{}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode %q: %v", rec.Body.String(), err)
		}
		return rec.Code, out
	}

	shown := e.newCode(t, hostAOwner)
	if code, out := post("/auth/zalo/exchange", `{"accessToken":"tok-7770001"}`); code != http.StatusForbidden || out["error"] != "not_member" {
		t.Fatalf("exchange before join = %d %v", code, out)
	}
	code, out := post("/auth/zalo/join", `{"accessToken":"tok-7770001","code":"`+strings.ToLower(shown)+`","displayName":"Lan"}`)
	tok, _ := out["token"].(string)
	if code != http.StatusOK || out["kind"] != "session" {
		t.Fatalf("join = %d %v", code, out)
	}
	if p, err := auth.NewVerifier(keys).Verify(tok); err != nil || p != (auth.Principal{Subject: "7770001", HostID: 1, Role: tenant.RoleCTV}) {
		t.Fatalf("join token = %+v, %v", p, err)
	}
	if code, out = post("/auth/zalo/join", `{"accessToken":"tok-7770002","code":"`+shown+`","displayName":"Minh"}`); code != http.StatusBadRequest || out["error"] != "invite_invalid" {
		t.Fatalf("second user, used code = %d %v", code, out)
	}
	if code, out = post("/auth/zalo/exchange", `{"accessToken":"tok-7770001"}`); code != http.StatusOK || out["kind"] != "session" {
		t.Fatalf("exchange after join = %d %v", code, out)
	}
	if code, _ := e.call(t, hostAOwner, http.MethodDelete, "/api/ctvs/7770001"); code != http.StatusNoContent {
		t.Fatalf("revoke = %d", code)
	}
	if code, out = post("/auth/zalo/exchange", `{"accessToken":"tok-7770001"}`); code != http.StatusForbidden || out["error"] != "not_member" {
		t.Fatalf("exchange after revoke = %d %v", code, out)
	}
}
