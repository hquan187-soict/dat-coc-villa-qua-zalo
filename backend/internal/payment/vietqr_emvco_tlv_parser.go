package payment

import (
	"context"
	"errors"
	"fmt"
	"strconv"
)

var (
	ErrInvalidTLV    = errors.New("invalid EMVCo TLV structure")
	ErrCRCMismatch   = errors.New("CRC-16 checksum mismatch")
	ErrMissingTag    = errors.New("required TLV tag not found")
)

type TLVField struct {
	Tag   string
	Value string
}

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
		pos += 2

		length, err := strconv.Atoi(data[pos : pos+2])
		if err != nil {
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

func ExtractTag(fields []TLVField, tag string) (string, error) {
	for _, f := range fields {
		if f.Tag == tag {
			return f.Value, nil
		}
	}
	return "", fmt.Errorf("%w: tag %s", ErrMissingTag, tag)
}

func VerifyCRC16(data string) error {
	if len(data) < 8 {
		return ErrInvalidTLV
	}

	payload := data[:len(data)-4]
	crcHex := data[len(data)-4:]

	computed := computeCRC16([]byte(payload))
	expected := fmt.Sprintf("%04X", computed)

	if crcHex != expected {
		return fmt.Errorf("%w: expected %s, got %s", ErrCRCMismatch, expected, crcHex)
	}

	return nil
}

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
