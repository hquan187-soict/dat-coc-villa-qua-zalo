package payment

import (
	"strings"
	"time"

	"github.com/your-username/villasync-truststay/backend/internal/checkin"
)

const (
	maxHoldNights     = 30
	maxDepositAmount  = 9_999_999_999_999 // Tag 54 holds at most 13 digits
	maxRoomIndex      = 63                // 64-bit room bitmask
	maxCreateHoldBody = 1 << 10
)

// createHoldRequest is the ONLY accepted shape. Rooms are indexes, not a uint64 mask: JS numbers
// lose precision above 2^53. No bank fields: the QR target is the Host's verified account.
type createHoldRequest struct {
	PropertyID    int64  `json:"propertyId"`
	Rooms         []int  `json:"rooms"`
	CheckIn       string `json:"checkIn"`
	CheckOut      string `json:"checkOut"`
	GuestName     string `json:"guestName"`
	DepositAmount int64  `json:"depositAmount"`
	BankAccountID int64  `json:"bankAccountId"`
}

// HoldParams is a validated hold request.
type HoldParams struct {
	PropertyID    int64
	RoomMask      uint64
	CheckIn       string
	CheckOut      string
	Nights        []string
	GuestName     string
	DepositAmount int64
	BankAccountID int64
}

// holdRequestError carries a fixed code; it never echoes request values (guest name = PII).
type holdRequestError struct{ code string }

func (e *holdRequestError) Error() string { return e.code }

// parseCreateHoldRequest validates against the Vietnam calendar day of now:
// check-in today or later, 1..30 nights.
func parseCreateHoldRequest(req createHoldRequest, now time.Time) (HoldParams, *holdRequestError) {
	if req.PropertyID <= 0 {
		return HoldParams{}, &holdRequestError{"invalid_property_id"}
	}
	mask, ok := roomsToMask(req.Rooms)
	if !ok {
		return HoldParams{}, &holdRequestError{"invalid_rooms"}
	}
	nights, err := holdNights(req.CheckIn, req.CheckOut)
	if err != nil || len(nights) > maxHoldNights || req.CheckIn < now.In(vietnamTime).Format(holdDateLayout) {
		return HoldParams{}, &holdRequestError{"invalid_dates"}
	}
	if checkin.ValidateFullName(req.GuestName) != nil {
		return HoldParams{}, &holdRequestError{"invalid_guest_name"}
	}
	if req.DepositAmount <= 0 || req.DepositAmount > maxDepositAmount {
		return HoldParams{}, &holdRequestError{"invalid_deposit"}
	}
	if req.BankAccountID < 0 {
		return HoldParams{}, &holdRequestError{"invalid_bank_account_id"}
	}
	return HoldParams{
		PropertyID:    req.PropertyID,
		RoomMask:      mask,
		CheckIn:       req.CheckIn,
		CheckOut:      req.CheckOut,
		Nights:        nights,
		GuestName:     strings.TrimSpace(req.GuestName),
		DepositAmount: req.DepositAmount,
		BankAccountID: req.BankAccountID,
	}, nil
}

// roomsToMask: 1..64 distinct indexes in 0..63.
func roomsToMask(rooms []int) (uint64, bool) {
	if len(rooms) == 0 || len(rooms) > maxRoomIndex+1 {
		return 0, false
	}
	var mask uint64
	for _, r := range rooms {
		if r < 0 || r > maxRoomIndex || mask&(1<<uint(r)) != 0 {
			return 0, false
		}
		mask |= 1 << uint(r)
	}
	return mask, true
}
