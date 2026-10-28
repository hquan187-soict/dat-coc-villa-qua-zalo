"use client";
import { RequireHost } from "../../../features/auth/require_host";
import { BankAccountsScreen } from "../../../features/bank-accounts/bank_accounts_screen";

export default function BankAccountsPage() {
  return <RequireHost>{(api) => <BankAccountsScreen api={api} />}</RequireHost>;
}
