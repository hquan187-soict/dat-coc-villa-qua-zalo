package cccdvault

import (
	"bytes"
	"crypto/rand"
	"errors"
	"strings"
	"testing"
)

// CCCD tổng hợp (không phải người thật): tỉnh 001, giới tính 0.
const sampleCCCD = "001099012345"

// Key ngẫu nhiên mỗi test: không hardcode key material trong repo.
func randomKey(t *testing.T) []byte {
	t.Helper()
	k := make([]byte, KeySize)
	if _, err := rand.Read(k); err != nil {
		t.Fatalf("rand key: %v", err)
	}
	return k
}

func newTestVault(t *testing.T) *Vault {
	t.Helper()
	v, err := NewVault(randomKey(t), randomKey(t))
	if err != nil {
		t.Fatalf("new vault: %v", err)
	}
	return v
}

func TestEncryptDecrypt_RoundTrip(t *testing.T) {
	v := newTestVault(t)
	blob, err := v.Encrypt(sampleCCCD)
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	got, err := v.Decrypt(blob)
	if err != nil {
		t.Fatalf("decrypt: %v", err)
	}
	if got != sampleCCCD {
		t.Errorf("round-trip = %q, want %q", got, sampleCCCD)
	}
}

// Layout: nonce(12) || ciphertext(12) || tag(16); plaintext không lộ trong blob.
func TestEncrypt_Layout_NoPlaintext(t *testing.T) {
	v := newTestVault(t)
	blob, err := v.Encrypt(sampleCCCD)
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	if want := NonceSize + len(sampleCCCD) + TagSize; len(blob) != want {
		t.Errorf("len(blob) = %d, want %d", len(blob), want)
	}
	if bytes.Contains(blob, []byte(sampleCCCD)) {
		t.Error("blob chứa plaintext CCCD")
	}
}

// Nonce ngẫu nhiên / bản ghi -> cùng CCCD mã hóa 2 lần ra 2 blob khác nhau (khác cả nonce).
func TestEncrypt_RandomNonce_CiphertextDiffers(t *testing.T) {
	v := newTestVault(t)
	a, errA := v.Encrypt(sampleCCCD)
	b, errB := v.Encrypt(sampleCCCD)
	if err := errors.Join(errA, errB); err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	if bytes.Equal(a, b) {
		t.Error("2 lần mã hóa ra cùng blob -> nonce bị tái dùng")
	}
	if bytes.Equal(a[:NonceSize], b[:NonceSize]) {
		t.Error("nonce trùng nhau")
	}
}

// GCM auth tag: lật 1 byte BẤT KỲ (nonce, ciphertext, tag) -> Decrypt phải lỗi.
func TestDecrypt_TamperedAnyByte_Fails(t *testing.T) {
	v := newTestVault(t)
	blob, err := v.Encrypt(sampleCCCD)
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	for i := range blob {
		bad := bytes.Clone(blob)
		bad[i] ^= 0x01
		if _, err := v.Decrypt(bad); !errors.Is(err, ErrDecrypt) {
			t.Errorf("byte %d bị sửa: muốn ErrDecrypt, got %v", i, err)
		}
	}
}

func TestDecrypt_TruncatedOrEmpty_Fails(t *testing.T) {
	v := newTestVault(t)
	blob, err := v.Encrypt(sampleCCCD)
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	for _, bad := range [][]byte{nil, {}, blob[:NonceSize-1], blob[:NonceSize+TagSize-1], blob[:len(blob)-1]} {
		if _, err := v.Decrypt(bad); !errors.Is(err, ErrDecrypt) {
			t.Errorf("len %d: muốn ErrDecrypt, got %v", len(bad), err)
		}
	}
}

func TestDecrypt_WrongKey_Fails(t *testing.T) {
	blob, err := newTestVault(t).Encrypt(sampleCCCD)
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	if _, err := newTestVault(t).Decrypt(blob); !errors.Is(err, ErrDecrypt) {
		t.Errorf("key khác: muốn ErrDecrypt, got %v", err)
	}
}

// Chỉ nhận đúng 12 chữ số ASCII; lỗi KHÔNG được chứa input (no-log PII).
func TestEncrypt_InvalidCCCD_Rejected(t *testing.T) {
	v := newTestVault(t)
	for _, in := range []string{"", "00109901234", "0010990123456", "00109901234a", " 01099012345", "００１099012345"} {
		_, err := v.Encrypt(in)
		if !errors.Is(err, ErrInvalidCCCD) {
			t.Errorf("%q: muốn ErrInvalidCCCD, got %v", in, err)
			continue
		}
		if in != "" && strings.Contains(err.Error(), in) {
			t.Errorf("lỗi lộ input CCCD: %v", err)
		}
	}
}

func TestNewVault_KeyValidation(t *testing.T) {
	good := randomKey(t)
	cases := []struct {
		name        string
		enc, mac    []byte
		wantErrorIs error
	}{
		{"enc nil", nil, good, ErrInvalidKey},
		{"enc 16 byte (AES-128)", good[:16], randomKey(t), ErrInvalidKey},
		{"mac 31 byte", randomKey(t), good[:31], ErrInvalidKey},
		{"enc == mac (tái dùng key)", good, bytes.Clone(good), ErrKeyReuse},
	}
	for _, c := range cases {
		if _, err := NewVault(c.enc, c.mac); !errors.Is(err, c.wantErrorIs) {
			t.Errorf("%s: muốn %v, got %v", c.name, c.wantErrorIs, err)
		}
	}
}

// Vault copy key: caller xóa/sửa slice sau NewVault không làm hỏng vault.
func TestNewVault_CopiesKeys(t *testing.T) {
	enc, mac := randomKey(t), randomKey(t)
	v, err := NewVault(enc, mac)
	if err != nil {
		t.Fatalf("new vault: %v", err)
	}
	before, err := v.BlindIndex(sampleCCCD)
	if err != nil {
		t.Fatalf("blind index: %v", err)
	}
	clear(enc)
	clear(mac)
	after, err := v.BlindIndex(sampleCCCD)
	if err != nil {
		t.Fatalf("blind index: %v", err)
	}
	if !bytes.Equal(before, after) {
		t.Error("vault phụ thuộc slice key của caller")
	}
}
