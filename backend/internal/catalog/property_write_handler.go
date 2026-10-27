package catalog

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/httpjson"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/inventory"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

const (
	createPropertyRoute = "POST /api/properties"
	updatePropertyRoute = "PUT /api/properties/{id}"
)

// createBody is the only accepted create shape. Unknown fields are refused by DecodeStrict, so a
// client cannot try to set host_id, allowed_mask or occupied_mask.
type createBody struct {
	Name      string `json:"name"`
	RoomCount int16  `json:"roomCount"`
	Address   string `json:"address"`
}

// updateBody omits roomCount on purpose: see ParsePropertyUpdate.
type updateBody struct {
	Name         string `json:"name"`
	Address      string `json:"address"`
	AllowedRooms *[]int `json:"allowedRooms,omitempty"`
}

// registerWrites adds the Host-only property writes. They live in their own file and behind their
// own wrapper so the read routes (Host + CTV) and the writes (Host only) never share an
// authorization path.
func (h *Handler) registerWrites(mux *http.ServeMux) {
	mux.HandleFunc(createPropertyRoute, h.hostOnly(createPropertyRoute, h.createProperty))
	mux.HandleFunc(updatePropertyRoute, h.hostOnly(updatePropertyRoute, h.updateProperty))
}

type hostWriter func(w http.ResponseWriter, r *http.Request, c tenant.Caller, route string)

func (h *Handler) hostOnly(route string, next hostWriter) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		c, ok := tenant.CallerFromContext(r.Context())
		if !ok {
			httpjson.Error(w, r, h.log, http.StatusUnauthorized, "unauthorized")
			return
		}
		if !c.Is(tenant.RoleHost) {
			httpjson.Error(w, r, h.log, http.StatusForbidden, "forbidden")
			return
		}
		next(w, r, c, route)
	}
}

func (h *Handler) createProperty(w http.ResponseWriter, r *http.Request, c tenant.Caller, route string) {
	var body createBody
	if reqErr := httpjson.DecodeStrict(w, r, maxPropertyBody, &body); reqErr != nil {
		httpjson.Error(w, r, h.log, reqErr.Status, reqErr.Code)
		return
	}
	in, err := ParsePropertyInput(body.Name, body.RoomCount, body.Address)
	if err != nil {
		h.rejectInput(w, r, route, err)
		return
	}
	p, err := CreateProperty(r.Context(), h.db, c.HostID, in)
	if err != nil {
		h.log.ErrorContext(r.Context(), "property create failed", "route", route,
			"host_id", c.HostID, "status", http.StatusInternalServerError, "error", err)
		httpjson.Error(w, r, h.log, http.StatusInternalServerError, "internal")
		return
	}
	h.log.InfoContext(r.Context(), "property created", "route", route,
		"host_id", c.HostID, "property_id", p.ID, "status", http.StatusCreated)
	httpjson.Write(w, r, h.log, http.StatusCreated, toPropertyJSON(p))
}

func (h *Handler) updateProperty(w http.ResponseWriter, r *http.Request, c tenant.Caller, route string) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		httpjson.Error(w, r, h.log, http.StatusBadRequest, "invalid_property_id")
		return
	}
	var body updateBody
	if reqErr := httpjson.DecodeStrict(w, r, maxPropertyBody, &body); reqErr != nil {
		httpjson.Error(w, r, h.log, reqErr.Status, reqErr.Code)
		return
	}
	in, err := ParsePropertyUpdate(body.Name, body.Address, body.AllowedRooms)
	if err != nil {
		h.rejectInput(w, r, route, err)
		return
	}
	p, err := UpdateProperty(r.Context(), h.db, c.HostID, id, in)
	if errors.Is(err, ErrPropertyNotFound) {
		httpjson.Error(w, r, h.log, http.StatusNotFound, "property_not_found")
		return
	}
	if errors.Is(err, ErrInvalidRooms) {
		h.rejectInput(w, r, route, err)
		return
	}
	if err != nil {
		h.log.ErrorContext(r.Context(), "property update failed", "route", route,
			"host_id", c.HostID, "property_id", id, "status", http.StatusInternalServerError, "error", err)
		httpjson.Error(w, r, h.log, http.StatusInternalServerError, "internal")
		return
	}
	h.log.InfoContext(r.Context(), "property updated", "route", route,
		"host_id", c.HostID, "property_id", p.ID, "status", http.StatusOK)
	httpjson.Write(w, r, h.log, http.StatusOK, toPropertyJSON(p))
}

// rejectInput maps a validation error to its own code; the body is never echoed back.
func (h *Handler) rejectInput(w http.ResponseWriter, r *http.Request, route string, err error) {
	code := "invalid_property"
	switch {
	case errors.Is(err, ErrInvalidName):
		code = "invalid_name"
	case errors.Is(err, ErrInvalidRoomCount):
		code = "invalid_room_count"
	case errors.Is(err, ErrInvalidAddress):
		code = "invalid_address"
	case errors.Is(err, ErrInvalidRooms):
		code = "invalid_rooms"
	}
	h.log.WarnContext(r.Context(), "property write rejected", "route", route,
		"status", http.StatusUnprocessableEntity, "reason", code)
	httpjson.Error(w, r, h.log, http.StatusUnprocessableEntity, code)
}

func toPropertyJSON(p Property) propertyJSON {
	return propertyJSON{
		ID:           p.ID,
		Name:         p.Name,
		RoomCount:    p.RoomCount,
		AllowedRooms: inventory.RoomIndexes(p.AllowedMask),
		Address:      p.Address,
	}
}
