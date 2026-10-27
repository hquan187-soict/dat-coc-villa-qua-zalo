package catalog

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/httpjson"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/inventory"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

// Handler serves the property reads (GET /api/properties and
// GET /api/properties/{id}/availability) to Host and CTV; the Host-only writes live in
// property_write_handler.go. Logs carry property id + status only.
type Handler struct {
	db    tenant.TxBeginner
	holds HeldRoomsReader
	log   *slog.Logger
	now   func() time.Time
}

func NewHandler(db tenant.TxBeginner, holds HeldRoomsReader, log *slog.Logger) *Handler {
	return &Handler{db: db, holds: holds, log: log, now: time.Now}
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/properties", h.listProperties)
	mux.HandleFunc("GET /api/properties/{id}/availability", h.availability)
	h.registerWrites(mux)
}

type propertyJSON struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	RoomCount    int16  `json:"roomCount"`
	AllowedRooms []int  `json:"allowedRooms"`
	// Address is the stay's own address (ASM column 11); "" until the Host sets it.
	Address string `json:"address"`
}

type nightJSON struct {
	Night       string `json:"night"`
	BookedRooms []int  `json:"bookedRooms"`
	HeldRooms   []int  `json:"heldRooms"`
}

type availabilityJSON struct {
	PropertyID   int64       `json:"propertyId"`
	From         string      `json:"from"`
	To           string      `json:"to"`
	AllowedRooms []int       `json:"allowedRooms"`
	Nights       []nightJSON `json:"nights"`
}

// caller: 401 without identity, 403 unless Host or CTV.
func (h *Handler) caller(w http.ResponseWriter, r *http.Request) (tenant.Caller, bool) {
	c, ok := tenant.CallerFromContext(r.Context())
	if !ok {
		httpjson.Error(w, r, h.log, http.StatusUnauthorized, "unauthorized")
		return c, false
	}
	if !c.Is(tenant.RoleHost) && !c.Is(tenant.RoleCTV) {
		httpjson.Error(w, r, h.log, http.StatusForbidden, "forbidden")
		return c, false
	}
	return c, true
}

func (h *Handler) listProperties(w http.ResponseWriter, r *http.Request) {
	c, ok := h.caller(w, r)
	if !ok {
		return
	}
	props, err := ListProperties(r.Context(), h.db, c.HostID)
	if err != nil {
		h.internal(w, r, 0, err)
		return
	}
	out := make([]propertyJSON, 0, len(props))
	for _, p := range props {
		out = append(out, toPropertyJSON(p))
	}
	httpjson.Write(w, r, h.log, http.StatusOK, map[string]any{"properties": out})
}

func (h *Handler) availability(w http.ResponseWriter, r *http.Request) {
	c, ok := h.caller(w, r)
	if !ok {
		return
	}
	propertyID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || propertyID <= 0 {
		httpjson.Error(w, r, h.log, http.StatusBadRequest, "invalid_property_id")
		return
	}
	q := r.URL.Query()
	nights, ok := parseRange(q.Get("from"), q.Get("to"))
	if !ok {
		httpjson.Error(w, r, h.log, http.StatusBadRequest, "invalid_range")
		return
	}
	a, err := GetAvailability(r.Context(), h.db, h.holds, h.log, c.HostID, propertyID, nights, h.now())
	if errors.Is(err, ErrPropertyNotFound) {
		httpjson.Error(w, r, h.log, http.StatusNotFound, "property_not_found")
		return
	}
	if err != nil {
		h.internal(w, r, propertyID, err)
		return
	}
	out := availabilityJSON{PropertyID: propertyID, From: q.Get("from"), To: q.Get("to"),
		AllowedRooms: inventory.RoomIndexes(a.Allowed), Nights: make([]nightJSON, len(a.Nights))}
	for i, n := range a.Nights {
		out.Nights[i] = nightJSON{Night: n.Night, BookedRooms: inventory.RoomIndexes(n.Booked), HeldRooms: inventory.RoomIndexes(n.Held)}
	}
	httpjson.Write(w, r, h.log, http.StatusOK, out)
}

func (h *Handler) internal(w http.ResponseWriter, r *http.Request, propertyID int64, err error) {
	h.log.ErrorContext(r.Context(), "catalog read failed", "property_id", propertyID, "status", http.StatusInternalServerError, "error", err)
	httpjson.Write(w, r, h.log, http.StatusInternalServerError, map[string]string{"error": "internal"})
}
