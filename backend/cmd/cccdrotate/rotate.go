package main

import (
	"bytes"
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/cccdvault"
)

// SQL is constant and parameterized; the cursor keeps the scan resumable and the batch bounds
// memory. Only rows with a stored CCCD are visited — guest_profile_enc (migration 014) is written
// by the same check-in, so it never exists without a CCCD. The guarded UPDATEs live in
// rotate_guarded_update.go.
const (
	selectBatchSQL = `SELECT id, id_number_enc, guest_profile_enc, id_number_hmac FROM bookings
WHERE id_number_enc IS NOT NULL AND id > $1
ORDER BY id LIMIT $2`
	defaultBatchLimit = 500
)

// rotateDB is the subset of pgxpool.Pool the rotation needs; satisfied by pgxmock too.
type rotateDB interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// Rotator re-encrypts id_number_enc from the current key/version to the next, in batches.
// It must run as a role that reads every booking (owner/superuser), not the RLS-scoped app role.
type Rotator struct {
	db     rotateDB
	cur    *cccdvault.Vault // current key -> decrypts existing rows
	next   *cccdvault.Vault // next key -> encrypts (and, with reHMAC, re-indexes)
	batch  int
	reHMAC bool // also recompute id_number_hmac (only when CCCD_HMAC_KEY changed)
}

// Result reports outcome counts only; never a CCCD or row identity beyond totals.
type Result struct {
	Scanned    int
	Rotated    int
	Skipped    int // already on the next version (idempotent re-run)
	Conflicted int // changed between read and write; left untouched, the next run rotates it
}

type encRow struct {
	id      int64
	blob    []byte
	profile []byte // sealed ASM profile; NULL for manual check-ins and pre-014 rows
	hmac    []byte
}

// Run walks every CCCD-bearing booking once. A row already openable by the next vault is skipped
// (idempotent); otherwise it is decrypted in RAM with the current key and re-encrypted with the
// next key. Plaintext is never logged or returned.
func (r *Rotator) Run(ctx context.Context) (Result, error) {
	var res Result
	cursor := int64(0)
	for {
		rows, err := r.fetch(ctx, cursor)
		if err != nil {
			return res, err
		}
		if len(rows) == 0 {
			return res, nil
		}
		for _, row := range rows {
			cursor = row.id
			res.Scanned++
			got, err := r.rotateOne(ctx, row)
			if err != nil {
				return res, err
			}
			switch got {
			case rotated:
				res.Rotated++
			case conflicted:
				res.Conflicted++
			default:
				res.Skipped++
			}
		}
	}
}

func (r *Rotator) fetch(ctx context.Context, cursor int64) ([]encRow, error) {
	rows, err := r.db.Query(ctx, selectBatchSQL, cursor, r.batch)
	if err != nil {
		return nil, fmt.Errorf("select batch: %w", err)
	}
	defer rows.Close()
	out := make([]encRow, 0, r.batch)
	for rows.Next() {
		var e encRow
		if err := rows.Scan(&e.id, &e.blob, &e.profile, &e.hmac); err != nil {
			return nil, fmt.Errorf("scan row: %w", err)
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate batch: %w", err)
	}
	return out, nil
}

// rotateOne reports whether the row was re-written, was already on the next version, or changed
// under us. Errors never include the CCCD or a profile field; a blob that neither key can open is
// a hard stop. Every write carries the ciphertexts that were READ as its guard.
func (r *Rotator) rotateOne(ctx context.Context, row encRow) (outcome, error) {
	newProfile, profileRotated, err := r.rotateProfile(row)
	if err != nil {
		return skipped, err
	}
	if id, err := r.next.Decrypt(row.blob); err == nil {
		// The CCCD is already on the next version. When reHMAC is enabled, still ensure id_number_hmac
		// matches the next HMAC key; otherwise only a trailing profile triggers an UPDATE.
		if r.reHMAC {
			nextHMAC, idxErr := r.next.BlindIndex(id)
			if idxErr != nil {
				return skipped, fmt.Errorf("booking %d: re-index failed", row.id)
			}
			if !bytes.Equal(row.hmac, nextHMAC) {
				return r.write(ctx, updateEncHMACSQL, row.blob, newProfile, nextHMAC, row.id, row.blob, row.profile)
			}
		}
		if !profileRotated {
			return skipped, nil
		}
		return r.write(ctx, updateEncSQL, row.blob, newProfile, row.id, row.blob, row.profile)
	}
	cccd, err := r.cur.Decrypt(row.blob)
	if err != nil {
		return skipped, fmt.Errorf("booking %d: ciphertext opens under neither current nor next key", row.id)
	}
	newBlob, err := r.next.Encrypt(cccd)
	if err != nil {
		return skipped, fmt.Errorf("booking %d: re-encrypt failed", row.id)
	}
	if r.reHMAC {
		idx, idxErr := r.next.BlindIndex(cccd)
		if idxErr != nil {
			return skipped, fmt.Errorf("booking %d: re-index failed", row.id)
		}
		return r.write(ctx, updateEncHMACSQL, newBlob, newProfile, idx, row.id, row.blob, row.profile)
	}
	return r.write(ctx, updateEncSQL, newBlob, newProfile, row.id, row.blob, row.profile)
}

// rotateProfile re-seals guest_profile_enc under the next key. It returns the blob to store — the
// row's own blob when there is nothing to do, so an UPDATE never blanks a profile it did not
// rotate — and whether that blob changed. Plaintext is wiped on every path.
func (r *Rotator) rotateProfile(row encRow) ([]byte, bool, error) {
	if len(row.profile) == 0 {
		return nil, false, nil
	}
	if pt, err := r.next.OpenProfile(row.profile); err == nil {
		clear(pt)
		return row.profile, false, nil // already rotated
	}
	pt, err := r.cur.OpenProfile(row.profile)
	if err != nil {
		return nil, false, fmt.Errorf("booking %d: profile opens under neither current nor next key", row.id)
	}
	defer clear(pt)
	blob, err := r.next.SealProfile(pt)
	if err != nil {
		return nil, false, fmt.Errorf("booking %d: profile re-seal failed", row.id)
	}
	return blob, true, nil
}
