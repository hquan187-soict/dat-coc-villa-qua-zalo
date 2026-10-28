package payment

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
)

// IdempotencyKeyHeader lets a client retry POST /api/holds safely (IETF httpapi draft).
const IdempotencyKeyHeader = "Idempotency-Key"

const idempotentReplayedHeader = "Idempotent-Replayed"

var ErrIdempotencyKeyReused = errors.New("idempotency key already used with a different payload")

var clientKeyPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{8,64}$`)

// Txn-scoped advisory lock on (host, key): a concurrent retry waits for the first request to
// commit, then sees its hold and replays. Never reaches Redis, so it can never release the
// first request's lock the way a unique_violation + compensating Release could.
const holdKeyLockSQL = `SELECT pg_advisory_xact_lock($1)`

// RLS scopes the lookup to the current Host (UNIQUE (host_id, client_idempotency_key)).
const selectHoldByClientKeySQL = `SELECT id, payment_ref, status, required_amount, received_amount, total_amount, soft_expires_at, hard_expires_at, request_hash FROM hold_locks WHERE client_idempotency_key = $1`

func validClientKey(key string) bool { return clientKeyPattern.MatchString(key) }

// holdKeyLockID derives a stable 64-bit advisory lock id from (host, key).
func holdKeyLockID(hostID int64, key string) int64 {
	sum := sha256.Sum256([]byte("villasync:hold-idem:" + strconv.FormatInt(hostID, 10) + ":" + key))
	return int64(binary.BigEndian.Uint64(sum[:8]))
}

// holdRequestHash fingerprints the normalized client input: rooms as a mask (order-free),
// trimmed guest name. Nights derive from the dates; the deposit is quoted server-side, so a
// price change between retries never turns a genuine retry into a 422. The creator is part of
// the fingerprint: another CTV reusing a key gets 422, never a replay of someone else's hold.
func holdRequestHash(p HoldParams) []byte {
	canon := strconv.FormatInt(p.PropertyID, 10) + "|" + strconv.FormatUint(p.RoomMask, 10) + "|" +
		p.CheckIn + "|" + p.CheckOut + "|" + p.GuestName + "|" + strconv.FormatInt(p.BankAccountID, 10) +
		"|" + p.CreatedBy
	sum := sha256.Sum256([]byte(canon))
	return sum[:]
}

// lookupKeyedHold takes the (host, key) lock, then returns the hold already created with key.
func lookupKeyedHold(ctx context.Context, tx pgx.Tx, hostID int64, key string) (keyedHold, bool, error) {
	if _, err := tx.Exec(ctx, holdKeyLockSQL, holdKeyLockID(hostID, key)); err != nil {
		return keyedHold{}, false, fmt.Errorf("lock idempotency key: %w", err)
	}
	var h keyedHold
	err := tx.QueryRow(ctx, selectHoldByClientKeySQL, key).Scan(&h.id, &h.ref, &h.status, &h.required,
		&h.received, &h.total, &h.softExpiresAt, &h.hardExpiresAt, &h.requestHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return keyedHold{}, false, nil
	}
	if err != nil {
		return keyedHold{}, false, fmt.Errorf("select hold by idempotency key: %w", err)
	}
	return h, true, nil
}

type keyedHold struct {
	id                           int64
	ref, status                  string
	required, received, total    int64
	softExpiresAt, hardExpiresAt time.Time
	requestHash                  []byte
}

// replayHold answers a retry with the existing hold. Only while it is still payable (ACTIVE,
// before soft TTL); the QR asks for what is still owed so a retry can never cause overpayment.
func replayHold(ctx context.Context, tx pgx.Tx, p HoldParams, h keyedHold, now time.Time) (HoldPaymentQR, error) {
	if !bytes.Equal(h.requestHash, holdRequestHash(p)) {
		return HoldPaymentQR{}, ErrIdempotencyKeyReused
	}
	owed := h.required - h.received
	if h.status != holdStatusActive || !now.Before(h.softExpiresAt) || owed <= 0 {
		return HoldPaymentQR{}, ErrHoldNotPayable
	}
	qr, err := selectVerifiedAccount(ctx, tx, p.BankAccountID)
	if err != nil {
		return HoldPaymentQR{}, err
	}
	qr.Amount, qr.Ref = owed, h.ref
	out := HoldPaymentQR{HoldID: h.id, PaymentRef: h.ref, Amount: owed, TotalAmount: h.total,
		SoftExpiresAt: h.softExpiresAt, HardExpiresAt: h.hardExpiresAt}
	if out.QR, err = BuildVietQR(qr); err != nil {
		return HoldPaymentQR{}, fmt.Errorf("build vietqr: %w", err)
	}
	return out, nil
}
