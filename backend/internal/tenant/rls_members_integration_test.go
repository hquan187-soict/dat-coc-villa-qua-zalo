package tenant_test

import (
	"context"
	"net/http"
	"testing"
)

const insertMemberSQL = `INSERT INTO host_members (host_id, user_id, display_name, role) VALUES ($1, $2, $3, $4)`

const selectMemberTableFlagsSQL = `SELECT relrowsecurity, relforcerowsecurity FROM pg_class WHERE relname = 'host_members'`

func TestMembers_HostListsOwnCTVsOnly(t *testing.T) {
	e := setupWeek4IT(t)
	e.execAs(t, 1, insertMemberSQL, int64(1), "ctv_a1", "Lan", "ctv")
	e.execAs(t, 1, insertMemberSQL, int64(1), "host_a", "Chu A", "host")
	e.execAs(t, 2, insertMemberSQL, int64(2), "ctv_b1", "Minh", "ctv")
	code, resp := e.call(t, hostAOwner, http.MethodGet, "/api/ctvs", "")
	list, _ := resp["ctvs"].([]any)
	if code != http.StatusOK || len(list) != 1 {
		t.Fatalf("ctvs: %d %v", code, resp)
	}
	m, _ := list[0].(map[string]any)
	if m["userId"] != "ctv_a1" || m["displayName"] != "Lan" || m["role"] != "ctv" || m["revokedAt"] != nil || m["createdAt"] == nil {
		t.Fatalf("member = %v", m)
	}
	if code, _ := e.call(t, ctvA1, http.MethodGet, "/api/ctvs", ""); code != http.StatusForbidden {
		t.Fatalf("ctv listing members: %d", code)
	}
}

// Host A cannot write a member row for host B (RLS WITH CHECK via USING).
func TestMembers_CrossHostInsertRefused(t *testing.T) {
	e := setupWeek4IT(t)
	var force, enabled bool
	if err := e.pool.QueryRow(context.Background(), selectMemberTableFlagsSQL).Scan(&enabled, &force); err != nil || !enabled || !force {
		t.Fatalf("host_members RLS enabled=%v force=%v err=%v", enabled, force, err)
	}
	err := execAs(context.Background(), e.itEnv, 1, insertMemberSQL, int64(2), "ctv_x", "X", "ctv")
	if sqlState(err) != "42501" {
		t.Fatalf("cross-host member insert err = %v; want 42501", err)
	}
}
