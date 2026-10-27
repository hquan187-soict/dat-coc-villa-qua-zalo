import { describe, expect, it } from "vitest";
import { createApiClient } from "./http_client";
import { addBankAccount, issueVerifyCode, listBankAccounts, revokeBankAccount } from "./bank_account_api";
import { callAt, jsonResponse, queuedFetch } from "./contract_test_fetch";

const ACCOUNT = {
  id: 3, bankBin: "970436", accountNo: "0011001234567", accountName: "NGUYEN VAN CHU", status: "pending",
  verifiedAt: null, verifyExpiresAt: null, createdAt: "2026-10-27T03:00:00Z",
};

function client(fetchFn: ReturnType<typeof queuedFetch>) {
  return createApiClient({ fetchFn, baseUrl: "", getToken: () => "host-jwt" });
}

describe("bank accounts", () => {
  it("listBankAccounts parse status pending|verified|revoked", async () => {
    const fetchFn = queuedFetch(jsonResponse(200, { accounts: [ACCOUNT, { ...ACCOUNT, id: 4, status: "verified", verifiedAt: "2026-10-27T04:00:00Z" }] }));
    const out = await listBankAccounts(client(fetchFn));
    expect(callAt(fetchFn, 0)[0]).toBe("/api/bank-accounts");
    expect(out.map((a) => a.status)).toEqual(["pending", "verified"]);
  });

  it("status lạ -> bad_response", async () => {
    const fetchFn = queuedFetch(jsonResponse(200, { accounts: [{ ...ACCOUNT, status: "approved" }] }));
    await expect(listBankAccounts(client(fetchFn))).rejects.toMatchObject({ code: "bad_response" });
  });

  it("addBankAccount gửi đúng 3 trường đã trim", async () => {
    const fetchFn = queuedFetch(jsonResponse(201, ACCOUNT));
    await addBankAccount(client(fetchFn), { bankBin: "970436", accountNo: "0011001234567", accountName: "  NGUYEN VAN CHU " });
    const [url, init] = callAt(fetchFn, 0);
    expect([url, init.method]).toEqual(["/api/bank-accounts", "POST"]);
    expect(JSON.parse(String(init.body))).toEqual({ bankBin: "970436", accountNo: "0011001234567", accountName: "NGUYEN VAN CHU" });
  });

  it.each([
    ["BIN 5 số", { bankBin: "97043", accountNo: "1", accountName: "A" }],
    ["STK chữ thường", { bankBin: "970436", accountNo: "abc", accountName: "A" }],
    ["STK 20 ký tự", { bankBin: "970436", accountNo: "1".repeat(20), accountName: "A" }],
    ["tên rỗng", { bankBin: "970436", accountNo: "1", accountName: " " }],
    ["tên > 100", { bankBin: "970436", accountNo: "1", accountName: "A".repeat(101) }],
  ])("%s -> RangeError, không gọi fetch", async (_n, input) => {
    const fetchFn = queuedFetch();
    await expect(addBankAccount(client(fetchFn), input)).rejects.toThrow(RangeError);
    expect(fetchFn).not.toHaveBeenCalled();
  });

  it("issueVerifyCode -> mã VF + 2.000đ + QR", async () => {
    const body = { code: "VFABCD1234", amount: 2000, expiresAt: "2026-10-28T03:00:00Z", qr: "000201010212..." };
    const fetchFn = queuedFetch(jsonResponse(201, body));
    await expect(issueVerifyCode(client(fetchFn), 3)).resolves.toEqual(body);
    expect(callAt(fetchFn, 0)[0]).toBe("/api/bank-accounts/3/verify-code");
  });

  it("issueVerifyCode mã sai dạng -> bad_response", async () => {
    const fetchFn = queuedFetch(jsonResponse(201, { code: "VS7K3M9QX2", amount: 2000, expiresAt: "2026-10-28T03:00:00Z", qr: "x" }));
    await expect(issueVerifyCode(client(fetchFn), 3)).rejects.toMatchObject({ code: "bad_response" });
  });

  it("revokeBankAccount DELETE 204; id sai -> không gọi fetch", async () => {
    const fetchFn = queuedFetch(new Response(null, { status: 204 }));
    await expect(revokeBankAccount(client(fetchFn), 3)).resolves.toBeUndefined();
    expect(callAt(fetchFn, 0)[1].method).toBe("DELETE");
    const none = queuedFetch();
    await expect(revokeBankAccount(client(none), 0)).rejects.toThrow(RangeError);
    expect(none).not.toHaveBeenCalled();
  });
});
