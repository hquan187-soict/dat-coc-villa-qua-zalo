package truststay

import (
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/httpjson"
)

// linkResponse hands the Host/CTV a shareable /v/{token} link (no-store: it carries the token).
type linkResponse struct {
	URL       string     `json:"url"`
	Token     string     `json:"token"`
	CreatedAt *time.Time `json:"createdAt,omitempty"`
	ExpiresAt *time.Time `json:"expiresAt,omitempty"`
}

func publicURL(baseURL, token string) string { return baseURL + "/v/" + token }

// reject logs the route pattern, never the path: paths here may carry a token.
func reject(w http.ResponseWriter, r *http.Request, log *slog.Logger, route string, status int, code string) {
	log.WarnContext(r.Context(), "request rejected", "route", route, "status", status, "reason", code)
	httpjson.Write(w, r, log, status, map[string]string{"error": code})
}

func fail(w http.ResponseWriter, r *http.Request, log *slog.Logger, route string, err error) {
	log.ErrorContext(r.Context(), "truststay request failed", "route", route, "status", http.StatusInternalServerError, "error", err)
	httpjson.Write(w, r, log, http.StatusInternalServerError, map[string]string{"error": "internal"})
}

func pathID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id, err == nil && id > 0
}
