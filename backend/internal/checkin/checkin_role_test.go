package checkin

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/your-username/villasync-truststay/backend/internal/tenant"
)

// doAs issues the check-in as a given role/subject (nil ctx bits when empty).
func (hs *harness) doAs(host int64, role tenant.Role, subject, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, checkinURL, strings.NewReader(body))
	req.Header.Set("Content-Type", jsonCT)
	ctx := tenant.WithHostID(req.Context(), host)
	if role != "" {
		ctx = tenant.WithRole(ctx, role)
	}
	if subject != "" {
		ctx = tenant.WithSubject(ctx, subject)
	}
	req = req.WithContext(ctx)
	rec := httptest.NewRecorder()
	hs.mux.ServeHTTP(rec, req)
	return rec
}

// Only Host or CTV may check in; a missing/unknown role is 403 and never touches the store (V8).
func TestCheckin_RoleGate(t *testing.T) {
	cases := []struct {
		name    string
		role    tenant.Role
		subject string
		want    int
	}{
		{"host", tenant.RoleHost, "host_1", http.StatusNoContent},
		{"ctv", tenant.RoleCTV, "ctv_1", http.StatusNoContent},
		{"no role", "", "someone", http.StatusForbidden},
		{"unknown role", tenant.Role("admin"), "x", http.StatusForbidden},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			hs := newHarness(t)
			rec := hs.doAs(7, c.role, c.subject, validBody)
			if rec.Code != c.want {
				t.Fatalf("status = %d, want %d (%s)", rec.Code, c.want, rec.Body.String())
			}
			if c.want == http.StatusForbidden {
				if errorCode(t, rec) != "forbidden" || len(hs.store.calls) != 0 {
					t.Fatalf("forbidden must not touch store: %v / %d", rec.Body.String(), len(hs.store.calls))
				}
			}
		})
	}
}

// The acting subject and the Host overwrite privilege reach the store (C3).
func TestCheckin_PassesSubjectAndOverwrite(t *testing.T) {
	hs := newHarness(t)
	hs.doAs(7, tenant.RoleHost, "host_1", validBody)
	hs.doAs(7, tenant.RoleCTV, "ctv_9", validBody)
	if len(hs.store.calls) != 2 {
		t.Fatalf("calls = %d", len(hs.store.calls))
	}
	if g := hs.store.calls[0].g; g.CheckedInBy != "host_1" || !g.AllowOverwrite {
		t.Errorf("host call = %+v", g)
	}
	if g := hs.store.calls[1].g; g.CheckedInBy != "ctv_9" || g.AllowOverwrite {
		t.Errorf("ctv call = %+v", g)
	}
}

// Store outcomes map to status + fixed code; CCCD never leaks.
func TestCheckin_StoreOutcomes_TASK4(t *testing.T) {
	cases := []struct {
		err      error
		status   int
		wantCode string
	}{
		{ErrAlreadyCheckedIn, http.StatusConflict, "already_checked_in"},
		{ErrCheckinNotAllowed, http.StatusConflict, "checkin_not_allowed"},
	}
	for _, c := range cases {
		hs := newHarness(t)
		hs.store.err = c.err
		rec := hs.doAs(7, tenant.RoleCTV, "ctv_1", validBody)
		if rec.Code != c.status || errorCode(t, rec) != c.wantCode {
			t.Errorf("%v: status = %d code = %q", c.err, rec.Code, errorCode(t, rec))
		}
		hs.assertNoPII(t, rec, validCCCD)
	}
}
