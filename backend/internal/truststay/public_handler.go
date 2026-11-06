package truststay

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/httpjson"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

const publicRoute = "GET /public/truststay/{token}"

// PublicHandler serves GET /public/truststay/{token} (no login; rate limited by the router).
// Every bad token gets the same 404 {"error":"not_found"}; responses are no-store + noindex.
type PublicHandler struct {
	db       tenant.TxBeginner
	verifier *Verifier
	log      *slog.Logger
	now      func() time.Time
}

func NewPublicHandler(db tenant.TxBeginner, verifier *Verifier, log *slog.Logger) *PublicHandler {
	return &PublicHandler{db: db, verifier: verifier, log: log, now: time.Now}
}

func (h *PublicHandler) Register(mux *http.ServeMux) {
	mux.HandleFunc(publicRoute, h.serve)
}

func (h *PublicHandler) serve(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	c, err := h.verifier.Verify(r.PathValue("token"))
	if err != nil {
		reject(w, r, h.log, publicRoute, http.StatusNotFound, "not_found")
		return
	}
	rep, err := LoadReport(r.Context(), h.db, c, h.now())
	if errors.Is(err, ErrInvalidToken) {
		reject(w, r, h.log, publicRoute, http.StatusNotFound, "not_found")
		return
	}
	if err != nil {
		fail(w, r, h.log, publicRoute, err)
		return
	}
	h.log.InfoContext(r.Context(), "truststay checked", "kind", rep.Kind, "status", rep.Status)
	httpjson.Write(w, r, h.log, http.StatusOK, rep)
}
