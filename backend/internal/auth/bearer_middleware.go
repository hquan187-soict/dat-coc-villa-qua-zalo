package auth

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/your-username/villasync-truststay/backend/internal/tenant"
)

// maxAuthorizationHeader caps the header before any parsing (K5).
const maxAuthorizationHeader = 4 << 10

// Log-only reasons for rejections that never reach the verifier.
const (
	reasonMissing  = "missing"
	reasonOversize = "oversize"
	reasonScheme   = "scheme"
)

// TokenVerifier is satisfied by *Verifier.
type TokenVerifier interface {
	Verify(raw string) (Principal, error)
}

// Require admits only requests with one valid bearer token and puts host, role and subject on
// the request ctx. Rejections: 401 + WWW-Authenticate; logs carry method, path and a reason.
// Observer counts bearer-token rejections by reason (satisfied by *metrics.Metrics).
type Observer interface {
	AuthRejected(reason string)
}

func Require(v TokenVerifier, log *slog.Logger, next http.Handler, obs ...Observer) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		values := r.Header.Values("Authorization")
		if len(values) == 0 || (len(values) == 1 && values[0] == "") {
			reject(w, r, log, obs, reasonMissing, "missing_token")
			return
		}
		if len(values) > 1 {
			reject(w, r, log, obs, reasonScheme, "invalid_token")
			return
		}
		if len(values[0]) > maxAuthorizationHeader {
			reject(w, r, log, obs, reasonOversize, "invalid_token")
			return
		}
		scheme, raw, ok := strings.Cut(values[0], " ")
		if !ok || !strings.EqualFold(scheme, "Bearer") || raw == "" || strings.ContainsAny(raw, " \t") {
			reject(w, r, log, obs, reasonScheme, "invalid_token")
			return
		}
		p, err := v.Verify(raw)
		if err != nil {
			reason := ReasonClaims
			var ve *VerifyError
			if errors.As(err, &ve) {
				reason = ve.Reason
			}
			reject(w, r, log, obs, reason, "invalid_token")
			return
		}
		ctx := tenant.WithSubject(tenant.WithRole(tenant.WithHostID(r.Context(), p.HostID), p.Role), p.Subject)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// reject logs the method + reason only. It must NOT log r.URL.Path: a path such as
// /api/ctvs/{userId} carries a Zalo id, and no PII may reach logs.
func reject(w http.ResponseWriter, r *http.Request, log *slog.Logger, obs []Observer, reason, code string) {
	log.WarnContext(r.Context(), "auth rejected", "method", r.Method,
		"status", http.StatusUnauthorized, "reason", reason)
	for _, o := range obs {
		o.AuthRejected(reason)
	}
	challenge := `Bearer realm="villasync"`
	if code == "invalid_token" {
		challenge += `, error="invalid_token"`
	}
	w.Header().Set("WWW-Authenticate", challenge)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusUnauthorized)
	if err := json.NewEncoder(w).Encode(map[string]string{"error": code}); err != nil {
		log.WarnContext(r.Context(), "auth write response failed", "status", http.StatusUnauthorized, "error", err)
	}
}
