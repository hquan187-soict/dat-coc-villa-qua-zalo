package payment

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

var (
	ErrInvalidTLV  = errors.New("invalid EMVCo TLV structure")
	ErrCRCMismatch = errors.New("CRC-16 checksum mismatch")
	ErrMissingTag  = errors.New("required TLV tag not found")
)

// crcTagHeader = Tag 63 + length 04; EMVCo requires it as the last 4 chars before the CRC value.
const crcTagHeader = "6304"

type TLVField struct {
	Tag   string
	Value string
}

// ParseTLV splits an EMVCo payload into ID(2 digits) + LEN(2 digits) + VALUE fields.
// Signs, spaces and non-digit IDs are rejected so hostile QR input errors instead of panicking.
func ParseTLV(ctx context.Context, data string) ([]TLVField, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}

	var fields []TLVField
	pos := 0

	for pos < len(data) {
		if pos+4 > len(data) {
			return nil, fmt.Errorf("%w: truncated at position %d", ErrInvalidTLV, pos)
		}

		tag := data[pos : pos+2]
		if _, ok := twoDigits(tag); !ok {
			return nil, fmt.Errorf("%w: invalid tag at position %d", ErrInvalidTLV, pos)
		}
		pos += 2

		length, ok := twoDigits(data[pos : pos+2])
		if !ok {
			return nil, fmt.Errorf("%w: invalid length at position %d", ErrInvalidTLV, pos)
		}
		pos += 2

		if pos+length > len(data) {
			return nil, fmt.Errorf("%w: value exceeds data at tag %s", ErrInvalidTLV, tag)
		}

		value := data[pos : pos+length]
		pos += length

		fields = append(fields, TLVField{Tag: tag, Value: value})
	}

	return fields, nil
}

// twoDigits parses exactly two ASCII digits; strconv.Atoi would also accept "-1" and "+5".
func twoDigits(s string) (int, bool) {
	if len(s) != 2 || s[0] < '0' || s[0] > '9' || s[1] < '0' || s[1] > '9' {
		return 0, false
	}
	return int(s[0]-'0')*10 + int(s[1]-'0'), true
}

func ExtractTag(fields []TLVField, tag string) (string, error) {
	for _, f := range fields {
		if f.Tag == tag {
			return f.Value, nil
		}
	}
	return "", fmt.Errorf("%w: tag %s", ErrMissingTag, tag)
}

// ExtractNestedTag walks a template path such as ("38", "01", "00"): each non-final value is
// re-parsed as TLV, e.g. Tag 38 merchant account info or Tag 62 additional data.
func ExtractNestedTag(ctx context.Context, fields []TLVField, path ...string) (string, error) {
	if len(path) == 0 {
		return "", fmt.Errorf("%w: empty tag path", ErrMissingTag)
	}
	value, err := ExtractTag(fields, path[0])
	if err != nil {
		return "", err
	}
	for _, tag := range path[1:] {
		inner, err := ParseTLV(ctx, value)
		if err != nil {
			return "", fmt.Errorf("nested tag %s: %w", tag, err)
		}
		if value, err = ExtractTag(inner, tag); err != nil {
			return "", err
		}
	}
	return value, nil
}

// VerifyCRC16 checks the payload ends with "6304" + 4 hex CRC (either case) over everything
// before the CRC value. The error does not echo either CRC.
func VerifyCRC16(data string) error {
	if len(data) < 8 || data[len(data)-8:len(data)-4] != crcTagHeader {
		return fmt.Errorf("%w: missing trailing CRC tag %s", ErrInvalidTLV, crcTagHeader)
	}

	payload := data[:len(data)-4]
	crcHex := data[len(data)-4:]

	if !strings.EqualFold(crcHex, fmt.Sprintf("%04X", computeCRC16([]byte(payload)))) {
		return ErrCRCMismatch
	}

	return nil
}

// computeCRC16 = CRC-16/CCITT-FALSE (poly 0x1021, init 0xFFFF, no reflect, no xorout).
func computeCRC16(data []byte) uint16 {
	crc := uint16(0xFFFF)
	poly := uint16(0x1021)

	for _, b := range data {
		crc ^= uint16(b) << 8
		for i := 0; i < 8; i++ {
			if crc&0x8000 != 0 {
				crc = (crc << 1) ^ poly
			} else {
				crc <<= 1
			}
		}
	}
	return crc
}
