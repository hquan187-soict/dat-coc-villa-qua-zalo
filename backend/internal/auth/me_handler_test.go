package auth

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

func TestMeHandler(t *testing.T) {
	mux := http.NewServeMux()
	NewMeHandler(slog.New(slog.NewTextHandler(io.Discard, nil))).Register(mux)

	req := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	ctx := tenant.WithSubject(tenant.WithRole(tenant.WithHostID(req.Context(), 7), tenant.RoleCTV), "zalo_9")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req.WithContext(ctx))
	var got map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if rec.Code != http.StatusOK || got["sub"] != "zalo_9" || got["hostId"] != float64(7) || got["role"] != "ctv" {
		t.Fatalf("code=%d body=%v", rec.Code, got)
	}
}

// Any missing piece of the principal -> 401 (fail closed), never a partial identity.
func TestMeHandler_IncompleteContext401(t *testing.T) {
	mux := http.NewServeMux()
	NewMeHandler(slog.New(slog.NewTextHandler(io.Discard, nil))).Register(mux)
	req := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	ctx := tenant.WithRole(tenant.WithHostID(req.Context(), 7), tenant.RoleHost) // no subject
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req.WithContext(ctx))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("code=%d", rec.Code)
	}
}
