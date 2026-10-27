package checkin

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/your-username/villasync-truststay/backend/internal/httpjson"
	"github.com/your-username/villasync-truststay/backend/internal/tenant"
	"github.com/your-username/villasync-truststay/backend/internal/vntime"
)

const arrivalsRoute = "GET /api/bookings/arrivals"

// Arrival is one confirmed stay to greet (C4): no CCCD, no checked_in_by.
type Arrival struct {
	BookingID    int64   `json:"bookingId"`
	PropertyID   int64   `json:"propertyId"`
	PropertyName string  `json:"propertyName"`
	Rooms        []int   `json:"rooms"`
	CheckIn      string  `json:"checkIn"`
	CheckOut     string  `json:"checkOut"`
	GuestName    string  `json:"guestName"`
	CheckedInAt  *string `json:"checkedInAt"`
}

// ArrivalLister lists confirmed arrivals for a VN calendar day in the tenant.
type ArrivalLister interface {
	Arrivals(ctx context.Context, hostID int64, day string) ([]Arrival, error)
}

// ArrivalsHandler serves GET /api/bookings/arrivals?date=YYYY-MM-DD (Host or CTV). date defaults
// to today and is bounded to [yesterday, tomorrow] (C4), so the roster cannot be mined for other
// days' guest names.
type ArrivalsHandler struct {
	store ArrivalLister
	log   *slog.Logger
	now   func() time.Time
}

func NewArrivalsHandler(store ArrivalLister, log *slog.Logger) *ArrivalsHandler {
	return &ArrivalsHandler{store: store, log: log, now: time.Now}
}

func (h *ArrivalsHandler) Register(mux *http.ServeMux) {
	mux.Handle(arrivalsRoute, h)
}

func (h *ArrivalsHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c, ok := tenant.CallerFromContext(r.Context())
	if !ok {
		httpjson.Error(w, r, h.log, http.StatusUnauthorized, "unauthorized")
		return
	}
	if !c.Is(tenant.RoleHost) && !c.Is(tenant.RoleCTV) {
		httpjson.Error(w, r, h.log, http.StatusForbidden, "forbidden")
		return
	}
	day, ok := h.resolveDay(r.URL.Query().Get("date"))
	if !ok {
		httpjson.Error(w, r, h.log, http.StatusBadRequest, "invalid_date")
		return
	}
	list, err := h.store.Arrivals(r.Context(), c.HostID, day)
	if err != nil {
		h.log.ErrorContext(r.Context(), "arrivals failed", "host_id", c.HostID, "status", http.StatusInternalServerError, "error", err)
		httpjson.Write(w, r, h.log, http.StatusInternalServerError, map[string]string{"error": "internal"})
		return
	}
	httpjson.Write(w, r, h.log, http.StatusOK, map[string]any{"arrivals": list})
}

// resolveDay: empty -> today (VN); otherwise a valid day within [yesterday, tomorrow].
func (h *ArrivalsHandler) resolveDay(raw string) (string, bool) {
	now := h.now()
	if raw == "" {
		return vntime.Today(now), true
	}
	d, ok := vntime.ParseDay(raw)
	if !ok {
		return "", false
	}
	day := d.Format("2006-01-02")
	for _, offset := range []int{-1, 0, 1} {
		if day == vntime.Today(now.AddDate(0, 0, offset)) {
			return day, true
		}
	}
	return "", false
}
