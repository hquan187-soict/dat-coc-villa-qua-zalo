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
func Require(v TokenVerifier, log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		values := r.Header.Values("Authorization")
		if len(values) == 0 || (len(values) == 1 && values[0] == "") {
			reject(w, r, log, reasonMissing, "missing_token")
			return
		}
		if len(values) > 1 {
			reject(w, r, log, reasonScheme, "invalid_token")
			return
		}
		if len(values[0]) > maxAuthorizationHeader {
			reject(w, r, log, reasonOversize, "invalid_token")
			return
		}
		scheme, raw, ok := strings.Cut(values[0], " ")
		if !ok || !strings.EqualFold(scheme, "Bearer") || raw == "" || strings.ContainsAny(raw, " \t") {
			reject(w, r, log, reasonScheme, "invalid_token")
			return
		}
		p, err := v.Verify(raw)
		if err != nil {
			reason := ReasonClaims
			var ve *VerifyError
			if errors.As(err, &ve) {
				reason = ve.Reason
			}
			reject(w, r, log, reason, "invalid_token")
			return
		}
		ctx := tenant.WithSubject(tenant.WithRole(tenant.WithHostID(r.Context(), p.HostID), p.Role), p.Subject)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func reject(w http.ResponseWriter, r *http.Request, log *slog.Logger, reason, code string) {
	log.WarnContext(r.Context(), "auth rejected", "method", r.Method, "path", r.URL.Path,
		"status", http.StatusUnauthorized, "reason", reason)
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
