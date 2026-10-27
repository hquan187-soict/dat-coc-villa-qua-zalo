package catalog

import (
	"net/http"
	"regexp"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/pashagolub/pgxmock/v4"
)

const createBodyOK = `{"name":"Villa Sóc Sơn","roomCount":4,"address":"Thôn X, Sóc Sơn, Hà Nội"}`

// A Host creates a property: host_id comes from the JWT, allowed_mask is derived, and the
// response carries the address the ASM export will print in column 11.
func TestCreateProperty_201(t *testing.T) {
	h := newCHarness(t)
	h.beginAsHost()
	h.mock.ExpectQuery(regexp.QuoteMeta(insertPropertySQL)).
		WithArgs(int64(7), "Villa Sóc Sơn", int16(4), int64(0b1111), "Thôn X, Sóc Sơn, Hà Nội").
		WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(int64(42)))
	h.mock.ExpectCommit()

	code, body := h.do(t, cAsHost, http.MethodPost, "/api/properties", createBodyOK)
	if code != http.StatusCreated {
		t.Fatalf("code = %d want 201 (%v)", code, body)
	}
	if body["id"] != float64(42) || body["address"] != "Thôn X, Sóc Sơn, Hà Nội" {
		t.Fatalf("body = %v", body)
	}
	rooms, ok := body["allowedRooms"].([]any)
	if !ok || len(rooms) != 4 {
		t.Fatalf("allowedRooms = %v", body["allowedRooms"])
	}
	h.verify(t)
}

// A CTV may read the catalog but never write it; the DB is not touched at all.
func TestPropertyWrites_CTV_Forbidden(t *testing.T) {
	for _, c := range []struct{ method, path, body string }{
		{http.MethodPost, "/api/properties", createBodyOK},
		{http.MethodPut, "/api/properties/42", `{"name":"X","address":""}`},
	} {
		h := newCHarness(t)
		code, _ := h.do(t, cAsCTV, c.method, c.path, c.body)
		if code != http.StatusForbidden {
			t.Fatalf("%s %s code = %d want 403", c.method, c.path, code)
		}
		h.verify(t)
	}
}

func TestPropertyWrites_NoCaller_401(t *testing.T) {
	h := newCHarness(t)
	code, _ := h.do(t, nil, http.MethodPost, "/api/properties", createBodyOK)
	if code != http.StatusUnauthorized {
		t.Fatalf("code = %d want 401", code)
	}
	h.verify(t)
}

// Validation runs before any transaction opens, and each failure keeps its own code.
func TestCreateProperty_InvalidBody_422(t *testing.T) {
	cases := map[string]struct{ body, code string }{
		"tên rỗng":    {`{"name":"  ","roomCount":4}`, "invalid_name"},
		"0 phòng":     {`{"name":"Villa","roomCount":0}`, "invalid_room_count"},
		"65 phòng":    {`{"name":"Villa","roomCount":65}`, "invalid_room_count"},
		"địa chỉ xấu": {`{"name":"Villa","roomCount":4,"address":"HN\u0000"}`, "invalid_address"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			h := newCHarness(t)
			code, body := h.do(t, cAsHost, http.MethodPost, "/api/properties", c.body)
			if code != http.StatusUnprocessableEntity || body["error"] != c.code {
				t.Fatalf("code = %d body = %v, want 422 %s", code, body, c.code)
			}
			h.verify(t)
		})
	}
}

// Unknown fields are refused, so a client cannot try to set host_id or the bitmasks itself.
func TestCreateProperty_UnknownField_Refused(t *testing.T) {
	h := newCHarness(t)
	code, _ := h.do(t, cAsHost, http.MethodPost, "/api/properties",
		`{"name":"Villa","roomCount":4,"hostId":1,"allowedMask":255}`)
	if code != http.StatusBadRequest {
		t.Fatalf("code = %d want 400", code)
	}
	h.verify(t)
}

func TestUpdateProperty_200(t *testing.T) {
	h := newCHarness(t)
	h.beginAsHost()
	h.mock.ExpectQuery(regexp.QuoteMeta(updatePropertySQL)).
		WithArgs("Villa Ba Vì", "Thôn Thanh Hà, Ba Vì", int64(42)).
		WillReturnRows(pgxmock.NewRows([]string{"room_count", "allowed_mask"}).AddRow(int16(4), int64(0b1111)))
	h.mock.ExpectCommit()

	code, body := h.do(t, cAsHost, http.MethodPut, "/api/properties/42",
		`{"name":"Villa Ba Vì","address":"Thôn Thanh Hà, Ba Vì"}`)
	if code != http.StatusOK {
		t.Fatalf("code = %d want 200 (%v)", code, body)
	}
	if body["name"] != "Villa Ba Vì" || body["roomCount"] != float64(4) {
		t.Fatalf("body = %v", body)
	}
	h.verify(t)
}

// Another tenant's id matches no row under RLS, so it is 404 — the same answer as a made-up id,
// which keeps the endpoint from confirming that someone else's property exists.
func TestUpdateProperty_OtherTenant_404(t *testing.T) {
	h := newCHarness(t)
	h.beginAsHost()
	h.mock.ExpectQuery(regexp.QuoteMeta(updatePropertySQL)).
		WithArgs("X", "", int64(99)).WillReturnError(pgx.ErrNoRows)
	h.mock.ExpectRollback()

	code, body := h.do(t, cAsHost, http.MethodPut, "/api/properties/99", `{"name":"X","address":""}`)
	if code != http.StatusNotFound || body["error"] != "property_not_found" {
		t.Fatalf("code = %d body = %v, want 404 property_not_found", code, body)
	}
	h.verify(t)
}

func TestUpdateProperty_BadID_400(t *testing.T) {
	h := newCHarness(t)
	code, body := h.do(t, cAsHost, http.MethodPut, "/api/properties/0", `{"name":"X","address":""}`)
	if code != http.StatusBadRequest || body["error"] != "invalid_property_id" {
		t.Fatalf("code = %d body = %v", code, body)
	}
	h.verify(t)
}

func TestUpdateProperty_AllowedRooms_200(t *testing.T) {
	h := newCHarness(t)
	h.beginAsHost()
	h.mock.ExpectQuery(regexp.QuoteMeta(selectPropertyRoomCountSQL)).
		WithArgs(int64(42)).
		WillReturnRows(pgxmock.NewRows([]string{"room_count"}).AddRow(int16(4)))
	h.mock.ExpectExec(regexp.QuoteMeta(updatePropertyWithMaskSQL)).
		WithArgs("Villa Ba Vì", "", int64(0b0101), int64(42)).
		WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	h.mock.ExpectCommit()

	code, body := h.do(t, cAsHost, http.MethodPut, "/api/properties/42",
		`{"name":"Villa Ba Vì","address":"","allowedRooms":[0,2]}`)
	if code != http.StatusOK {
		t.Fatalf("code = %d want 200 (%v)", code, body)
	}
	rooms, ok := body["allowedRooms"].([]any)
	if !ok || len(rooms) != 2 || rooms[0] != float64(0) || rooms[1] != float64(2) {
		t.Fatalf("allowedRooms = %v", body["allowedRooms"])
	}
	h.verify(t)
}

func TestUpdateProperty_AllowedRoomsOutOfRange_422(t *testing.T) {
	h := newCHarness(t)
	h.beginAsHost()
	h.mock.ExpectQuery(regexp.QuoteMeta(selectPropertyRoomCountSQL)).
		WithArgs(int64(42)).
		WillReturnRows(pgxmock.NewRows([]string{"room_count"}).AddRow(int16(3)))
	h.mock.ExpectRollback()

	code, body := h.do(t, cAsHost, http.MethodPut, "/api/properties/42",
		`{"name":"Villa Ba Vì","address":"","allowedRooms":[0,3]}`)
	if code != http.StatusUnprocessableEntity || body["error"] != "invalid_rooms" {
		t.Fatalf("code = %d body = %v, want 422 invalid_rooms", code, body)
	}
	h.verify(t)
}
