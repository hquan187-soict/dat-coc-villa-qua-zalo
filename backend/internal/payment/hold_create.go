package payment

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math/bits"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/booking"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/holdlock"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/inventory"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

var (
	ErrPropertyNotFound    = errors.New("property not found for host")
	ErrRoomsNotAvailable   = errors.New("requested rooms are not sellable or already booked")
	errPaymentRefExhausted = errors.New("payment ref collided on every attempt")
)

const (
	paymentRefAttempts   = 3
	idempotencyKeyBytes  = 16
	releaseOnFailTimeout = 5 * time.Second
)

// RLS: another Host's property is invisible -> ErrPropertyNotFound before Redis is touched
// (Redis hold keys carry no tenant, so this check is what stops cross-host locking).
// Occupancy comes from bookings on the requested nights (booking.BookedMask), not a global mask.
const selectPropertyAllowedSQL = `SELECT allowed_mask FROM properties WHERE id = $1 FOR KEY SHARE`

// ON CONFLICT on payment_ref only: a 40-bit ref collision returns no row -> retry with a new ref
// in the same txn (a raised unique_violation would abort it). $12/$13 = client key + request
// hash, NULL without an Idempotency-Key header. $11/$12 = quoted deposit / stay total.
// $15 = creator (JWT sub), NULL when the caller has none.
const insertHoldSQL = `INSERT INTO hold_locks (property_id, host_id, room_mask, check_in, check_out, soft_expires_at, hard_expires_at, idempotency_key, guest_name, payment_ref, required_amount, total_amount, client_idempotency_key, request_hash, created_by) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15) ON CONFLICT (payment_ref) DO NOTHING RETURNING id`

// HoldLocker is satisfied by *holdlock.DualTTLLocker.
type HoldLocker interface {
	Acquire(ctx context.Context, propertyID int64, roomMask uint64, nights []string, idempotencyKey string) error
	HoldReleaser
}

// CreateHold, in one Host txn: [clientKey: advisory lock + replay an existing hold] ->
// property (RLS) + availability -> server-side quote (property_pricing) -> verified account
// -> Redis Acquire (Lua, all nights) ->
// INSERT hold with a fresh payment ref -> deposit VietQR. replayed=true means no new hold.
// Any failure after Acquire releases the Redis hold; release errors are joined, not dropped.
func CreateHold(ctx context.Context, db tenant.TxBeginner, locker HoldLocker, rnd io.Reader,
	hostID int64, p HoldParams, clientKey string, now time.Time) (out HoldPaymentQR, replayed bool, err error) {
	idem, err := randomHex(rnd, idempotencyKeyBytes)
	if err != nil {
		return HoldPaymentQR{}, false, err
	}
	var keyArg, hashArg any // NULL unless the client sent an Idempotency-Key
	if clientKey != "" {
		keyArg, hashArg = clientKey, holdRequestHash(p)
	}
	acquired := false
	defer func() {
		if err == nil || !acquired {
			return
		}
		relCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), releaseOnFailTimeout)
		defer cancel()
		if relErr := locker.Release(relCtx, p.PropertyID, p.RoomMask, p.Nights, idem); relErr != nil {
			err = errors.Join(err, fmt.Errorf("compensating release: %w", relErr))
		}
	}()

	out = HoldPaymentQR{SoftExpiresAt: now.Add(holdlock.SoftTTL), HardExpiresAt: now.Add(holdlock.HardTTL)}
	err = tenant.WithHostTx(ctx, db, hostID, func(ctx context.Context, tx pgx.Tx) error {
		if clientKey != "" {
			prior, found, err := lookupKeyedHold(ctx, tx, hostID, clientKey)
			if err != nil {
				return err
			}
			if found {
				replayed = true
				out, err = replayHold(ctx, tx, p, prior, now)
				return err
			}
		}
		if err := checkRoomsSellable(ctx, tx, p); err != nil {
			return err
		}
		pricing, err := loadStayPricing(ctx, tx, p.PropertyID, p.CheckIn, p.CheckOut)
		if err != nil {
			return err
		}
		quote, err := QuoteStay(pricing, p.CheckIn, len(p.Nights), bits.OnesCount64(p.RoomMask))
		if err != nil {
			return err
		}
		out.Amount, out.TotalAmount = quote.Deposit, quote.Total
		qr, err := selectVerifiedAccount(ctx, tx, p.BankAccountID)
		if err != nil {
			return err
		}
		if err := locker.Acquire(ctx, p.PropertyID, p.RoomMask, p.Nights, idem); err != nil {
			return err
		}
		acquired = true
		if out.HoldID, out.PaymentRef, err = insertHold(ctx, tx, rnd, hostID, p, idem, out, keyArg, hashArg); err != nil {
			return err
		}
		qr.Amount, qr.Ref = out.Amount, out.PaymentRef
		if out.QR, err = BuildVietQR(qr); err != nil {
			return fmt.Errorf("build vietqr: %w", err)
		}
		return nil
	})
	if err != nil {
		return HoldPaymentQR{}, false, err
	}
	return out, replayed, nil
}

func checkRoomsSellable(ctx context.Context, tx pgx.Tx, p HoldParams) error {
	var allowed int64
	err := tx.QueryRow(ctx, selectPropertyAllowedSQL, p.PropertyID).Scan(&allowed)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrPropertyNotFound
	}
	if err != nil {
		return fmt.Errorf("select property: %w", err)
	}
	booked, err := booking.BookedMask(ctx, tx, p.PropertyID, p.CheckIn, p.CheckOut)
	if err != nil {
		return err
	}
	available := inventory.AvailableMask(inventory.Property{AllowedMask: uint64(allowed), OccupiedMask: booked})
	if p.RoomMask&available != p.RoomMask {
		return ErrRoomsNotAvailable
	}
	return nil
}

// insertHold stores the hold; ttl carries the expiry times and the quoted deposit/total.
func insertHold(ctx context.Context, tx pgx.Tx, rnd io.Reader, hostID int64, p HoldParams, idem string,
	ttl HoldPaymentQR, keyArg, hashArg any) (int64, string, error) {
	for range paymentRefAttempts {
		ref, err := NewPaymentRef(rnd)
		if err != nil {
			return 0, "", err
		}
		var id int64
		err = tx.QueryRow(ctx, insertHoldSQL, p.PropertyID, hostID, int64(p.RoomMask), p.CheckIn, p.CheckOut,
			ttl.SoftExpiresAt, ttl.HardExpiresAt, idem, p.GuestName, ref, ttl.Amount, ttl.TotalAmount, keyArg, hashArg,
			createdByArg(p.CreatedBy)).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return 0, "", fmt.Errorf("insert hold: %w", err)
		}
		return id, ref, nil
	}
	return 0, "", errPaymentRefExhausted
}

// createdByArg stores NULL rather than "" for callers without a subject.
func createdByArg(sub string) any {
	if sub == "" {
		return nil
	}
	return sub
}

func randomHex(rnd io.Reader, n int) (string, error) {
	buf := make([]byte, n)
	if _, err := io.ReadFull(rnd, buf); err != nil {
		return "", fmt.Errorf("idempotency key entropy: %w", err)
	}
	return hex.EncodeToString(buf), nil
}
