package payment

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
)

var errSignDataNotObject = errors.New("payos data must be a JSON object")

// PayOSSignData renders the canonical string PayOS signs: keys of `data` sorted ascending,
// joined as key=value with '&'; null -> empty, numbers keep their literal digits, nested
// values are compact JSON. Source: official SDK github.com/payoshq/payos-lib-golang v1.0.7
// (signature.go SortObjByKey / convertToString).
func PayOSSignData(data json.RawMessage) (string, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var obj map[string]any
	if err := dec.Decode(&obj); err != nil {
		return "", fmt.Errorf("%w: %w", errSignDataNotObject, err)
	}
	if obj == nil {
		return "", errSignDataNotObject
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("%w: trailing data", errSignDataNotObject)
	}

	keys := make([]string, 0, len(obj))
	for k := range obj {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	pairs := make([]string, 0, len(keys))
	for _, k := range keys {
		v, err := signValue(obj[k])
		if err != nil {
			return "", fmt.Errorf("sign value %s: %w", k, err)
		}
		pairs = append(pairs, k+"="+v)
	}
	return strings.Join(pairs, "&"), nil
}

func signValue(v any) (string, error) {
	switch t := v.(type) {
	case nil:
		return "", nil
	case string:
		return t, nil
	case json.Number:
		return t.String(), nil
	case bool:
		return strconv.FormatBool(t), nil
	default:
		b, err := json.Marshal(t)
		if err != nil {
			return "", err
		}
		return string(b), nil
	}
}

// PayOSSignature = hex(HMAC-SHA256(checksumKey, PayOSSignData(data))).
func PayOSSignature(checksumKey []byte, data json.RawMessage) (string, error) {
	mac, err := payOSMAC(checksumKey, data)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(mac), nil
}

// verifyPayOSSignature compares raw MAC bytes in constant time (hex case-insensitive).
func verifyPayOSSignature(checksumKey []byte, data json.RawMessage, sigHex string) error {
	got, err := hex.DecodeString(sigHex)
	if err != nil || len(got) != sha256.Size {
		return ErrInvalidSignature
	}
	want, err := payOSMAC(checksumKey, data)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidSignature, err)
	}
	if !hmac.Equal(got, want) {
		return ErrInvalidSignature
	}
	return nil
}

func payOSMAC(checksumKey []byte, data json.RawMessage) ([]byte, error) {
	msg, err := PayOSSignData(data)
	if err != nil {
		return nil, err
	}
	mac := hmac.New(sha256.New, checksumKey)
	mac.Write([]byte(msg))
	return mac.Sum(nil), nil
}
