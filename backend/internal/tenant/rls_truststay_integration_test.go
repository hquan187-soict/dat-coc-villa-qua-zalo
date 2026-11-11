package tenant_test

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

const (
	revokeHostAccountsSQL = `UPDATE host_bank_accounts SET revoked_at = now()`
	expireHoldsSQL        = `UPDATE hold_locks SET soft_expires_at = now() - interval '2 minutes', hard_expires_at = now() - interval '1 minute' WHERE created_by IS NOT NULL`
)

func (e *trustIT) execHost(t *testing.T, host int64, sql string) {
	t.Helper()
	if err := tenant.WithHostTx(context.Background(), e.pool, host, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, sql)
		return err
	}); err != nil {
		t.Fatalf("exec as host %d: %v", host, err)
	}
}

func TestBadge_IssueIsIdempotentHostOnlyAndTenantScoped(t *testing.T) {
	e := setupTrustIT(t)
	code, tok := e.link(t, hostAOwner, http.MethodPost, "/api/properties/11/truststay-badge")
	if code != http.StatusOK || tok == "" {
		t.Fatalf("issue = %d", code)
	}
	if _, again := e.link(t, hostAOwner, http.MethodPost, "/api/properties/11/truststay-badge"); again != tok {
		t.Fatal("second issue returned a different token")
	}
	cases := []struct {
		c    caller
		path string
		want int
	}{
		{ctvA1, "/api/properties/11/truststay-badge", http.StatusForbidden},
		{hostBOwner, "/api/properties/11/truststay-badge", http.StatusNotFound},
		{hostAOwner, "/api/properties/999/truststay-badge", http.StatusNotFound},
	}
	for _, c := range cases {
		if code, _ := e.link(t, c.c, http.MethodPost, c.path); code != c.want {
			t.Errorf("%s %s = %d; want %d", c.c.sub, c.path, code, c.want)
		}
	}
	e.execHost(t, 2, revokeHostAccountsSQL)
	if code, out := e.call(t, hostBOwner, http.MethodPost, "/api/properties/22/truststay-badge", ""); code != http.StatusConflict || out["error"] != "no_verified_bank_account" {
		t.Fatalf("badge without verified STK = %d %v", code, out)
	}
}

func TestPublicBadge_ValidRevokedAndNoLeaks(t *testing.T) {
	e := setupTrustIT(t)
	_, tok := e.link(t, hostAOwner, http.MethodPost, "/api/properties/11/truststay-badge")
	code, out, raw := e.check(t, tok)
	banks, _ := out["banks"].([]any)
	if code != http.StatusOK || out["status"] != "valid" || out["kind"] != "badge" || out["propertyName"] != "Villa A" || out["hostName"] != "Host A" || len(banks) != 1 || out["hold"] != nil {
		t.Fatalf("valid badge = %d %v", code, out)
	}
	b, _ := banks[0].(map[string]any)
	if b["bin"] != "970436" || b["bankName"] != "Vietcombank" || b["accountNo"] != "111111" || b["accountName"] != "IT" || b["verifiedAt"] == nil {
		t.Fatalf("bank = %v", b)
	}
	for _, leak := range []string{"hid", "host_id", "hostId", "created_by", "createdBy", "Guest", "sha256"} {
		if strings.Contains(raw, leak) {
			t.Fatalf("public body leaks %q: %s", leak, raw)
		}
	}
	if code, _ := e.call(t, hostAOwner, http.MethodDelete, "/api/properties/11/truststay-badge", ""); code != http.StatusNoContent {
		t.Fatalf("revoke badge = %d", code)
	}
	if _, out, _ := e.check(t, tok); out["status"] != "revoked" || len(out["banks"].([]any)) != 0 {
		t.Fatalf("revoked badge = %v", out)
	}
	_, fresh := e.link(t, hostAOwner, http.MethodPost, "/api/properties/11/truststay-badge")
	if fresh == tok {
		t.Fatal("re-issue after revoke reused the revoked token")
	}
	if _, out, _ := e.check(t, fresh); out["status"] != "valid" {
		t.Fatalf("fresh badge = %v", out)
	}
	e.execHost(t, 1, revokeHostAccountsSQL) // No verified STK left -> revoked
	if _, out, _ := e.check(t, fresh); out["status"] != "revoked" {
		t.Fatalf("badge after STK revoke = %v", out)
	}
	if strings.Contains(e.logs.String(), fresh) || strings.Contains(e.logs.String(), tok) {
		t.Fatal("token logged")
	}
}

func TestPublic_InvalidTokensAreOneAnswerAndRateLimited(t *testing.T) {
	e := setupTrustIT(t)
	_, tok := e.link(t, hostAOwner, http.MethodPost, "/api/properties/11/truststay-badge")
	// Flip the FIRST signature char to a different one: a fixed "AA" suffix equals the real
	// signature tail in ~1/16 runs, which made this test flaky (tampered == original -> 200).
	sig := strings.LastIndex(tok, ".") + 1
	flip := byte('A')
	if tok[sig] == 'A' {
		flip = 'B'
	}
	tampered := tok[:sig] + string(flip) + tok[sig+1:]
	for _, bad := range []string{tampered, "x", strings.Repeat("a", 600)} {
		if code, out, _ := e.check(t, bad); code != http.StatusNotFound || out["error"] != "not_found" || len(out) != 1 {
			t.Fatalf("bad token = %d %v", code, out)
		}
	}
	for i := 4; i <= 60; i++ {
		e.check(t, tok)
	}
	if code, out, _ := e.check(t, tok); code != http.StatusTooManyRequests || out["error"] != "rate_limited" {
		t.Fatalf("61st = %d %v", code, out)
	}
}

// Ticket: CTV gets one only for a hold they created; the public view shows ref, remaining
// amount and pay-before; past the payable window it is expired with no payment details.
func TestHoldTicket_OwnerOnlyValidThenExpired(t *testing.T) {
	e := setupTrustIT(t)
	code, created := e.call(t, ctvA1, http.MethodPost, "/api/holds", holdBody(11, 3, vnDay(70), vnDay(72)))
	if code != http.StatusCreated {
		t.Fatalf("create hold: %d %v", code, created)
	}
	path := "/api/holds/" + strconv.FormatInt(int64(created["holdId"].(float64)), 10) + "/truststay"
	for _, c := range []struct {
		c    caller
		want int
	}{{ctvA2, http.StatusNotFound}, {hostBOwner, http.StatusNotFound}, {hostAOwner, http.StatusOK}} {
		if code, _ := e.link(t, c.c, http.MethodGet, path); code != c.want {
			t.Errorf("%s: %d; want %d", c.c.sub, code, c.want)
		}
	}
	code, tok := e.link(t, ctvA1, http.MethodGet, path)
	if code != http.StatusOK {
		t.Fatalf("ctv ticket = %d", code)
	}
	_, out, raw := e.check(t, tok)
	hold, _ := out["hold"].(map[string]any)
	if out["status"] != "valid" || out["kind"] != "hold" || hold["paymentRef"] != created["paymentRef"] || hold["amount"] != created["amount"] || hold["payBefore"] == nil {
		t.Fatalf("valid ticket = %v", out)
	}
	if strings.Contains(raw, "Guest") || strings.Contains(raw, "guest") {
		t.Fatalf("ticket leaks guest: %s", raw)
	}
	e.execHost(t, 1, expireHoldsSQL)
	if _, out, _ := e.check(t, tok); out["status"] != "expired" || out["hold"] != nil || len(out["banks"].([]any)) != 0 {
		t.Fatalf("expired ticket = %v", out)
	}
	if code, out := e.call(t, ctvA1, http.MethodGet, path, ""); code != http.StatusConflict || out["error"] != "hold_not_payable" {
		t.Fatalf("ticket for expired hold = %d %v", code, out)
	}
}
