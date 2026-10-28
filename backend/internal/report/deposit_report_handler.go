package report

import (
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/httpjson"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/inventory"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/vntime"
)

const (
	defaultLimit  = 50
	maxLimit      = 200
	maxReportDays = 366
)

// Handler serves GET /api/reports/deposits?from&to[&cursor][&limit] (RoleHost only).
// from/to = Vietnam calendar days, both inclusive, on the hold's creation time.
type Handler struct {
	db  tenant.TxBeginner
	log *slog.Logger
	now func() time.Time
}

func NewHandler(db tenant.TxBeginner, log *slog.Logger) *Handler {
	return &Handler{db: db, log: log, now: time.Now}
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.Handle("GET /api/reports/deposits", h)
}

type depositJSON struct {
	HoldID         int64     `json:"holdId"`
	PaymentRef     string    `json:"paymentRef"`
	PropertyID     int64     `json:"propertyId"`
	PropertyName   string    `json:"propertyName"`
	CheckIn        string    `json:"checkIn"`
	CheckOut       string    `json:"checkOut"`
	Rooms          []int     `json:"rooms"`
	RequiredAmount int64     `json:"requiredAmount"`
	ReceivedAmount int64     `json:"receivedAmount"`
	TotalAmount    int64     `json:"totalAmount"`
	Status         string    `json:"status"`
	PaymentFlag    *string   `json:"paymentFlag"`
	BookingID      *int64    `json:"bookingId"`
	CreatedBy      *string   `json:"createdBy"`
	CreatedAt      time.Time `json:"createdAt"`
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c, ok := tenant.CallerFromContext(r.Context())
	if !ok {
		httpjson.Error(w, r, h.log, http.StatusUnauthorized, "unauthorized")
		return
	}
	if !c.Is(tenant.RoleHost) {
		httpjson.Error(w, r, h.log, http.StatusForbidden, "forbidden")
		return
	}
	q, code := parseQuery(r)
	if code != "" {
		httpjson.Error(w, r, h.log, http.StatusBadRequest, code)
		return
	}
	rows, next, err := listDeposits(r.Context(), h.db, c.HostID, q, h.now())
	if err != nil {
		h.log.ErrorContext(r.Context(), "deposit report failed", "status", http.StatusInternalServerError, "error", err)
		httpjson.Write(w, r, h.log, http.StatusInternalServerError, map[string]string{"error": "internal"})
		return
	}
	items := make([]depositJSON, len(rows))
	for i, d := range rows {
		var flag *string
		if d.Flag != "" {
			flag = &d.Flag
		}
		items[i] = depositJSON{HoldID: d.HoldID, PaymentRef: d.PaymentRef, PropertyID: d.PropertyID,
			PropertyName: d.PropertyName, CheckIn: d.CheckIn, CheckOut: d.CheckOut, Rooms: inventory.RoomIndexes(d.RoomMask),
			RequiredAmount: d.Required, ReceivedAmount: d.Received, TotalAmount: d.Total, Status: d.State,
			PaymentFlag: flag, BookingID: d.BookingID, CreatedBy: d.CreatedBy, CreatedAt: d.CreatedAt}
	}
	var nextCursor *string
	if next != "" {
		nextCursor = &next
	}
	httpjson.Write(w, r, h.log, http.StatusOK, map[string]any{"items": items, "nextCursor": nextCursor})
}

// parseQuery validates either stay=YYYY-MM-DD OR from <= to (≤ 366 days), optional propertyId, limit, cursor.
func parseQuery(r *http.Request) (depositQuery, string) {
	v := r.URL.Query()
	q := depositQuery{limit: defaultLimit}
	if stay := v.Get("stay"); stay != "" {
		if _, ok := vntime.ParseDay(stay); !ok {
			return depositQuery{}, "invalid_range"
		}
		q.stayNight = stay
	} else {
		from, okF := vntime.ParseDay(v.Get("from"))
		to, okT := vntime.ParseDay(v.Get("to"))
		end := to.AddDate(0, 0, 1)
		if !okF || !okT || to.Before(from) || end.After(from.AddDate(0, 0, maxReportDays)) {
			return depositQuery{}, "invalid_range"
		}
		q.start, q.end = from, end
	}
	if s := v.Get("propertyId"); s != "" {
		pid, err := strconv.ParseInt(s, 10, 64)
		if err != nil || pid <= 0 {
			return depositQuery{}, "invalid_property_id"
		}
		q.propertyID = pid
	}
	if s := v.Get("limit"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > maxLimit {
			return depositQuery{}, "invalid_limit"
		}
		q.limit = n
	}
	if s := v.Get("cursor"); s != "" {
		c, err := decodeCursor(s)
		if err != nil {
			return depositQuery{}, "invalid_cursor"
		}
		q.after = &c
	}
	return q, ""
}
