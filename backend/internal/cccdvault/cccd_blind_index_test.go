package cccdvault

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"errors"
	"testing"
)

func TestBlindIndex_Deterministic(t *testing.T) {
	v := newTestVault(t)
	a, errA := v.BlindIndex(sampleCCCD)
	b, errB := v.BlindIndex(sampleCCCD)
	if err := errors.Join(errA, errB); err != nil {
		t.Fatalf("blind index: %v", err)
	}
	if !bytes.Equal(a, b) {
		t.Error("cùng CCCD phải ra cùng HMAC (để WHERE id_number_hmac = $1)")
	}
	if len(a) != IndexSize {
		t.Errorf("len = %d, want %d", len(a), IndexSize)
	}
}

func TestBlindIndex_DifferentCCCD_Differs(t *testing.T) {
	v := newTestVault(t)
	a, errA := v.BlindIndex(sampleCCCD)
	b, errB := v.BlindIndex("001099012346")
	if err := errors.Join(errA, errB); err != nil {
		t.Fatalf("blind index: %v", err)
	}
	if bytes.Equal(a, b) {
		t.Error("CCCD khác phải ra HMAC khác")
	}
}

// Đúng HMAC-SHA256(macKey, cccd): dùng key2 riêng, KHÔNG dùng key mã hóa.
func TestBlindIndex_IsHMACSHA256WithMacKey(t *testing.T) {
	enc, mac := randomKey(t), randomKey(t)
	v, err := NewVault(enc, mac)
	if err != nil {
		t.Fatalf("new vault: %v", err)
	}
	got, err := v.BlindIndex(sampleCCCD)
	if err != nil {
		t.Fatalf("blind index: %v", err)
	}
	h := hmac.New(sha256.New, mac)
	h.Write([]byte(sampleCCCD))
	if want := h.Sum(nil); !bytes.Equal(got, want) {
		t.Error("blind index != HMAC-SHA256(macKey, cccd)")
	}
}

// Đổi HMAC key -> index khác (tách key: lộ index cũ không suy ra index với key mới).
func TestBlindIndex_DifferentMacKey_Differs(t *testing.T) {
	enc := randomKey(t)
	v1, err1 := NewVault(enc, randomKey(t))
	v2, err2 := NewVault(enc, randomKey(t))
	if err := errors.Join(err1, err2); err != nil {
		t.Fatalf("new vault: %v", err)
	}
	a, errA := v1.BlindIndex(sampleCCCD)
	b, errB := v2.BlindIndex(sampleCCCD)
	if err := errors.Join(errA, errB); err != nil {
		t.Fatalf("blind index: %v", err)
	}
	if bytes.Equal(a, b) {
		t.Error("mac key khác phải ra index khác")
	}
}

func TestBlindIndex_InvalidCCCD_Rejected(t *testing.T) {
	v := newTestVault(t)
	for _, in := range []string{"", "12345", "00109901234x"} {
		if _, err := v.BlindIndex(in); !errors.Is(err, ErrInvalidCCCD) {
			t.Errorf("%q: muốn ErrInvalidCCCD, got %v", in, err)
		}
	}
}
