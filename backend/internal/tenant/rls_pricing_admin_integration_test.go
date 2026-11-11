package tenant_test

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/pricing"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

// adminCall hits the pricing admin API as host (RoleHost) on the real DB.
func adminCall(t *testing.T, e *itEnv, host int64, method, path, body string) (int, map[string]any) {
	t.Helper()
	mux := http.NewServeMux()
	pricing.NewHandler(e.pool, slog.New(slog.NewTextHandler(io.Discard, nil))).Register(mux)
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(tenant.WithRole(tenant.WithHostID(req.Context(), host), tenant.RoleHost))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	resp := map[string]any{}
	if rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode admin response: %v", err)
		}
	}
	return rec.Code, resp
}

// Host sets a new flat price -> the next hold's deposit is quoted from it.
func TestPricingAdmin_NewPriceDrivesQuote(t *testing.T) {
	e := setupPaymentIT(t)
	seedBankAccount(t, e, 1, "970436", "111111", true)
	if code, resp := adminCall(t, e, 1, http.MethodPut, "/api/properties/11/pricing",
		`{"weekdayRate":3000000,"weekendRate":3000000,"depositPercent":20}`); code != http.StatusOK {
		t.Fatalf("set pricing: %d %v", code, resp)
	}
	// 1 room x 2 nights x 3,000,000 = 6,000,000; 20% = 1,200,000.
	if code, resp := createHold(t, e, 1, 11); code != http.StatusCreated ||
		resp["totalAmount"] != float64(6_000_000) || resp["amount"] != float64(1_200_000) {
		t.Fatalf("create hold: %d %v", code, resp)
	}
}

// Batch override on the first night shows up in GET and in the quote; DELETE removes it.
func TestPricingAdmin_OverrideLifecycle(t *testing.T) {
	e := setupPaymentIT(t)
	seedBankAccount(t, e, 1, "970436", "111111", true)
	in, _, _ := holdDates()
	if code, resp := adminCall(t, e, 1, http.MethodPut, "/api/properties/11/rate-overrides",
		`{"overrides":[{"night":"`+in+`","rate":5000000}]}`); code != http.StatusOK || resp["upserted"] != float64(1) {
		t.Fatalf("put overrides: %d %v", code, resp)
	}
	// 5,000,000 (override) + 2,000,000 (seeded flat) = 7,000,000; 10% = 700,000.
	if code, resp := createHold(t, e, 1, 11); code != http.StatusCreated || resp["totalAmount"] != float64(7_000_000) {
		t.Fatalf("create hold: %d %v", code, resp)
	}
	if code, _ := adminCall(t, e, 1, http.MethodDelete, "/api/properties/11/rate-overrides/"+in, ``); code != http.StatusNoContent {
		t.Fatalf("delete override: %d", code)
	}
	code, resp := adminCall(t, e, 1, http.MethodGet, "/api/properties/11/pricing", ``)
	if overrides, _ := resp["overrides"].([]any); code != http.StatusOK || len(overrides) != 0 {
		t.Fatalf("get after delete: %d %v", code, resp)
	}
}

// Host A writing prices on host B's property 22 -> 404; B's price is untouched.
func TestPricingAdmin_ForeignProperty404(t *testing.T) {
	e := setupPaymentIT(t)
	in, _, _ := holdDates()
	for path, body := range map[string]string{
		"/api/properties/22/pricing":        `{"weekdayRate":1,"weekendRate":1,"depositPercent":1}`,
		"/api/properties/22/rate-overrides": `{"overrides":[{"night":"` + in + `","rate":1}]}`,
	} {
		if code, resp := adminCall(t, e, 1, http.MethodPut, path, body); code != http.StatusNotFound || resp["error"] != "property_not_found" {
			t.Errorf("%s: %d %v, want 404 property_not_found", path, code, resp)
		}
	}
	code, resp := adminCall(t, e, 2, http.MethodGet, "/api/properties/22/pricing", ``)
	p, _ := resp["pricing"].(map[string]any)
	overrides, _ := resp["overrides"].([]any)
	if code != http.StatusOK || p["weekdayRate"] != float64(2_000_000) || p["depositPercent"] != float64(10) || len(overrides) != 0 {
		t.Fatalf("host B pricing changed: %d %v", code, resp)
	}
}
