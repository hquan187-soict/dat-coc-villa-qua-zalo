package truststay

// BankNameOf names a BIN for the public page; unknown BINs are shown as the number itself
// rather than guessed (Z8).
func BankNameOf(bin string) BankName {
	if b, ok := vietQRBanks[bin]; ok {
		return b
	}
	return BankName{Short: "Ngân hàng (BIN " + bin + ")"}
}
