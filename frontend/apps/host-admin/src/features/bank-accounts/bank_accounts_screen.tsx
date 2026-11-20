"use client";
/** Host payout accounts (TrustStay 3a): declare, verify by a VF transfer, revoke. */
import { useCallback, useEffect, useState } from "react";
import { issueVerifyCode, listBankAccounts, revokeBankAccount, type ApiClient, type BankAccount, type VerifyChallenge } from "@villasync/api-contract";
import { formatVnDateTime } from "@villasync/vi-format";
import { adminErrorMessage } from "../shared/admin_error_message";
import { BUTTON_OUTLINE, TAG_NEUTRAL, TAG_OK, TAG_WARN, TD, TH } from "../shared/control_classes";
import { ListEmpty, ListError, ListLoading } from "../shared/list_states";
import { AddAccountForm } from "./add_account_form";
import { TwoStepConfirmButton } from "../shared/two_step_confirm_button";
import { VerifyChallengePanel } from "./verify_challenge_panel";

function StatusCell({ a }: { a: BankAccount }) {
  if (a.status === "verified") {
    return (
      <span className="inline-flex flex-wrap items-center gap-x-2 gap-y-1">
        <span className={TAG_OK}>Đã xác minh</span>
        {a.verifiedAt ? <span className="text-sm tabular-nums text-slate-600">{formatVnDateTime(a.verifiedAt)}</span> : null}
      </span>
    );
  }
  if (a.status === "revoked") return <span className={TAG_NEUTRAL}>Đã thu hồi</span>;
  return <span className={TAG_WARN}>Chờ xác minh</span>;
}

/** The line under the title: can guests pay a deposit at all? Counted from the rows. */
function Summary({ accounts }: { accounts: BankAccount[] }) {
  const verified = accounts.filter((a) => a.status === "verified").length;
  const pending = accounts.filter((a) => a.status === "pending").length;
  if (verified === 0) return <p className="font-semibold">Chưa tài khoản nào được xác minh: CTV chưa giữ căn được và khách chưa có nơi chuyển cọc.</p>;
  return <p className="text-pretty text-slate-700">Khách chuyển cọc vào {verified} tài khoản của bạn{pending > 0 ? `; ${pending} tài khoản còn chờ chuyển thử` : ""}.</p>;
}

export function BankAccountsScreen({ api }: { api: ApiClient }) {
  const [accounts, setAccounts] = useState<BankAccount[] | null>(null);
  const [challenge, setChallenge] = useState<{ accountNo: string; c: VerifyChallenge } | null>(null);
  const [verifyingId, setVerifyingId] = useState<number | null>(null);
  const [verifiedNotice, setVerifiedNotice] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [reload, setReload] = useState(0);

  useEffect(() => {
    let cancelled = false;
    listBankAccounts(api)
      .then((list) => {
        if (cancelled) return;
        setAccounts(list);
      })
      .catch((e: unknown) => !cancelled && setError(adminErrorMessage(e, "Không tải được danh sách tài khoản.")));
    return () => {
      cancelled = true;
    };
  }, [api, reload]);

  useEffect(() => {
    if (!challenge || !accounts) return;
    if (accounts.some((a) => a.accountNo === challenge.accountNo && a.status === "verified")) {
      setVerifiedNotice(`Đã xác minh tài khoản ${challenge.accountNo}.`);
      setChallenge(null);
    }
  }, [accounts, challenge]);

  const verify = async (a: BankAccount) => {
    if (verifyingId !== null) return;
    setVerifyingId(a.id);
    setError(null);
    setVerifiedNotice(null);
    try {
      setChallenge({ accountNo: a.accountNo, c: await issueVerifyCode(api, a.id) });
    } catch (e: unknown) {
      setError(adminErrorMessage(e, "Không tạo được mã xác minh."));
    } finally {
      setVerifyingId(null);
    }
  };
  const revoke = async (a: BankAccount) => {
    setVerifiedNotice(null);
    try {
      await revokeBankAccount(api, a.id);
      if (challenge?.accountNo === a.accountNo) setChallenge(null);
      setReload((n) => n + 1);
    } catch (e: unknown) {
      setError(adminErrorMessage(e, "Không thu hồi được tài khoản."));
    }
  };

  const refresh = useCallback(() => {
    setError(null);
    setReload((n) => n + 1);
  }, []);

  return (
    <section className="space-y-5">
      <div className="space-y-1">
        <h1 className="text-2xl font-bold">Tài khoản nhận tiền</h1>
        {accounts ? <Summary accounts={accounts} /> : null}
      </div>
      <div className="grid gap-8 lg:grid-cols-3 lg:items-start">
        <div className="space-y-4 lg:col-span-2">
          {error ? <ListError message={error} onRetry={refresh} /> : null}
          {verifiedNotice ? <p role="status" className="rounded-lg border border-emerald-300 bg-emerald-50 px-4 py-2 font-semibold text-emerald-900">{verifiedNotice}</p> : null}
          {challenge ? <VerifyChallengePanel challenge={challenge.c} accountNo={challenge.accountNo} onRefresh={refresh} onClose={() => setChallenge(null)} /> : null}
          {!accounts && !error ? <ListLoading /> : null}
          {accounts && accounts.length === 0 ? <ListEmpty>Chưa có tài khoản nào.</ListEmpty> : null}
          {accounts && accounts.length > 0 ? (
            <div className="overflow-x-auto"><table className="min-w-full border-collapse">
              <thead>
                <tr className="border-b border-slate-200">
                  <th className={TH}>Tài khoản · Trạng thái</th><th className={TH}><span className="sr-only">Thao tác</span></th>
                </tr>
              </thead>
              <tbody>
                {accounts.map((a) => (
                  <tr key={a.id} className="border-b border-slate-200">
                    <td className={TD}>
                      <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
                        <span className="font-mono font-semibold">{a.accountNo}</span>
                        <StatusCell a={a} />
                      </div>
                      <p className="mt-1 text-sm tabular-nums text-slate-600">{a.accountName} · BIN <span className="font-mono">{a.bankBin}</span></p>
                    </td>
                    <td className={TD}>
                      <div className="flex flex-wrap justify-end gap-2">
                        {a.status === "pending" ? <button type="button" disabled={verifyingId !== null} onClick={() => void verify(a)} className={BUTTON_OUTLINE}>{verifyingId === a.id ? "Đang tạo mã…" : "Xác minh"}</button> : null}
                        {a.status !== "revoked" ? (
                          <TwoStepConfirmButton
                            label="Thu hồi"
                            confirmLabel="Xác nhận thu hồi"
                            confirmAriaLabel={`Xác nhận thu hồi ${a.accountNo}`}
                            warning={a.status === "verified" && accounts.filter((x) => x.status === "verified").length === 1 ? "STK xác minh cuối — thu hồi sẽ tạm dừng giữ căn." : undefined}
                            onConfirm={() => revoke(a)}
                          />
                        ) : null}
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table></div>
          ) : null}
        </div>
        <AddAccountForm api={api} onAdded={() => setReload((n) => n + 1)} />
      </div>
    </section>
  );
}
