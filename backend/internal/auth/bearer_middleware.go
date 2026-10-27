package auth

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

// maxAuthorizationHeader caps the header before any parsing.
const maxAuthorizationHeader = 4 << 10

// Log-only reasons for rejections that never reach the verifier.
const (
	reasonMissing  = "missing"
	reasonOversize = "oversize"
	reasonScheme   = "scheme"
	// reasonDenied: a verified token whose sub is on the kill-switch denylist.
	reasonDenied = "denylisted"
	// reasonDenyUnavailable: Redis down, so the denylist could not be consulted (fail open).
	reasonDenyUnavailable = "denylist_unavailable"
)

// TokenVerifier is satisfied by *Verifier.
type TokenVerifier interface {
	Verify(raw string) (Principal, error)
}

// IssuedAtVerifier is an optional extension satisfied by *Verifier so Require can compare iat
// against the host-scoped denylist timestamp without altering Principal's value shape.
type IssuedAtVerifier interface {
	VerifyIssuedAt(raw string) (Principal, time.Time, error)
}

// Require admits only requests with one valid bearer token and puts host, role and subject on
// the request ctx. Rejections: 401 + WWW-Authenticate; logs carry method, path and a reason.
// Observer counts bearer-token rejections by reason and denylist fail-open events (satisfied by
// *metrics.Metrics).
type Observer interface {
	AuthRejected(reason string)
	DenylistUnavailable()
}

// Require admits only requests with one valid bearer token. deny (nil-able, like obs) is the Redis
// kill-switch: a verified sub on the denylist is refused; a Redis error fails open.
func Require(v TokenVerifier, deny DenyChecker, log *slog.Logger, next http.Handler, obs ...Observer) http.Handler {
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
		var p Principal
		var iat time.Time
		var err error
		if iv, ok := v.(IssuedAtVerifier); ok {
			p, iat, err = iv.VerifyIssuedAt(raw)
		} else {
			p, err = v.Verify(raw)
		}
		if err != nil {
			reason := ReasonClaims
			var ve *VerifyError
			if errors.As(err, &ve) {
				reason = ve.Reason
			}
			reject(w, r, log, obs, reason, "invalid_token")
			return
		}
		if deny != nil {
			switch denied, derr := deny.IsDenied(r.Context(), p.HostID, p.Subject, iat); {
			case derr != nil:
				// Fail open: Redis down must not sink the whole API; a ≤15' JWT bounds exposure.
				log.WarnContext(r.Context(), "denylist unavailable", "method", r.Method, "reason", reasonDenyUnavailable)
				for _, o := range obs {
					o.DenylistUnavailable()
				}
			case denied:
				reject(w, r, log, obs, reasonDenied, "invalid_token")
				return
			}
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
