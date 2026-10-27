package auth

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"testing"
	"time"
)

// requireWithDeny builds the middleware with a denylist (and optional observers) for revocation and Redis outage tests.
func requireWithDeny(t *testing.T, f fixture, deny DenyChecker, logs *bytes.Buffer, obs ...Observer) (http.Handler, *seen) {
	t.Helper()
	s := &seen{}
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.called = true
		w.WriteHeader(http.StatusNoContent)
	})
	return Require(f.v, deny, slog.New(slog.NewTextHandler(logs, nil)), next, obs...), s
}

// A verified token whose sub is on the denylist is refused 401 invalid_token (same code, no oracle).
func TestRequire_DeniedSub_Rejected401(t *testing.T) {
	f := newFixture(t)
	deny := newDenyFake()
	if err := deny.Deny(context.Background(), 7, "zalo_123", 0); err != nil {
		t.Fatalf("seed deny: %v", err)
	}
	var logs bytes.Buffer
	obs := &obsSpy{}
	h, s := requireWithDeny(t, f, deny, &logs, obs)

	rec := call(h, "Bearer "+f.good(t, validClaims()))
	if rec.Code != http.StatusUnauthorized || s.called {
		t.Fatalf("code=%d called=%v; want 401 not called", rec.Code, s.called)
	}
	if got := errorCode(t, rec); got != "invalid_token" {
		t.Fatalf("error=%q want invalid_token", got)
	}
	if len(obs.rejected) != 1 || obs.rejected[0] != reasonDenied {
		t.Fatalf("observer reasons=%v want [%s]", obs.rejected, reasonDenied)
	}
}

// A sub NOT on the denylist passes through unchanged.
func TestRequire_NotDenied_PassesThrough(t *testing.T) {
	f := newFixture(t)
	var logs bytes.Buffer
	h, s := requireWithDeny(t, f, newDenyFake(), &logs)
	if rec := call(h, "Bearer "+f.good(t, validClaims())); rec.Code != http.StatusNoContent || !s.called {
		t.Fatalf("code=%d called=%v; want 204 called", rec.Code, s.called)
	}
}

// Fail open: Redis error -> admit the request + count one DenylistUnavailable, never a 500/401.
func TestRequire_DenylistError_FailsOpen(t *testing.T) {
	f := newFixture(t)
	deny := &denyFake{denied: map[string]time.Duration{}, getErr: errBoom}
	var logs bytes.Buffer
	obs := &obsSpy{}
	h, s := requireWithDeny(t, f, deny, &logs, obs)

	rec := call(h, "Bearer "+f.good(t, validClaims()))
	if rec.Code != http.StatusNoContent || !s.called {
		t.Fatalf("code=%d called=%v; want 204 admitted (fail-open)", rec.Code, s.called)
	}
	if obs.unavail != 1 {
		t.Fatalf("DenylistUnavailable count=%d want 1", obs.unavail)
	}
	if len(obs.rejected) != 0 {
		t.Fatalf("fail-open must not reject: %v", obs.rejected)
	}
}
