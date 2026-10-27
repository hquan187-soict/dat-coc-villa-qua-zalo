package pricing

import (
	"context"
	"net/http"
	"regexp"
	"testing"
	"time"

	"github.com/pashagolub/pgxmock/v4"
)

const (
	pricingURL  = "/api/properties/101/pricing"
	validPrices = `{"weekdayRate":1000000,"weekendRate":1250000,"depositPercent":10}`
)

func TestPutPricing_Upserts(t *testing.T) {
	p := newPHarness(t)
	p.expectProperty(true)
	p.mock.ExpectQuery(regexp.QuoteMeta(upsertPricingSQL)).
		WithArgs(int64(101), int64(1), int64(1_000_000), int64(1_250_000), int64(10)).
		WillReturnRows(pgxmock.NewRows([]string{"updated_at"}).AddRow(pNow))
	p.mock.ExpectCommit()

	code, resp := p.do(t, asHost, http.MethodPut, pricingURL, validPrices)
	if code != http.StatusOK || resp["weekdayRate"] != float64(1_000_000) || resp["weekendRate"] != float64(1_250_000) ||
		resp["depositPercent"] != float64(10) {
		t.Fatalf("got %d %v", code, resp)
	}
	p.verify(t)
}

// Every refusal happens before the DB: auth, role, body shape, ranges (= DB CHECKs).
func TestPricingAPI_RejectsBeforeDB(t *testing.T) {
	cases := []struct {
		name   string
		auth   func(context.Context) context.Context
		method string
		path   string
		body   string
		status int
		code   string
	}{
		{"no host", nil, http.MethodPut, pricingURL, validPrices, http.StatusUnauthorized, "unauthorized"},
		{"host id without role", hostNoRole, http.MethodPut, pricingURL, validPrices, http.StatusForbidden, "forbidden"},
		{"ctv cannot set prices", asCTV, http.MethodPut, pricingURL, validPrices, http.StatusForbidden, "forbidden"},
		{"ctv cannot read prices", asCTV, http.MethodGet, pricingURL, ``, http.StatusForbidden, "forbidden"},
		{"bad property id", asHost, http.MethodPut, "/api/properties/x/pricing", validPrices, http.StatusBadRequest, "invalid_property_id"},
		{"unknown field", asHost, http.MethodPut, pricingURL, `{"weekdayRate":1,"weekendRate":1,"depositPercent":10,"hostId":2}`, http.StatusBadRequest, "invalid_body"},
		{"rate 0", asHost, http.MethodPut, pricingURL, `{"weekdayRate":0,"weekendRate":1,"depositPercent":10}`, http.StatusUnprocessableEntity, "invalid_rate"},
		{"rate over 1e9", asHost, http.MethodPut, pricingURL, `{"weekdayRate":1,"weekendRate":1000000001,"depositPercent":10}`, http.StatusUnprocessableEntity, "invalid_rate"},
		{"percent 0", asHost, http.MethodPut, pricingURL, `{"weekdayRate":1,"weekendRate":1,"depositPercent":0}`, http.StatusUnprocessableEntity, "invalid_deposit_percent"},
		{"percent 101", asHost, http.MethodPut, pricingURL, `{"weekdayRate":1,"weekendRate":1,"depositPercent":101}`, http.StatusUnprocessableEntity, "invalid_deposit_percent"},
	}
	for _, c := range cases {
		p := newPHarness(t)
		if code, resp := p.do(t, c.auth, c.method, c.path, c.body); code != c.status || resp["error"] != c.code {
			t.Errorf("%s: got %d %v, want %d %s", c.name, code, resp, c.status, c.code)
		}
		p.verify(t)
	}
}

func TestPricingAPI_ForeignProperty404(t *testing.T) {
	for _, m := range []string{http.MethodPut, http.MethodGet} {
		p := newPHarness(t)
		p.expectProperty(false)
		p.mock.ExpectRollback()
		body := validPrices
		if m == http.MethodGet {
			body = ``
		}
		if code, resp := p.do(t, asHost, m, pricingURL, body); code != http.StatusNotFound || resp["error"] != "property_not_found" {
			t.Errorf("%s: got %d %v, want 404 property_not_found", m, code, resp)
		}
		p.verify(t)
	}
}

func TestGetPricing(t *testing.T) {
	p := newPHarness(t)
	p.expectProperty(true)
	p.mock.ExpectQuery(regexp.QuoteMeta(selectPricingSQL)).WithArgs(int64(101)).
		WillReturnRows(pgxmock.NewRows([]string{"weekday_rate", "weekend_rate", "deposit_percent", "updated_at"}).
			AddRow(int64(1_000_000), int64(1_250_000), int64(10), pNow.Add(-time.Hour)))
	p.mock.ExpectQuery(regexp.QuoteMeta(selectUpcomingOverridesSQL)).WithArgs(int64(101), "2026-10-26").
		WillReturnRows(pgxmock.NewRows([]string{"night", "rate"}).AddRow("2026-12-31", int64(3_000_000)))
	p.mock.ExpectCommit()

	code, resp := p.do(t, asHost, http.MethodGet, pricingURL, ``)
	pricing, _ := resp["pricing"].(map[string]any)
	overrides, _ := resp["overrides"].([]any)
	if code != http.StatusOK || pricing["weekendRate"] != float64(1_250_000) || len(overrides) != 1 {
		t.Fatalf("got %d %v", code, resp)
	}
	if o, _ := overrides[0].(map[string]any); o["night"] != "2026-12-31" || o["rate"] != float64(3_000_000) {
		t.Fatalf("override = %v", overrides[0])
	}
	p.verify(t)
}

// No pricing row yet -> 200 with pricing null (the admin UI shows an empty form).
func TestGetPricing_NotConfigured(t *testing.T) {
	p := newPHarness(t)
	p.expectProperty(true)
	p.mock.ExpectQuery(regexp.QuoteMeta(selectPricingSQL)).WithArgs(int64(101)).
		WillReturnRows(pgxmock.NewRows([]string{"weekday_rate", "weekend_rate", "deposit_percent", "updated_at"}))
	p.mock.ExpectQuery(regexp.QuoteMeta(selectUpcomingOverridesSQL)).WithArgs(int64(101), "2026-10-26").
		WillReturnRows(pgxmock.NewRows([]string{"night", "rate"}))
	p.mock.ExpectCommit()

	code, resp := p.do(t, asHost, http.MethodGet, pricingURL, ``)
	if v, present := resp["pricing"]; code != http.StatusOK || !present || v != nil {
		t.Fatalf("got %d %v, want pricing null", code, resp)
	}
	p.verify(t)
}
