package payment

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/your-username/villasync-truststay/backend/internal/httpjson"
	"github.com/your-username/villasync-truststay/backend/internal/inventory"
	"github.com/your-username/villasync-truststay/backend/internal/tenant"
)

const holdStatusRoute = "GET /api/holds/{id}"

// HoldStatusHandler serves the polled hold state (W3). Host: any hold of the tenant; CTV: own.
// Logs carry hold id + status only.
type HoldStatusHandler struct {
	db  tenant.TxBeginner
	log *slog.Logger
	now func() time.Time
}

func NewHoldStatusHandler(db tenant.TxBeginner, log *slog.Logger) *HoldStatusHandler {
	return &HoldStatusHandler{db: db, log: log, now: time.Now}
}

func (h *HoldStatusHandler) Register(mux *http.ServeMux) {
	mux.Handle(holdStatusRoute, h)
}

// holdStatusResponse: amounts in VND; serverTime lets the UI count down on server time (W11).
type holdStatusResponse struct {
	HoldID          int64     `json:"holdId"`
	PropertyID      int64     `json:"propertyId"`
	Rooms           []int     `json:"rooms"`
	CheckIn         string    `json:"checkIn"`
	CheckOut        string    `json:"checkOut"`
	PaymentRef      string    `json:"paymentRef"`
	Status          string    `json:"status"`
	PaymentFlag     *string   `json:"paymentFlag"`
	RequiredAmount  int64     `json:"requiredAmount"`
	ReceivedAmount  int64     `json:"receivedAmount"`
	RemainingAmount int64     `json:"remainingAmount"`
	TotalAmount     int64     `json:"totalAmount"`
	Payable         bool      `json:"payable"`
	SoftExpiresAt   time.Time `json:"softExpiresAt"`
	HardExpiresAt   time.Time `json:"hardExpiresAt"`
	BookingID       *int64    `json:"bookingId"`
	ServerTime      time.Time `json:"serverTime"`
}

func (h *HoldStatusHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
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
	now := h.now()
	s, err := GetHoldStatus(r.Context(), h.db, c, holdID, now)
	switch {
	case errors.Is(err, ErrHoldNotFound):
		httpjson.Error(w, r, h.log, http.StatusNotFound, "hold_not_found")
		return
	case err != nil:
		h.log.ErrorContext(r.Context(), "hold status failed", "hold_id", holdID, "status", http.StatusInternalServerError, "error", err)
		httpjson.Write(w, r, h.log, http.StatusInternalServerError, map[string]string{"error": "internal"})
		return
	}
	var flag *string
	if s.Flag != "" {
		flag = &s.Flag
	}
	httpjson.Write(w, r, h.log, http.StatusOK, holdStatusResponse{
		HoldID: s.HoldID, PropertyID: s.PropertyID, Rooms: inventory.RoomIndexes(s.RoomMask),
		CheckIn: s.CheckIn, CheckOut: s.CheckOut, PaymentRef: s.PaymentRef, Status: s.State, PaymentFlag: flag,
		RequiredAmount: s.Required, ReceivedAmount: s.Received, RemainingAmount: max(s.Required-s.Received, 0),
		TotalAmount: s.Total, Payable: s.Payable, SoftExpiresAt: s.SoftExpiresAt, HardExpiresAt: s.HardExpiresAt,
		BookingID: s.BookingID, ServerTime: now,
	})
}
