/**
 * Host payout accounts + TrustStay STK verification (Week 5 TASK 3a). Inputs follow the
 * server's rules (VietQR Tag 38) and are checked before any request.
 */
import { z } from "zod";
import { assertPositiveId, requestJson, type ApiClient } from "./http_client";

const BIN_PATTERN = /^[0-9]{6}$/;
const ACCOUNT_NO_PATTERN = /^[0-9A-Z]{1,19}$/;
const MAX_ACCOUNT_NAME = 100;
const instant = z.iso.datetime({ offset: true });

export const bankAccountSchema = z.object({
  id: z.number().int().positive(),
  bankBin: z.string().regex(BIN_PATTERN),
  accountNo: z.string().regex(ACCOUNT_NO_PATTERN),
  accountName: z.string().min(1).max(400),
  status: z.enum(["pending", "verified", "revoked"]),
  verifiedAt: instant.nullable(),
  verifyExpiresAt: instant.nullable(),
  createdAt: instant,
});
export type BankAccount = z.infer<typeof bankAccountSchema>;

export const verifyChallengeSchema = z.object({
  code: z.string().regex(/^VF[0-9A-HJKMNP-TV-Z]{8}$/),
  amount: z.number().int().positive(),
  expiresAt: instant,
  qr: z.string().min(1).max(512),
});
export type VerifyChallenge = z.infer<typeof verifyChallengeSchema>;

export interface NewBankAccount {
  bankBin: string;
  accountNo: string;
  accountName: string;
}

export async function listBankAccounts(client: ApiClient): Promise<BankAccount[]> {
  const out = await requestJson(client, { method: "GET", path: "/api/bank-accounts" }, z.object({ accounts: z.array(bankAccountSchema) }));
  return out.data.accounts;
}

/** Declares an STK (unverified). Throws RangeError on input the server would refuse. */
export async function addBankAccount(client: ApiClient, a: NewBankAccount): Promise<BankAccount> {
  const accountName = a.accountName.trim();
  const nameLen = [...accountName].length;
  if (!BIN_PATTERN.test(a.bankBin) || !ACCOUNT_NO_PATTERN.test(a.accountNo) || nameLen === 0 || nameLen > MAX_ACCOUNT_NAME || /\p{Cc}/u.test(accountName)) {
    throw new RangeError("bank account input invalid");
  }
  const body = { bankBin: a.bankBin, accountNo: a.accountNo, accountName };
  return (await requestJson(client, { method: "POST", path: "/api/bank-accounts", body }, bankAccountSchema)).data;
}

/** One-time VF code + VietQR for the 2,000đ verification transfer (a new code replaces the old). */
export async function issueVerifyCode(client: ApiClient, accountId: number): Promise<VerifyChallenge> {
  assertPositiveId(accountId, "accountId");
  return (await requestJson(client, { method: "POST", path: `/api/bank-accounts/${accountId}/verify-code` }, verifyChallengeSchema)).data;
}

/** Idempotent; a revoked STK leaves every QR, badge and ticket. */
export async function revokeBankAccount(client: ApiClient, accountId: number): Promise<void> {
  assertPositiveId(accountId, "accountId");
  await requestJson(client, { method: "DELETE", path: `/api/bank-accounts/${accountId}` }, z.null());
}
