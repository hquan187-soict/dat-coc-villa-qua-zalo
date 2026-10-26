package payment

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func validVietQRParams() VietQRParams {
	return VietQRParams{BankBIN: "970436", AccountNo: "0123456789", Amount: 500000, Ref: "VS7K3M9QX2"}
}

// build -> VerifyCRC16 -> ParseTLV -> every field reads back exactly what was put in.
func TestBuildVietQRRoundTrip(t *testing.T) {
	ctx := context.Background()
	qr, err := BuildVietQR(validVietQRParams())
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := VerifyCRC16(qr); err != nil {
		t.Fatalf("crc: %v", err)
	}
	if crc := qr[len(qr)-4:]; crc != strings.ToUpper(crc) {
		t.Fatalf("crc %q must be uppercase", crc)
	}
	fields, err := ParseTLV(ctx, qr)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	want := []struct {
		path []string
		val  string
	}{
		{[]string{"00"}, "01"},
		{[]string{"01"}, "12"},
		{[]string{"38", "00"}, "A000000727"},
		{[]string{"38", "01", "00"}, "970436"},
		{[]string{"38", "01", "01"}, "0123456789"},
		{[]string{"38", "02"}, "QRIBFTTA"},
		{[]string{"53"}, "704"},
		{[]string{"54"}, "500000"},
		{[]string{"58"}, "VN"},
		{[]string{"62", "08"}, "VS7K3M9QX2"},
	}
	for _, w := range want {
		got, err := ExtractNestedTag(ctx, fields, w.path...)
		if err != nil || got != w.val {
			t.Errorf("tag %v = %q, %v; want %q", w.path, got, err, w.val)
		}
	}
}

func TestBuildVietQRRejectsInvalidParams(t *testing.T) {
	cases := map[string]func(p *VietQRParams){
		"bin 5 digits":     func(p *VietQRParams) { p.BankBIN = "97043" },
		"bin non-digit":    func(p *VietQRParams) { p.BankBIN = "97043A" },
		"account space":    func(p *VietQRParams) { p.AccountNo = "0123 456" },
		"account empty":    func(p *VietQRParams) { p.AccountNo = "" },
		"account 20 chars": func(p *VietQRParams) { p.AccountNo = strings.Repeat("1", 20) },
		"ref lowercase":    func(p *VietQRParams) { p.Ref = "vs7k3m9qx2" },
		"ref diacritic":    func(p *VietQRParams) { p.Ref = "VSĐ" },
		"ref 26 chars":     func(p *VietQRParams) { p.Ref = strings.Repeat("A", 26) },
		"ref empty":        func(p *VietQRParams) { p.Ref = "" },
		"amount zero":      func(p *VietQRParams) { p.Amount = 0 },
		"amount negative":  func(p *VietQRParams) { p.Amount = -1 },
		"amount 14 digits": func(p *VietQRParams) { p.Amount = 10_000_000_000_000 },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			p := validVietQRParams()
			mutate(&p)
			qr, err := BuildVietQR(p)
			if !errors.Is(err, ErrInvalidVietQRParam) || qr != "" {
				t.Fatalf("got (%q, %v), want ErrInvalidVietQRParam", qr, err)
			}
		})
	}
}

// 13 digits is the Tag 54 ceiling and must still build.
func TestBuildVietQRMaxAmount(t *testing.T) {
	p := validVietQRParams()
	p.Amount = 9_999_999_999_999
	if _, err := BuildVietQR(p); err != nil {
		t.Fatalf("13-digit amount rejected: %v", err)
	}
}

func TestExtractNestedTagMissing(t *testing.T) {
	fields := []TLVField{{"62", "0802VS"}}
	if _, err := ExtractNestedTag(context.Background(), fields, "62", "05"); !errors.Is(err, ErrMissingTag) {
		t.Fatalf("err = %v, want ErrMissingTag", err)
	}
}
