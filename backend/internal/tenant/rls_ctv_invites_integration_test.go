package tenant_test

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/members"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

const (
	countInvitesSQL       = `SELECT count(*) FROM ctv_invites`
	selectInviteHashesSQL = `SELECT code_sha256 FROM ctv_invites`
	expireInvitesSQL      = `UPDATE ctv_invites SET created_at = now() - interval '3 days', expires_at = now() - interval '1 day'`
	countActiveCTVSQL     = `SELECT count(*) FROM host_members WHERE user_id = $1 AND role = 'ctv' AND revoked_at IS NULL`
	selectMemberNameSQL   = `SELECT display_name FROM host_members WHERE user_id = $1`
)

var shownInvite = regexp.MustCompile(`^VI-[0-9A-HJKMNP-TV-Z]{5}-[0-9A-HJKMNP-TV-Z]{5}$`)

func TestInvites_HostCreatesCodeStoredOnlyAsHash(t *testing.T) {
	e := setupInviteIT(t)
	if code, out := e.call(t, ctvA1, http.MethodPost, "/api/ctv-invites"); code != http.StatusForbidden {
		t.Fatalf("ctv creating invite = %d %v", code, out)
	}
	code, out := e.call(t, hostAOwner, http.MethodPost, "/api/ctv-invites")
	shown, _ := out["code"].(string)
	exp, err := time.Parse(time.RFC3339Nano, func() string { s, _ := out["expiresAt"].(string); return s }())
	if code != http.StatusCreated || !shownInvite.MatchString(shown) || err != nil || time.Until(exp) < 47*time.Hour || time.Until(exp) > 48*time.Hour {
		t.Fatalf("create = %d %v (%v)", code, out, err)
	}
	canonical, _ := members.NormalizeInviteCode(shown)
	var hashes [][]byte
	if err := tenant.WithHostTx(context.Background(), e.pool, 1, func(ctx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(ctx, selectInviteHashesSQL)
		if err != nil {
			return err
		}
		var h []byte
		_, err = pgx.ForEachRow(rows, []any{&h}, func() error { hashes = append(hashes, h); return nil })
		return err
	}); err != nil {
		t.Fatalf("read hashes: %v", err)
	}
	if len(hashes) != 1 || !bytes.Equal(hashes[0], members.InviteCodeHash(canonical)) {
		t.Fatalf("stored hashes = %x", hashes)
	}
	if strings.Contains(e.logs.String(), canonical) || strings.Contains(e.logs.String(), shown) {
		t.Fatalf("invite code logged: %s", e.logs.String())
	}
}

func TestInvites_CapPerHostAndIsolation(t *testing.T) {
	e := setupInviteIT(t)
	for range members.MaxOpenInvites {
		e.newCode(t, hostAOwner)
	}
	if code, out := e.call(t, hostAOwner, http.MethodPost, "/api/ctv-invites"); code != http.StatusConflict || out["error"] != "too_many_invites" {
		t.Fatalf("21st invite = %d %v", code, out)
	}
	e.newCode(t, hostBOwner) // Host B has its own cap
	if n := e.countAs(t, 2, countInvitesSQL); n != 1 {
		t.Fatalf("host B sees %d invites; want only its own", n)
	}
	var n int
	if err := tenant.WithUserTx(context.Background(), e.pool, "5550001", func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, countInvitesSQL).Scan(&n)
	}); err != nil || n != 0 {
		t.Fatalf("user scope without invite hash sees %d invites (%v)", n, err)
	}
	e.exec(t, 1, expireInvitesSQL) // expired codes no longer count toward the cap
	e.newCode(t, hostAOwner)
}

func TestRedeem_OneUseOnlyAndSameErrorForEveryFailure(t *testing.T) {
	e := setupInviteIT(t)
	ctx := context.Background()
	canonical, _ := members.NormalizeInviteCode(e.newCode(t, hostAOwner))
	m, err := e.store.RedeemInvite(ctx, "5550001", canonical, "Lan")
	if err != nil || m != (members.Membership{HostID: 1, HostName: "Host A", Role: tenant.RoleCTV}) {
		t.Fatalf("redeem = %+v, %v", m, err)
	}
	if _, err := e.store.RedeemInvite(ctx, "5550002", canonical, "Minh"); !errors.Is(err, members.ErrInviteInvalid) {
		t.Fatalf("reuse err = %v", err)
	}
	if _, err := e.store.RedeemInvite(ctx, "5550002", "VI0000000000", "Minh"); !errors.Is(err, members.ErrInviteInvalid) {
		t.Fatalf("unknown code err = %v", err)
	}
	expired, _ := members.NormalizeInviteCode(e.newCode(t, hostAOwner))
	e.exec(t, 1, expireInvitesSQL)
	if _, err := e.store.RedeemInvite(ctx, "5550002", expired, "Minh"); !errors.Is(err, members.ErrInviteInvalid) {
		t.Fatalf("expired err = %v", err)
	}
	if n := e.countAs(t, 1, countActiveCTVSQL, "5550002"); n != 0 {
		t.Fatalf("failed redeems created %d memberships", n)
	}
}

func TestRedeem_ConcurrentSameCodeExactlyOneMember(t *testing.T) {
	e := setupInviteIT(t)
	canonical, _ := members.NormalizeInviteCode(e.newCode(t, hostAOwner))
	const n = 6
	var wg sync.WaitGroup
	errs := make([]error, n)
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = e.store.RedeemInvite(context.Background(), "u"+string(rune('a'+i)), canonical, "CTV")
		}()
	}
	wg.Wait()
	ok := 0
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case !errors.Is(err, members.ErrInviteInvalid):
			t.Fatalf("unexpected err: %v", err)
		}
	}
	if total := e.countAs(t, 1, `SELECT count(*) FROM host_members`); ok != 1 || total != 1 {
		t.Fatalf("successes = %d, members = %d; want 1/1", ok, total)
	}
}

// Already active (CTV or the Host itself) -> 409-class error and the code stays usable;
// a revoked CTV with a fresh code is reactivated under the new display name.
func TestRedeem_AlreadyMemberKeepsCodeAndRevokedRejoins(t *testing.T) {
	e := setupInviteIT(t)
	ctx := context.Background()
	e.exec(t, 1, insertMemberSQL, int64(1), "host_a", "Chu A", "host")
	e.exec(t, 1, insertMemberSQL, int64(1), "ctv_old", "Cu", "ctv")
	canonical, _ := members.NormalizeInviteCode(e.newCode(t, hostAOwner))
	for _, user := range []string{"host_a", "ctv_old"} {
		if _, err := e.store.RedeemInvite(ctx, user, canonical, "X"); !errors.Is(err, members.ErrAlreadyMember) {
			t.Fatalf("%s: err = %v", user, err)
		}
	}
	if code, _ := e.call(t, hostAOwner, http.MethodDelete, "/api/ctvs/ctv_old"); code != http.StatusNoContent {
		t.Fatalf("revoke = %d", code)
	}
	if _, err := e.store.RedeemInvite(ctx, "ctv_old", canonical, "Cu Moi"); err != nil {
		t.Fatalf("rejoin after revoke: %v", err)
	}
	var name string
	if err := tenant.WithHostTx(ctx, e.pool, 1, func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, selectMemberNameSQL, "ctv_old").Scan(&name)
	}); err != nil || name != "Cu Moi" || e.countAs(t, 1, countActiveCTVSQL, "ctv_old") != 1 {
		t.Fatalf("rejoined name=%q err=%v", name, err)
	}
}

func TestRevoke_HostOnlyOwnCTVsIdempotent(t *testing.T) {
	e := setupInviteIT(t)
	e.exec(t, 1, insertMemberSQL, int64(1), "ctv_a1", "Lan", "ctv")
	e.exec(t, 1, insertMemberSQL, int64(1), "host_a", "Chu A", "host")
	cases := []struct {
		who    caller
		path   string
		status int
	}{
		{ctvA2, "/api/ctvs/ctv_a1", http.StatusForbidden},
		{hostBOwner, "/api/ctvs/ctv_a1", http.StatusNotFound},
		{hostAOwner, "/api/ctvs/host_a", http.StatusNotFound},
		{hostAOwner, "/api/ctvs/nobody", http.StatusNotFound},
		{hostAOwner, "/api/ctvs/bad%20id", http.StatusBadRequest},
	}
	for _, c := range cases {
		if code, out := e.call(t, c.who, http.MethodDelete, c.path); code != c.status {
			t.Fatalf("%v %s = %d %v; want %d", c.who, c.path, code, out, c.status)
		}
	}
	if n := e.countAs(t, 1, countActiveCTVSQL, "ctv_a1"); n != 1 {
		t.Fatalf("ctv_a1 revoked by a refused call")
	}
	for range 2 {
		if code, _ := e.call(t, hostAOwner, http.MethodDelete, "/api/ctvs/ctv_a1"); code != http.StatusNoContent {
			t.Fatalf("revoke = %d", code)
		}
	}
	if got, err := members.NewMembershipStore(e.pool).ActiveMemberships(context.Background(), "ctv_a1"); err != nil || len(got) != 0 {
		t.Fatalf("revoked still active: %+v %v", got, err)
	}
	for _, id := range []string{"ctv_a1", "nobody", "host_a"} {
		if strings.Contains(e.logs.String(), id) {
			t.Fatalf("revoke logs carry user id %q: %s", id, e.logs.String())
		}
	}
	_, out := e.call(t, hostAOwner, http.MethodGet, "/api/ctvs")
	if list, _ := out["ctvs"].([]any); len(list) != 1 || list[0].(map[string]any)["revokedAt"] == nil {
		t.Fatalf("list after revoke = %v", out)
	}
}
