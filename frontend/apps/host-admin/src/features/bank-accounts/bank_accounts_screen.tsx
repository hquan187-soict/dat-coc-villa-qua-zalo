"use client";
/** Host payout accounts (TrustStay 3a): declare, verify by a VF transfer, revoke. */
import { useEffect, useState } from "react";
import { ApiError, issueVerifyCode, listBankAccounts, revokeBankAccount, type ApiClient, type BankAccount, type VerifyChallenge } from "@villasync/api-contract";
import { formatVnDateTime } from "@villasync/vi-format";
import { AddAccountForm } from "./add_account_form";
import { TwoStepConfirmButton } from "../shared/two_step_confirm_button";
import { VerifyChallengePanel } from "./verify_challenge_panel";

const codeOf = (e: unknown) => (e instanceof ApiError ? e.code : "network");

function StatusCell({ a }: { a: BankAccount }) {
  if (a.status === "verified") return <span className="font-semibold text-emerald-800">Đã xác minh{a.verifiedAt ? ` ${formatVnDateTime(a.verifiedAt)}` : ""}</span>;
  if (a.status === "revoked") return <span className="font-semibold text-red-700">Đã thu hồi</span>;
  return <span className="font-semibold text-amber-800">Chờ xác minh</span>;
}

export function BankAccountsScreen({ api }: { api: ApiClient }) {
  const [accounts, setAccounts] = useState<BankAccount[] | null>(null);
  const [challenge, setChallenge] = useState<{ accountNo: string; c: VerifyChallenge } | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [reload, setReload] = useState(0);

  useEffect(() => {
    let cancelled = false;
    listBankAccounts(api)
      .then((list) => !cancelled && setAccounts(list))
      .catch((e: unknown) => !cancelled && setError(`Không tải được danh sách (mã: ${codeOf(e)}).`));
    return () => {
      cancelled = true;
    };
  }, [api, reload]);

  const verify = async (a: BankAccount) => {
    setError(null);
    try {
      setChallenge({ accountNo: a.accountNo, c: await issueVerifyCode(api, a.id) });
    } catch (e: unknown) {
      setError(`Không tạo được mã xác minh (mã: ${codeOf(e)}).`);
    }
  };
  const revoke = async (a: BankAccount) => {
    try {
      await revokeBankAccount(api, a.id);
      if (challenge?.accountNo === a.accountNo) setChallenge(null);
      setReload((n) => n + 1);
    } catch (e: unknown) {
      setError(`Không thu hồi được (mã: ${codeOf(e)}).`);
    }
  };

  return (
    <section className="space-y-4">
      <h1 className="text-2xl font-bold">Tài khoản nhận tiền</h1>
      <p>Khách chỉ chuyển cọc vào tài khoản đã xác minh. Tiền vào thẳng tài khoản của bạn, hệ thống không giữ tiền.</p>
      <AddAccountForm api={api} onAdded={() => setReload((n) => n + 1)} />
      {error ? <p role="alert" className="font-semibold text-red-700">{error}</p> : null}
      {challenge ? <VerifyChallengePanel challenge={challenge.c} accountNo={challenge.accountNo} /> : null}
      {accounts && accounts.length === 0 ? <p>Chưa có tài khoản nào.</p> : null}
      {accounts && accounts.length > 0 ? (
        <table className="min-w-full border-collapse">
          <thead>
            <tr className="bg-slate-100 text-left">
              <th className="px-3 py-2">BIN</th><th className="px-3 py-2">Số tài khoản</th><th className="px-3 py-2">Chủ tài khoản</th><th className="px-3 py-2">Trạng thái</th><th className="px-3 py-2">Thao tác</th>
            </tr>
          </thead>
          <tbody>
            {accounts.map((a) => (
              <tr key={a.id} className="border-b border-slate-200">
                <td className="px-3 py-2 font-mono">{a.bankBin}</td>
                <td className="px-3 py-2 font-mono">{a.accountNo}</td>
                <td className="px-3 py-2">{a.accountName}</td>
                <td className="px-3 py-2"><StatusCell a={a} /></td>
                <td className="space-x-2 px-3 py-2">
                  {a.status === "pending" ? <button type="button" onClick={() => void verify(a)} className="rounded-lg bg-emerald-800 px-3 py-1 font-semibold text-white">Xác minh</button> : null}
                  {a.status !== "revoked" ? <TwoStepConfirmButton label="Thu hồi" confirmLabel="Xác nhận thu hồi" confirmAriaLabel={`Xác nhận thu hồi ${a.accountNo}`} onConfirm={() => revoke(a)} /> : null}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      ) : null}
    </section>
  );
}
