"use client";
/** TrustStay badges (3b): one shareable check link per property; revoke kills it for guests. */
import { useEffect, useState } from "react";
import { ApiError, issueBadge, listProperties, revokeBadge, type ApiClient, type Property } from "@villasync/api-contract";
import { adminErrorMessage } from "../shared/admin_error_message";
import { useOptionalAuth } from "../auth/auth_context";
import { BUTTON_OUTLINE, TD, TH } from "../shared/control_classes";
import { ListEmpty, ListError, ListLoading } from "../shared/list_states";
import { TwoStepConfirmButton } from "../shared/two_step_confirm_button";

const clipboardCopy = (text: string) => navigator.clipboard.writeText(text);

type RowState = { url?: string; copied?: boolean; revoked?: boolean; error?: string; busy?: boolean };

function errorText(e: unknown): string {
  if (e instanceof ApiError && e.code === "no_verified_bank_account") return "Cần ít nhất 1 tài khoản nhận tiền đã xác minh (mục Tài khoản nhận tiền).";
  // A bare 404 (no JSON code) = the API has no TrustStay routes: TRUSTSTAY_* unset on the server.
  if (e instanceof ApiError && e.status === 404 && e.code === "unknown") return "TrustStay chưa được bật trên máy chủ (thiếu cấu hình TRUSTSTAY_*).";
  return `Không thực hiện được. ${adminErrorMessage(e)}`;
}

const storageKey = (hostId: number) => `villasync.host.truststay.${hostId}`;
function loadUrls(hostId: number): Record<number, RowState> {
  try {
    const raw = globalThis.sessionStorage?.getItem(storageKey(hostId));
    if (!raw) return {};
    const parsed = JSON.parse(raw) as Record<string, string>;
    return Object.fromEntries(Object.entries(parsed).map(([k, url]) => [Number(k), { url }]));
  } catch (e: unknown) {
    if (e instanceof Error) return {}; // storage blocked or a corrupt entry: start without the cached links
    throw e;
  }
}
function saveUrl(hostId: number, id: number, url: string | null) {
  try {
    const cur = JSON.parse(globalThis.sessionStorage?.getItem(storageKey(hostId)) || "{}") as Record<string, string>;
    if (url) cur[String(id)] = url;
    else delete cur[String(id)];
    globalThis.sessionStorage?.setItem(storageKey(hostId), JSON.stringify(cur));
  } catch (e: unknown) {
    if (!(e instanceof Error)) throw e; // storage blocked: the link just stays in memory
  }
}

export function TrustStayScreen({ api, copyText = clipboardCopy }: { api: ApiClient; copyText?: (text: string) => Promise<void> }) {
  const hostId = useOptionalAuth()?.me?.hostId ?? 0;
  const [properties, setProperties] = useState<Property[] | null>(null);
  const [rows, setRows] = useState<Record<number, RowState>>(() => loadUrls(hostId));
  const [error, setError] = useState<string | null>(null);
  const [reload, setReload] = useState(0);

  useEffect(() => {
    let cancelled = false;
    listProperties(api)
      .then((list) => !cancelled && setProperties(list))
      .catch((e: unknown) => !cancelled && setError(errorText(e)));
    return () => {
      cancelled = true;
    };
  }, [api, reload]);

  const set = (id: number, s: RowState) => setRows((prev) => ({ ...prev, [id]: s }));
  const issue = async (p: Property) => {
    setRows((prev) => ({ ...prev, [p.id]: { ...prev[p.id], busy: true, error: undefined } }));
    try {
      const url = (await issueBadge(api, p.id)).url;
      saveUrl(hostId, p.id, url);
      set(p.id, { url });
    } catch (e: unknown) {
      set(p.id, { error: errorText(e) });
    }
  };
  const revoke = async (p: Property) => {
    try {
      await revokeBadge(api, p.id);
      saveUrl(hostId, p.id, null);
      set(p.id, { revoked: true });
    } catch (e: unknown) {
      set(p.id, { error: errorText(e) });
    }
  };
  const copy = async (p: Property, url: string) => {
    try {
      await copyText(url);
      set(p.id, { url, copied: true });
    } catch (e: unknown) {
      set(p.id, { url, error: e instanceof Error ? "Không chép được, hãy chép tay." : "Không chép được." });
    }
  };

  return (
    <section className="space-y-5">
      <div className="space-y-1">
        <h1 className="text-balance text-2xl font-bold">TrustStay — chống fanpage giả</h1>
        <p className="max-w-3xl text-pretty text-slate-700">Gửi link badge cho khách hoặc gắn lên fanpage để khách kiểm tra đúng số tài khoản đã xác minh.</p>
      </div>
      {error ? <ListError message={error} onRetry={() => { setError(null); setReload((n) => n + 1); }} /> : null}
      {!properties && !error ? <ListLoading /> : null}
      {properties && properties.length === 0 ? <ListEmpty>Chưa có căn nào để cấp badge. Thêm căn ở mục Căn hộ trước.</ListEmpty> : null}
      {properties && properties.length > 0 ? (
        <div className="overflow-x-auto"><table className="min-w-full border-collapse">
          <thead><tr className="border-b border-slate-200"><th className={TH}>Căn</th><th className={TH}>Link badge</th><th className={TH}><span className="sr-only">Thao tác</span></th></tr></thead>
          <tbody>
            {properties.map((p) => {
              const s = rows[p.id] ?? {};
              return (
                <tr key={p.id} className="border-b border-slate-200">
                  <td className={`${TD} font-semibold`}>{p.name}</td>
                  <td className={TD}>
                    {s.url ? <p className="break-all font-mono text-sm">{s.url}</p> : null}
                    {s.copied ? <p role="status" className="text-sm font-semibold text-emerald-800">Đã chép link.</p> : null}
                    {s.revoked ? <p className="font-semibold text-red-700">Đã thu hồi — link cũ báo “thu hồi” cho khách.</p> : null}
                    {s.error ? <p role="alert" className="font-semibold text-red-700">{s.error}</p> : null}
                    {!s.url && !s.revoked && !s.error ? <p className="text-sm text-slate-600">Bấm “Lấy link badge” để xem hoặc tạo link hiện tại.</p> : null}
                  </td>
                  <td className={TD}>
                    <div className="flex flex-wrap justify-end gap-2">
                      <button type="button" disabled={Boolean(s.busy)} onClick={() => void issue(p)} className={BUTTON_OUTLINE}>{s.busy ? "Đang lấy..." : "Lấy link badge"}</button>
                      {s.url ? <button type="button" onClick={() => void copy(p, s.url ?? "")} className={BUTTON_OUTLINE}>{s.copied ? "Đã chép" : "Chép link"}</button> : null}
                      {!s.revoked ? (
                        <TwoStepConfirmButton label="Thu hồi badge" confirmLabel="Xác nhận" confirmAriaLabel={`Xác nhận thu hồi badge ${p.name}`} onConfirm={() => revoke(p)} />
                      ) : null}
                    </div>
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table></div>
      ) : null}
    </section>
  );
}
