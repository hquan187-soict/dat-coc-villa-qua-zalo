package payment

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var ErrInvalidVietQRParam = errors.New("invalid VietQR parameter")

// NAPAS VietQR constants (TCCS 03:2018/NHNN, EMVCo MPM).
const (
	napasAID           = "A000000727" // Tag 38.00 Global Unique Identifier
	serviceToAccount   = "QRIBFTTA"   // Tag 38.02 transfer to account number
	pointOfInitDynamic = "12"         // Tag 01: dynamic QR carries an amount
	currencyVND        = "704"        // ISO 4217
	countryVN          = "VN"         // ISO 3166-1 alpha-2
	maxAmountDigits    = 13
	maxTLVValueLen     = 99
)

// ASCII-only patterns: TLV length counts bytes, so multi-byte runes would corrupt the structure.
var (
	bankBINPattern    = regexp.MustCompile(`^[0-9]{6}$`)
	accountNoPattern  = regexp.MustCompile(`^[0-9A-Z]{1,19}$`)
	paymentRefPattern = regexp.MustCompile(`^[A-Z0-9]{1,25}$`)
)

// VietQRParams identifies the Host's verified bank account; callers must never pass
// account data taken from CTV input (non-custodial, Decree 52/2024).
type VietQRParams struct {
	BankBIN   string
	AccountNo string
	Amount    int64 // VND, integer
	Ref       string
}

// BuildVietQR renders a dynamic NAPAS VietQR payload ending in Tag 63 with an uppercase
// CRC-16/CCITT-FALSE computed over everything up to and including "6304".
func BuildVietQR(p VietQRParams) (string, error) {
	if err := validateVietQRParams(p); err != nil {
		return "", err
	}

	beneficiary, err := encodeTLV(
		TLVField{"00", p.BankBIN},
		TLVField{"01", p.AccountNo},
	)
	if err != nil {
		return "", err
	}
	merchant, err := encodeTLV(
		TLVField{"00", napasAID},
		TLVField{"01", beneficiary},
		TLVField{"02", serviceToAccount},
	)
	if err != nil {
		return "", err
	}
	additional, err := encodeTLV(TLVField{"08", p.Ref})
	if err != nil {
		return "", err
	}
	body, err := encodeTLV(
		TLVField{"00", "01"},
		TLVField{"01", pointOfInitDynamic},
		TLVField{"38", merchant},
		TLVField{"53", currencyVND},
		TLVField{"54", strconv.FormatInt(p.Amount, 10)},
		TLVField{"58", countryVN},
		TLVField{"62", additional},
	)
	if err != nil {
		return "", err
	}

	payload := body + crcTagHeader
	return payload + fmt.Sprintf("%04X", computeCRC16([]byte(payload))), nil
}

func validateVietQRParams(p VietQRParams) error {
	switch {
	case !bankBINPattern.MatchString(p.BankBIN):
		return fmt.Errorf("%w: bank BIN must be 6 digits", ErrInvalidVietQRParam)
	case !accountNoPattern.MatchString(p.AccountNo):
		return fmt.Errorf("%w: account number must be 1-19 of [0-9A-Z]", ErrInvalidVietQRParam)
	case !paymentRefPattern.MatchString(p.Ref):
		return fmt.Errorf("%w: reference must be 1-25 of [A-Z0-9]", ErrInvalidVietQRParam)
	case p.Amount <= 0 || len(strconv.FormatInt(p.Amount, 10)) > maxAmountDigits:
		return fmt.Errorf("%w: amount must be positive with at most %d digits", ErrInvalidVietQRParam, maxAmountDigits)
	}
	return nil
}

// encodeTLV concatenates ID + 2-digit LEN + VALUE; values over 99 bytes cannot be encoded.
func encodeTLV(fields ...TLVField) (string, error) {
	var b strings.Builder
	for _, f := range fields {
		if len(f.Value) > maxTLVValueLen {
			return "", fmt.Errorf("%w: tag %s value exceeds %d bytes", ErrInvalidVietQRParam, f.Tag, maxTLVValueLen)
		}
		fmt.Fprintf(&b, "%s%02d%s", f.Tag, len(f.Value), f.Value)
	}
	return b.String(), nil
}
