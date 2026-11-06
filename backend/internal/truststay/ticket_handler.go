package truststay

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/httpjson"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

const ticketRoute = "GET /api/holds/{id}/truststay"

// RLS: another Host's hold is simply not found.
const selectTicketHoldSQL = `SELECT property_id, status, soft_expires_at, hard_expires_at, COALESCE(created_by, '') FROM hold_locks WHERE id = $1`

var (
	errHoldNotFound   = errors.New("truststay: hold not found")
	errHoldNotPayable = errors.New("truststay: hold not payable")
)

type ticketHold struct {
	propertyID, holdID int64
	hardExpiresAt      time.Time
}

// TicketHandler issues the per-deposit check link: Host, or the CTV who created the hold
// (another CTV's hold is 404). Only while the hold can still be paid (before soft TTL); the
// token dies at the hold's hard TTL.
type TicketHandler struct {
	db      tenant.TxBeginner
	signer  *Signer
	baseURL string
	log     *slog.Logger
	now     func() time.Time
}

func NewTicketHandler(db tenant.TxBeginner, signer *Signer, baseURL string, log *slog.Logger) *TicketHandler {
	return &TicketHandler{db: db, signer: signer, baseURL: baseURL, log: log, now: time.Now}
}

func (h *TicketHandler) Register(mux *http.ServeMux) {
	mux.HandleFunc(ticketRoute, h.serve)
}

func (h *TicketHandler) loadHold(ctx context.Context, c tenant.Caller, holdID int64, now time.Time) (ticketHold, error) {
	t := ticketHold{holdID: holdID}
	err := tenant.WithHostTx(ctx, h.db, c.HostID, func(ctx context.Context, tx pgx.Tx) error {
		var status, createdBy string
		var soft time.Time
		err := tx.QueryRow(ctx, selectTicketHoldSQL, holdID).Scan(&t.propertyID, &status, &soft, &t.hardExpiresAt, &createdBy)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return errHoldNotFound
		case err != nil:
			return fmt.Errorf("select hold: %w", err)
		case c.Is(tenant.RoleCTV) && createdBy != c.Subject:
			return errHoldNotFound
		case status != "ACTIVE" || !now.Before(soft):
			return errHoldNotPayable
		}
		return nil
	})
	return t, err
}

func (h *TicketHandler) serve(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	c, ok := tenant.CallerFromContext(r.Context())
	if !ok {
		reject(w, r, h.log, ticketRoute, http.StatusUnauthorized, "unauthorized")
		return
	}
	if !c.Is(tenant.RoleHost) && !c.Is(tenant.RoleCTV) {
		reject(w, r, h.log, ticketRoute, http.StatusForbidden, "forbidden")
		return
	}
	holdID, ok := pathID(r)
	if !ok {
		reject(w, r, h.log, ticketRoute, http.StatusNotFound, "not_found")
		return
	}
	now := h.now()
	t, err := h.loadHold(r.Context(), c, holdID, now)
	switch {
	case errors.Is(err, errHoldNotFound):
		reject(w, r, h.log, ticketRoute, http.StatusNotFound, "not_found")
		return
	case errors.Is(err, errHoldNotPayable):
		reject(w, r, h.log, ticketRoute, http.StatusConflict, "hold_not_payable")
		return
	case err != nil:
		fail(w, r, h.log, ticketRoute, err)
		return
	}
	token, err := h.signer.Sign(Claims{V: tokenVersion, Kind: KindHold, HostID: c.HostID, PropertyID: t.propertyID, HoldID: holdID,
		IssuedAt: now.Unix(), ExpiresAt: t.hardExpiresAt.Unix()})
	if err != nil {
		fail(w, r, h.log, ticketRoute, err)
		return
	}
	h.log.InfoContext(r.Context(), "truststay ticket issued", "host_id", c.HostID, "hold_id", holdID)
	httpjson.Write(w, r, h.log, http.StatusOK, linkResponse{URL: publicURL(h.baseURL, token), Token: token, ExpiresAt: &t.hardExpiresAt})
}
