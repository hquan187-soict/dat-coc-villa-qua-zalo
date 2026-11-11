package tenant_test

import (
	"context"
	"errors"
	"testing"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/auth"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

// Web session store has no RLS (token lookup before host is known): the app-role pool is enough.
func TestWebSession_CreateRotateReuseRevoke(t *testing.T) {
	pool := tenant.SetupRLSForTest(t).AppPool(t, 4)
	store := auth.NewWebSessionStore(pool)
	ctx := context.Background()

	s, err := store.Create(ctx, 1, "host_user_a")
	if err != nil || s.Token == "" || s.HostID != 1 || s.UserID != "host_user_a" {
		t.Fatalf("create = %+v, %v", s, err)
	}

	// Rotate: a fresh token, same identity; the old token is now spent.
	s2, err := store.Rotate(ctx, s.Token)
	if err != nil || s2.Token == s.Token || s2.HostID != 1 || s2.UserID != "host_user_a" {
		t.Fatalf("rotate = %+v, %v", s2, err)
	}

	// Reusing the old (rotated) token is theft: it fails AND revokes the whole chain, so the
	// current token stops working too.
	if _, err := store.Rotate(ctx, s.Token); !errors.Is(err, auth.ErrReuseDetected) {
		t.Fatalf("reuse err = %v", err)
	}
	if _, err := store.Rotate(ctx, s2.Token); !errors.Is(err, auth.ErrSessionInvalid) {
		t.Fatalf("after chain revoke, current token err = %v", err)
	}

	// Unknown and revoked tokens are invalid, not reuse.
	if _, err := store.Rotate(ctx, "never-issued"); !errors.Is(err, auth.ErrSessionInvalid) {
		t.Fatalf("unknown token err = %v", err)
	}

	// A fresh chain, then logout revokes it.
	s3, err := store.Create(ctx, 1, "host_user_a")
	if err != nil {
		t.Fatalf("create 2: %v", err)
	}
	if _, err := store.Revoke(ctx, s3.Token); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	if _, err := store.Rotate(ctx, s3.Token); !errors.Is(err, auth.ErrSessionInvalid) {
		t.Fatalf("rotate after revoke err = %v", err)
	}
}

// Only the SHA-256 is stored; the plaintext token never hits the table.
func TestWebSession_StoresOnlyHash(t *testing.T) {
	pool := tenant.SetupRLSForTest(t).AppPool(t, 2)
	s, err := auth.NewWebSessionStore(pool).Create(context.Background(), 2, "host_b")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	var n int
	if err := pool.QueryRow(context.Background(),
		`SELECT count(*) FROM web_sessions WHERE encode(token_sha256,'hex') LIKE '%' || $1 || '%'`, s.Token).Scan(&n); err != nil {
		t.Fatalf("query: %v", err)
	}
	if n != 0 {
		t.Fatal("plaintext token found in table")
	}
}
