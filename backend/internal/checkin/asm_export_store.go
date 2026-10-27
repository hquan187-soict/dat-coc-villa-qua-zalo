package checkin

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

// maxExportRows caps one export so a wide range cannot build an unbounded buffer in RAM.
const maxExportRows = 5000

// ErrExportTooLarge means the range holds more than maxExportRows checked-in guests. The export
// is refused instead of cut short: a residence report that silently drops guests is a false
// declaration. The Host exports a narrower range instead.
var ErrExportTooLarge = errors.New("asm export exceeds the row cap")

// Checked-in CONFIRMED stays whose check-in day is in [from,to]. The CCCD stays encrypted here;
// the handler decrypts in RAM. RLS scopes to the caller's tenant.
const selectCheckinsSQL = `SELECT b.guest_name, b.id_number_enc, b.guest_profile_enc,
  to_char(b.check_in, 'DD/MM/YYYY'), to_char(b.check_out, 'DD/MM/YYYY'), b.room_mask,
  p.name, COALESCE(p.address, '')
  FROM bookings b JOIN properties p ON p.id = b.property_id
  WHERE b.status = 'CONFIRMED' AND b.checked_in_at IS NOT NULL AND b.check_in >= $1::date AND b.check_in <= $2::date
  ORDER BY b.check_in, b.id
  LIMIT $3`

// exportRow is one checked-in guest with the CCCD and the ASM profile still encrypted. profileEnc
// is NULL for a manual check-in and for every row written before migration 014.
type exportRow struct {
	guestName    string
	idEnc        []byte
	profileEnc   []byte
	checkIn      string
	checkOut     string
	roomMask     int64
	propertyName string
	propertyAddr string
}

// ASMExportStore reads checked-in guests through tenant.WithHostTx.
type ASMExportStore struct {
	DB tenant.TxBeginner
}

func (s *ASMExportStore) CheckedIn(ctx context.Context, hostID int64, from, to string) ([]exportRow, error) {
	out := []exportRow{}
	err := tenant.WithHostTx(ctx, s.DB, hostID, func(ctx context.Context, tx pgx.Tx) error {
		// One row past the cap is enough to tell "exactly at the cap" from "more than the cap".
		rows, err := tx.Query(ctx, selectCheckinsSQL, from, to, maxExportRows+1)
		if err != nil {
			return fmt.Errorf("select checkins: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var r exportRow
			if err := rows.Scan(&r.guestName, &r.idEnc, &r.profileEnc, &r.checkIn, &r.checkOut,
				&r.roomMask, &r.propertyName, &r.propertyAddr); err != nil {
				return fmt.Errorf("scan checkin: %w", err)
			}
			out = append(out, r)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		if len(out) > maxExportRows {
			return ErrExportTooLarge
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("export checkins: %w", err)
	}
	return out, nil
}
