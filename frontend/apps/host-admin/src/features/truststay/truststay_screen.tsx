"use client";
/** TrustStay badges (3b): one shareable check link per property; revoke kills it for guests. */
import { useEffect, useState } from "react";
import { ApiError, issueBadge, listProperties, revokeBadge, type ApiClient, type Property } from "@villasync/api-contract";
import { TwoStepConfirmButton } from "../shared/two_step_confirm_button";

const clipboardCopy = (text: string) => navigator.clipboard.writeText(text);

type RowState = { url?: string; revoked?: boolean; error?: string };

function errorText(e: unknown): string {
  if (e instanceof ApiError && e.code === "no_verified_bank_account") return "Cần ít nhất 1 tài khoản nhận tiền đã xác minh (mục Tài khoản nhận tiền).";
  return `Không thực hiện được (mã: ${e instanceof ApiError ? e.code : "network"}).`;
}

export function TrustStayScreen({ api, copyText = clipboardCopy }: { api: ApiClient; copyText?: (text: string) => Promise<void> }) {
  const [properties, setProperties] = useState<Property[] | null>(null);
  const [rows, setRows] = useState<Record<number, RowState>>({});
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let cancelled = false;
    listProperties(api)
      .then((list) => !cancelled && setProperties(list))
      .catch((e: unknown) => !cancelled && setError(errorText(e)));
    return () => {
      cancelled = true;
    };
  }, [api]);

  const set = (id: number, s: RowState) => setRows((prev) => ({ ...prev, [id]: s }));
  const issue = async (p: Property) => {
    try {
      set(p.id, { url: (await issueBadge(api, p.id)).url });
    } catch (e: unknown) {
      set(p.id, { error: errorText(e) });
    }
  };
  const revoke = async (p: Property) => {
    try {
      await revokeBadge(api, p.id);
      set(p.id, { revoked: true });
    } catch (e: unknown) {
      set(p.id, { error: errorText(e) });
    }
  };
  const copy = async (p: Property, url: string) => {
    try {
      await copyText(url);
    } catch (e: unknown) {
      set(p.id, { url, error: e instanceof Error ? "Không chép được, hãy chép tay." : "Không chép được." });
    }
  };

  return (
    <section className="space-y-4">
      <h1 className="text-2xl font-bold">TrustStay — chống fanpage giả</h1>
      <p>Gửi link badge cho khách (hoặc gắn lên fanpage): khách mở link trên miền VillaSync để thấy đúng số tài khoản đã xác minh của bạn.</p>
      {error ? <p role="alert" className="font-semibold text-red-700">{error}</p> : null}
      {properties ? (
        <table className="min-w-full border-collapse">
          <thead><tr className="bg-slate-100 text-left"><th className="px-3 py-2">Căn</th><th className="px-3 py-2">Link badge</th><th className="px-3 py-2">Thao tác</th></tr></thead>
          <tbody>
            {properties.map((p) => {
              const s = rows[p.id] ?? {};
              return (
                <tr key={p.id} className="border-b border-slate-200 align-top">
                  <td className="px-3 py-2 font-semibold">{p.name}</td>
                  <td className="px-3 py-2">
                    {s.url ? <p className="break-all font-mono text-sm">{s.url}</p> : null}
                    {s.revoked ? <p className="font-semibold text-red-700">Đã thu hồi — link cũ báo “thu hồi” cho khách.</p> : null}
                    {s.error ? <p role="alert" className="font-semibold text-red-700">{s.error}</p> : null}
                  </td>
                  <td className="space-x-2 px-3 py-2">
                    <button type="button" onClick={() => void issue(p)} className="rounded-lg bg-emerald-800 px-3 py-1 font-semibold text-white">Lấy link badge</button>
                    {s.url ? <button type="button" onClick={() => void copy(p, s.url ?? "")} className="rounded-lg border border-emerald-800 px-3 py-1 font-semibold text-emerald-900">Chép link</button> : null}
                    <TwoStepConfirmButton label="Thu hồi badge" confirmLabel="Xác nhận" confirmAriaLabel={`Xác nhận thu hồi badge ${p.name}`} onConfirm={() => revoke(p)} />
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      ) : null}
    </section>
  );
}
