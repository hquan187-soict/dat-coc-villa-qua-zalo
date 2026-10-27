package pricing

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/pashagolub/pgxmock/v4"
)

const overridesURL = "/api/properties/101/rate-overrides"

func TestPutOverrides_BatchUpsert(t *testing.T) {
	p := newPHarness(t)
	p.expectProperty(true)
	p.mock.ExpectExec(regexp.QuoteMeta(upsertOverridesSQL)).
		WithArgs(int64(101), int64(1), []string{"2026-12-31", "2027-01-01"}, []int64{3_000_000, 3_500_000}).
		WillReturnResult(pgxmock.NewResult("INSERT", 2))
	p.mock.ExpectCommit()

	body := `{"overrides":[{"night":"2026-12-31","rate":3000000},{"night":"2027-01-01","rate":3500000}]}`
	if code, resp := p.do(t, asHost, http.MethodPut, overridesURL, body); code != http.StatusOK || resp["upserted"] != float64(2) {
		t.Fatalf("got %d %v", code, resp)
	}
	p.verify(t)
}

func overridesBody(n int) string {
	items := make([]string, n)
	for i := range items {
		items[i] = fmt.Sprintf(`{"night":"2026-11-%02d","rate":1}`, 1+i%28)
	}
	return `{"overrides":[` + strings.Join(items, ",") + `]}`
}

func TestPutOverrides_RejectsBeforeDB(t *testing.T) {
	cases := []struct {
		name, body, code string
		status           int
	}{
		{"empty list", `{"overrides":[]}`, "no_overrides", http.StatusUnprocessableEntity},
		{"91 nights", overridesBody(91), "too_many_overrides", http.StatusUnprocessableEntity},
		{"past night", `{"overrides":[{"night":"2026-10-25","rate":1}]}`, "invalid_night", http.StatusUnprocessableEntity},
		{"beyond 730 days", `{"overrides":[{"night":"2028-10-26","rate":1}]}`, "invalid_night", http.StatusUnprocessableEntity},
		{"bad format", `{"overrides":[{"night":"31/12/2026","rate":1}]}`, "invalid_night", http.StatusUnprocessableEntity},
		{"duplicate night", `{"overrides":[{"night":"2026-12-31","rate":1},{"night":"2026-12-31","rate":2}]}`, "duplicate_night", http.StatusUnprocessableEntity},
		{"rate 0", `{"overrides":[{"night":"2026-12-31","rate":0}]}`, "invalid_rate", http.StatusUnprocessableEntity},
		{"unknown field", `{"overrides":[{"night":"2026-12-31","rate":1,"hostId":2}]}`, "invalid_body", http.StatusBadRequest},
	}
	for _, c := range cases {
		p := newPHarness(t)
		if code, resp := p.do(t, asHost, http.MethodPut, overridesURL, c.body); code != c.status || resp["error"] != c.code {
			t.Errorf("%s: got %d %v, want %d %s", c.name, code, resp, c.status, c.code)
		}
		p.verify(t)
	}
	// Today itself (Vietnam calendar) is allowed; 90 nights is the cap, not 91.
	p := newPHarness(t)
	p.expectProperty(true)
	p.mock.ExpectExec(regexp.QuoteMeta(upsertOverridesSQL)).WithArgs(int64(101), int64(1), []string{"2026-10-26"}, []int64{5}).
		WillReturnResult(pgxmock.NewResult("INSERT", 1))
	p.mock.ExpectCommit()
	if code, resp := p.do(t, asHost, http.MethodPut, overridesURL, `{"overrides":[{"night":"2026-10-26","rate":5}]}`); code != http.StatusOK {
		t.Errorf("today: got %d %v", code, resp)
	}
	p.verify(t)
}

func TestDeleteOverride(t *testing.T) {
	p := newPHarness(t)
	p.expectProperty(true)
	p.mock.ExpectExec(regexp.QuoteMeta(deleteOverrideSQL)).WithArgs(int64(101), "2026-12-31").
		WillReturnResult(pgxmock.NewResult("DELETE", 1))
	p.mock.ExpectCommit()
	if code, _ := p.do(t, asHost, http.MethodDelete, overridesURL+"/2026-12-31", ``); code != http.StatusNoContent {
		t.Fatalf("delete: code %d, want 204", code)
	}
	p.verify(t)

	p = newPHarness(t)
	p.expectProperty(true)
	p.mock.ExpectExec(regexp.QuoteMeta(deleteOverrideSQL)).WithArgs(int64(101), "2026-12-30").
		WillReturnResult(pgxmock.NewResult("DELETE", 0))
	p.mock.ExpectRollback()
	if code, resp := p.do(t, asHost, http.MethodDelete, overridesURL+"/2026-12-30", ``); code != http.StatusNotFound || resp["error"] != "override_not_found" {
		t.Fatalf("missing: got %d %v", code, resp)
	}
	p.verify(t)

	p = newPHarness(t)
	if code, resp := p.do(t, asHost, http.MethodDelete, overridesURL+"/tomorrow", ``); code != http.StatusUnprocessableEntity || resp["error"] != "invalid_night" {
		t.Fatalf("bad night: got %d %v", code, resp)
	}
	if code, _ := p.do(t, asCTV, http.MethodDelete, overridesURL+"/2026-12-31", ``); code != http.StatusForbidden {
		t.Fatalf("ctv delete: code %d, want 403", code)
	}
	p.verify(t)
}
