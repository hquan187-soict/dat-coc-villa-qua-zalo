package payment

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"
)

// Execer is the subset of pgx (Pool/Conn/Tx) needed for idempotent inserts.
type Execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// INSERT-first dedupe: UNIQUE(event_id) + ON CONFLICT DO NOTHING -> 0 rows means already seen.
const insertWebhookEventSQL = `
INSERT INTO webhook_events (provider, event_id, payload_hash, status)
VALUES ($1, $2, $3, 'RECEIVED')
ON CONFLICT (event_id) DO NOTHING`

// PayloadHash returns the SHA-256 hex of a raw webhook body for audit without storing the body.
func PayloadHash(rawBody []byte) string {
	sum := sha256.Sum256(rawBody)
	return hex.EncodeToString(sum[:])
}

// RecordWebhookEvent claims eventID atomically. ErrDuplicateWebhook means a prior delivery
// already owns it -> caller returns 200 and skips reprocessing. Raw body is hashed, never stored/logged.
func RecordWebhookEvent(ctx context.Context, db Execer, provider, eventID string, rawBody []byte) error {
	tag, err := db.Exec(ctx, insertWebhookEventSQL, provider, eventID, PayloadHash(rawBody))
	if err != nil {
		return fmt.Errorf("record webhook event: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrDuplicateWebhook
	}
	return nil
}
