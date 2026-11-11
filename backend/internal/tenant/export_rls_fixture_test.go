package tenant

import (
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Exposes the real-Postgres RLS fixture to package tenant_test, whose integration tests may
// import packages (payment, booking) that themselves import tenant.

// RLSEnv is the migrated + seeded test database (hosts 1/2, properties 11/22).
type RLSEnv = rlsEnv

// SetupRLSForTest skips without TEST_DATABASE_URL, else builds a fresh fixture DB.
func SetupRLSForTest(t *testing.T) *RLSEnv {
	t.Helper()
	return setupRLS(t)
}

// AppPool connects as the NOSUPERUSER NOBYPASSRLS app role, so every RLS policy applies.
func (e *rlsEnv) AppPool(t *testing.T, maxConns int32) *pgxpool.Pool {
	t.Helper()
	return e.pool(t, setRoleAppSQL, maxConns)
}

// OwnerPool connects as the schema owner (used by ops-level seeding such as payos_channels).
func (e *rlsEnv) OwnerPool(t *testing.T, maxConns int32) *pgxpool.Pool {
	t.Helper()
	return e.pool(t, setRoleOwnerSQL, maxConns)
}
