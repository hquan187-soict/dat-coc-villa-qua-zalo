package truststay

import "testing"

// Source: bank_names_vietqr.go (vietnam-qr-pay snapshot ∪ NAPAS api.vietqr.io reconcile).
func TestBankNameOf(t *testing.T) {
	known := map[string]string{
		"970436": "Vietcombank",
		"970415": "VietinBank",
		"970418": "BIDV",
		"970405": "Agribank",
		"970407": "Techcombank",
		"970422": "MB Bank",                   // friendly name kept verbatim across reconcile
		"970449": "LienVietPostBank / LPBank", // merged rename kept verbatim
		"971101": "ZaloPay",                   // added by NAPAS reconcile
		"999888": "VBSP",                      // added by NAPAS reconcile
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
