package payment

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/httpjson"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

const (
	holdCancelRoute        = "DELETE /api/holds/{id}"
	selectHoldForCancelSQL = `SELECT property_id, room_mask, to_char(check_in, 'YYYY-MM-DD'), to_char(check_out, 'YYYY-MM-DD'), status, received_amount, idempotency_key, COALESCE(created_by, '') FROM hold_locks WHERE id = $1 FOR UPDATE`
	cancelHoldSQL          = `UPDATE hold_locks SET status = 'CANCELLED' WHERE id = $1`
)

// ErrHoldNotCancellable indicates the hold already received money or is no longer ACTIVE.
var ErrHoldNotCancellable = errors.New("hold is not cancellable")

// CancelHold marks an unpaid ACTIVE hold CANCELLED under RLS and releases its Redis lock.
func CancelHold(ctx context.Context, db tenant.TxBeginner, c tenant.Caller, holdID int64) (HoldRelease, error) {
	var rel HoldRelease
	err := tenant.WithHostTx(ctx, db, c.HostID, func(ctx context.Context, tx pgx.Tx) error {
		var propID, mask, received int64
		var checkIn, checkOut, status, idem, createdBy string
		err := tx.QueryRow(ctx, selectHoldForCancelSQL, holdID).Scan(&propID, &mask, &checkIn, &checkOut, &status, &received, &idem, &createdBy)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrHoldNotFound
		}
		if err != nil {
			return fmt.Errorf("select hold for cancel: %w", err)
		}
		if !c.Is(tenant.RoleHost) && createdBy != c.Subject {
			return ErrHoldNotFound
		}
		if status != holdStatusActive || received > 0 {
			return ErrHoldNotCancellable
		}
		nights, nErr := holdNights(checkIn, checkOut)
		if nErr != nil {
			return nErr
		}
		if _, err := tx.Exec(ctx, cancelHoldSQL, holdID); err != nil {
			return fmt.Errorf("cancel hold: %w", err)
		}
		rel = HoldRelease{PropertyID: propID, RoomMask: uint64(mask), Nights: nights, IdempotencyKey: idem}
		return nil
	})
	return rel, err
}

// HoldCancelHandler serves DELETE /api/holds/{id} (Host: any unpaid hold; CTV: own unpaid hold).
type HoldCancelHandler struct {
	db    tenant.TxBeginner
	holds HoldReleaser
	log   *slog.Logger
}

func NewHoldCancelHandler(db tenant.TxBeginner, holds HoldReleaser, log *slog.Logger) *HoldCancelHandler {
	return &HoldCancelHandler{db: db, holds: holds, log: log}
}

func (h *HoldCancelHandler) Register(mux *http.ServeMux) {
	mux.Handle(holdCancelRoute, h)
}

func (h *HoldCancelHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c, ok := tenant.CallerFromContext(r.Context())
	if !ok {
		httpjson.Error(w, r, h.log, http.StatusUnauthorized, "unauthorized")
		return
	}
	if !c.Is(tenant.RoleHost) && !c.Is(tenant.RoleCTV) {
		httpjson.Error(w, r, h.log, http.StatusForbidden, "forbidden")
		return
	}
	holdID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || holdID <= 0 {
		httpjson.Error(w, r, h.log, http.StatusBadRequest, "invalid_hold_id")
		return
	}
	rel, err := CancelHold(r.Context(), h.db, c, holdID)
	switch {
	case errors.Is(err, ErrHoldNotFound):
		httpjson.Error(w, r, h.log, http.StatusNotFound, "hold_not_found")
		return
	case errors.Is(err, ErrHoldNotCancellable):
		httpjson.Error(w, r, h.log, http.StatusConflict, "hold_not_cancellable")
		return
	case err != nil:
		h.log.ErrorContext(r.Context(), "hold cancel failed", "hold_id", holdID, "status", http.StatusInternalServerError, "error", err)
		httpjson.Write(w, r, h.log, http.StatusInternalServerError, map[string]string{"error": "internal"})
		return
	}
	if h.holds != nil {
		if rErr := h.holds.Release(r.Context(), rel.PropertyID, rel.RoomMask, rel.Nights, rel.IdempotencyKey); rErr != nil {
			h.log.WarnContext(r.Context(), "hold cancel redis release failed", "hold_id", holdID, "error", rErr)
		}
	}
	h.log.InfoContext(r.Context(), "hold cancelled", "host_id", c.HostID, "hold_id", holdID, "status", http.StatusNoContent)
	w.WriteHeader(http.StatusNoContent)
}
