package checkin

import (
	"errors"
	"strings"
	"testing"
)

// CCCD tổng hợp (không phải người thật). Index 0..2 = tỉnh 001-096; index 3 = giới tính/thế kỷ 0-3.
func TestValidateCCCD_Accepts(t *testing.T) {
	for _, in := range []string{"001099012345", "096199012345", "079299012345", "037399012345"} {
		if err := ValidateCCCD(in); err != nil {
			t.Errorf("%q phải hợp lệ, got %v", in, err)
		}
	}
}

func TestValidateCCCD_Rejects(t *testing.T) {
	cases := []struct{ name, in string }{
		{"rỗng", ""},
		{"11 số", "00109901234"},
		{"13 số", "0010990123456"},
		{"có chữ", "00109901234a"},
		{"khoảng trắng", " 01099012345"},
		{"số full-width", "００１099012345"},
		{"tỉnh 000", "000099012345"},
		{"tỉnh 097", "097099012345"},
		{"tỉnh 999", "999099012345"},
		{"giới tính 4", "001499012345"},
		{"giới tính 9", "001999012345"},
	}
	for _, c := range cases {
		err := ValidateCCCD(c.in)
		if !errors.Is(err, ErrInvalidCCCD) {
			t.Errorf("%s: muốn ErrInvalidCCCD, got %v", c.name, err)
			continue
		}
		if len(c.in) >= 3 && strings.Contains(err.Error(), c.in[:3]) {
			t.Errorf("%s: lỗi lộ chữ số CCCD: %v", c.name, err)
		}
	}
}

func TestValidateFullName(t *testing.T) {
	ok := []string{"Nguyễn Văn A", "TRẦN THỊ BÍCH NGỌC"}
	for _, in := range ok {
		if err := ValidateFullName(in); err != nil {
			t.Errorf("%q phải hợp lệ, got %v", in, err)
		}
	}
	bad := []string{"", "   ", "Nguyen\x00A", "Nguyen\nA", strings.Repeat("A", 101), "\xff\xfe"}
	for _, in := range bad {
		if err := ValidateFullName(in); !errors.Is(err, ErrInvalidFullName) {
			t.Errorf("%q: muốn ErrInvalidFullName, got %v", in, err)
		}
	}
}
