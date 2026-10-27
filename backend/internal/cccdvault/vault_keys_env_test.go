package cccdvault

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"
)

func setKeyEnv(t *testing.T, enc, mac string) {
	t.Helper()
	t.Setenv(EnvEncKey, enc)
	t.Setenv(EnvMacKey, mac)
}

func b64(k []byte) string { return base64.StdEncoding.EncodeToString(k) }

func TestLoadVaultFromEnv_Valid(t *testing.T) {
	setKeyEnv(t, b64(randomKey(t)), b64(randomKey(t)))
	v, err := LoadVaultFromEnv()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	blob, err := v.Encrypt(sampleCCCD)
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	if got, err := v.Decrypt(blob); err != nil || got != sampleCCCD {
		t.Errorf("round-trip qua env: got %q, err %v", got, err)
	}
}

// Thiếu / rỗng env -> ErrMissingKey; lỗi nêu TÊN biến, không nêu giá trị key còn lại.
func TestLoadVaultFromEnv_Missing(t *testing.T) {
	present := b64(randomKey(t))
	cases := []struct{ enc, mac, wantName string }{
		{"", present, EnvEncKey},
		{present, "", EnvMacKey},
	}
	for _, c := range cases {
		setKeyEnv(t, c.enc, c.mac)
		_, err := LoadVaultFromEnv()
		if !errors.Is(err, ErrMissingKey) {
			t.Errorf("thiếu %s: muốn ErrMissingKey, got %v", c.wantName, err)
			continue
		}
		if !strings.Contains(err.Error(), c.wantName) {
			t.Errorf("lỗi phải nêu tên biến %s: %v", c.wantName, err)
		}
		if strings.Contains(err.Error(), present) {
			t.Errorf("lỗi lộ giá trị key: %v", err)
		}
	}
}

// Base64 sai / độ dài sai / 2 key trùng -> lỗi, KHÔNG lộ giá trị env trong chuỗi lỗi.
func TestLoadVaultFromEnv_InvalidValues(t *testing.T) {
	same := b64(randomKey(t))
	short := b64(randomKey(t)[:16])
	cases := []struct {
		name, enc, mac string
		wantErrorIs    error
	}{
		{"enc không phải base64", "not*base64*secret", b64(randomKey(t)), ErrInvalidKey},
		{"mac 16 byte", b64(randomKey(t)), short, ErrInvalidKey},
		{"2 key trùng nhau", same, same, ErrKeyReuse},
	}
	for _, c := range cases {
		setKeyEnv(t, c.enc, c.mac)
		_, err := LoadVaultFromEnv()
		if !errors.Is(err, c.wantErrorIs) {
			t.Errorf("%s: muốn %v, got %v", c.name, c.wantErrorIs, err)
			continue
		}
		if strings.Contains(err.Error(), c.enc) || strings.Contains(err.Error(), c.mac) {
			t.Errorf("%s: lỗi lộ giá trị env: %v", c.name, err)
		}
	}
}
