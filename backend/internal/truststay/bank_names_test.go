package truststay

import "testing"

// Source: vietnam-qr-pay@1.5.1 banks.js (see bank_names_vietqr.go); BINs per NAPAS VietQR.
func TestBankNameOf(t *testing.T) {
	known := map[string]string{
		"970436": "Vietcombank",
		"970415": "VietinBank",
		"970418": "BIDV",
		"970405": "Agribank",
		"970407": "Techcombank",
		"970422": "MB Bank",
		"970449": "LienVietPostBank / LPBank",
	}
	for bin, want := range known {
		if got := BankNameOf(bin); got.Short != want || got.Full == "" {
			t.Errorf("%s -> %+v; want %s", bin, got, want)
		}
	}
	if got := BankNameOf("970999"); got.Short != "Ngân hàng (BIN 970999)" || got.Full != "" {
		t.Errorf("unknown BIN -> %+v", got)
	}
}
