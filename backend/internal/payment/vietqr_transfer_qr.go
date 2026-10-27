package payment

// BuildTransferQR adapts BuildVietQR to plain arguments (bankaccount.QRBuilder): a dynamic
// VietQR for amount VND to the given account with ref as transfer content.
func BuildTransferQR(bankBIN, accountNo string, amount int64, ref string) (string, error) {
	return BuildVietQR(VietQRParams{BankBIN: bankBIN, AccountNo: accountNo, Amount: amount, Ref: ref})
}
