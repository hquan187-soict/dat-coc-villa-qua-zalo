package httpjson

import (
	"encoding/json"
	"log/slog"
	"net/http"
)

// Write sends body as JSON with status. The status line is already out when encoding fails,
// so the error can only be logged (status + error, never the body).
func Write(w http.ResponseWriter, r *http.Request, log *slog.Logger, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		log.WarnContext(r.Context(), "write response failed", "path", r.URL.Path, "status", status, "error", err)
	}
}

// Error answers a client error with a fixed code; nothing from the request is echoed.
func Error(w http.ResponseWriter, r *http.Request, log *slog.Logger, status int, code string) {
	log.WarnContext(r.Context(), "request rejected", "path", r.URL.Path, "status", status, "reason", code)
	Write(w, r, log, status, map[string]string{"error": code})
}
