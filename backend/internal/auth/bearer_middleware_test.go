package auth

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

type seen struct {
	called bool
	host   int64
	role   tenant.Role
	sub    string
}

func protected(t *testing.T, f fixture, logs *bytes.Buffer) (http.Handler, *seen) {
	t.Helper()
	s := &seen{}
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.called = true
		s.host, _ = tenant.HostIDFromContext(r.Context())
		s.role, _ = tenant.RoleFromContext(r.Context())
		s.sub, _ = tenant.SubjectFromContext(r.Context())
		w.WriteHeader(http.StatusNoContent)
	})
	return Require(f.v, nil, slog.New(slog.NewTextHandler(logs, nil)), next), s
}

func call(h http.Handler, authz ...string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	for _, a := range authz {
		req.Header.Add("Authorization", a)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func errorCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error body: %v", err)
	}
	return body["error"]
}

func TestRequire_ValidToken_SetsTenantContext(t *testing.T) {
	f := newFixture(t)
	var logs bytes.Buffer
	h, s := protected(t, f, &logs)
	rec := call(h, "Bearer "+f.good(t, validClaims()))
	if rec.Code != http.StatusNoContent || !s.called || s.host != 7 || s.role != tenant.RoleHost || s.sub != "zalo_123" {
		t.Fatalf("code=%d seen=%+v", rec.Code, s)
	}
}

func TestRequire_SchemeCaseInsensitive(t *testing.T) {
	f := newFixture(t)
	var logs bytes.Buffer
	h, s := protected(t, f, &logs)
	if rec := call(h, "bearer "+f.good(t, validClaims())); rec.Code != http.StatusNoContent || !s.called {
		t.Fatalf("code=%d", rec.Code)
	}
}

func TestRequire_Rejects401(t *testing.T) {
	f := newFixture(t)
	good := f.good(t, validClaims())
	cases := map[string]struct {
		authz []string
		code  string
	}{
		"no header":        {nil, "missing_token"},
		"empty header":     {[]string{""}, "missing_token"},
		"basic scheme":     {[]string{"Basic dXNlcjpwYXNz"}, "invalid_token"},
		"bearer no token":  {[]string{"Bearer "}, "invalid_token"},
		"bearer two parts": {[]string{"Bearer " + good + " extra"}, "invalid_token"},
		"two headers":      {[]string{"Bearer " + good, "Bearer " + good}, "invalid_token"},
		"oversize 5KB":     {[]string{"Bearer " + strings.Repeat("a", 5<<10)}, "invalid_token"},
		"bad signature":    {[]string{"Bearer " + good[:len(good)-4] + "AAAA"}, "invalid_token"},
	}
	for name, c := range cases {
		var logs bytes.Buffer
		h, s := protected(t, f, &logs)
		rec := call(h, c.authz...)
		if rec.Code != http.StatusUnauthorized || s.called {
			t.Errorf("%s: code=%d called=%v", name, rec.Code, s.called)
			continue
		}
		if got := errorCode(t, rec); got != c.code {
			t.Errorf("%s: error=%q want %q", name, got, c.code)
		}
		if !strings.HasPrefix(rec.Header().Get("WWW-Authenticate"), "Bearer") {
			t.Errorf("%s: WWW-Authenticate=%q", name, rec.Header().Get("WWW-Authenticate"))
		}
	}
}

// Logs carry a reason category only: never the token, its signature or its claims.
func TestRequire_LogsNeverContainToken(t *testing.T) {
	f := newFixture(t)
	c := validClaims()
	c["role"] = "admin"
	bad := f.good(t, c)
	parts := strings.Split(bad, ".")
	var logs bytes.Buffer
	h, _ := protected(t, f, &logs)
	if rec := call(h, "Bearer "+bad); rec.Code != http.StatusUnauthorized {
		t.Fatalf("code=%d", rec.Code)
	}
	out := logs.String()
	if !strings.Contains(out, "reason="+ReasonClaims) {
		t.Fatalf("log lacks reason category: %q", out)
	}
	for _, p := range append(parts, "zalo_123", "admin") {
		if strings.Contains(out, p) {
			t.Fatalf("log leaks token material %q: %q", p, out)
		}
	}
}
