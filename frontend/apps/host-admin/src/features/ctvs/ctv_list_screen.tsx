"use client";
/** CTVs of this Host (host_members role=ctv); revoked members stay listed, marked. Invite + revoke. */
import { useCallback, useEffect, useState } from "react";
import { listCtvs, type ApiClient, type Ctv } from "@villasync/api-contract";
import { formatVnDateTime } from "@villasync/vi-format";
import { adminErrorMessage } from "../shared/admin_error_message";
import { TAG_NEUTRAL, TAG_OK, TD, TH } from "../shared/control_classes";
import { ListEmpty, ListError, ListLoading } from "../shared/list_states";
import { InvitePanel } from "./invite_panel";
import { PendingInvitesPanel } from "./pending_invites_panel";
import { RevokeCtvButton } from "./revoke_ctv_button";

/** The line under the title: who can hold rooms for this Host right now, counted from the rows. */
function Summary({ ctvs }: { ctvs: Ctv[] }) {
  const revoked = ctvs.filter((c) => c.revokedAt).length;
  return <p className="text-slate-700">{ctvs.length - revoked} CTV đang được giữ căn thay bạn{revoked > 0 ? `, ${revoked} người đã bị thu hồi quyền` : ""}.</p>;
}

export function CtvListScreen({ api }: { api: ApiClient }) {
  const [ctvs, setCtvs] = useState<Ctv[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [reload, setReload] = useState(0);
  const [inviteReload, setInviteReload] = useState(0);
  const [cancelledInvites, setCancelledInvites] = useState<string[]>([]);
  const onInviteCancelled = useCallback((id: string) => setCancelledInvites((ids) => [...ids, id]), []);

  useEffect(() => {
    let cancelled = false;
    listCtvs(api)
      .then((list) => !cancelled && setCtvs(list))
      .catch((e: unknown) => !cancelled && setError(adminErrorMessage(e, "Không tải được danh sách CTV.")));
    return () => {
      cancelled = true;
    };
  }, [api, reload]);

  return (
    <section className="space-y-5">
      <div className="space-y-1">
        <h1 className="text-2xl font-bold">Cộng tác viên</h1>
        {ctvs && ctvs.length > 0 ? <Summary ctvs={ctvs} /> : null}
      </div>
      <div className="grid gap-8 lg:grid-cols-3 lg:items-start">
        <div className="space-y-4 lg:col-span-2">
          {error ? <ListError message={error} onRetry={() => { setError(null); setReload((n) => n + 1); }} /> : null}
          {!ctvs && !error ? <ListLoading /> : null}
          {ctvs && ctvs.length === 0 ? <ListEmpty>Chưa có CTV nào.</ListEmpty> : null}
          {ctvs && ctvs.length > 0 ? (
            <div className="overflow-x-auto"><table className="min-w-full border-collapse">
              <thead>
                <tr className="border-b border-slate-200">
                  <th className={TH}>CTV · Trạng thái</th><th className={`${TH} hidden sm:table-cell`}>Tham gia</th><th className={TH}><span className="sr-only">Thao tác</span></th>
                </tr>
              </thead>
              <tbody>
                {ctvs.map((c) => (
                  <tr key={c.userId} className="border-b border-slate-200">
                    <td className={TD}>
                      <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
                        <span className="font-semibold">{c.displayName}</span>
                        <span className={c.revokedAt ? TAG_NEUTRAL : TAG_OK}>{c.revokedAt ? "Đã thu hồi" : "Đang hoạt động"}</span>
                      </div>
                      <p className="mt-1 break-all font-mono text-sm text-slate-600">{c.userId}</p>
                    </td>
                    <td className={`${TD} hidden whitespace-nowrap tabular-nums sm:table-cell`}>{formatVnDateTime(c.createdAt)}</td>
                    <td className={`${TD} text-right`}>
                      {c.revokedAt ? null : <RevokeCtvButton api={api} userId={c.userId} displayName={c.displayName} onRevoked={() => setReload((n) => n + 1)} />}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table></div>
          ) : null}
        </div>
        <div className="space-y-4">
          <InvitePanel api={api} onCreated={() => setInviteReload((n) => n + 1)} cancelledIds={cancelledInvites} />
          <PendingInvitesPanel api={api} reloadKey={inviteReload} onCancelled={onInviteCancelled} />
        </div>
      </div>
    </section>
  );
}
