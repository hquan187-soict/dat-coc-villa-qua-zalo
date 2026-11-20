"use client";
/** Pending CTV invites: the Host sees open codes by hash (never the raw code) and
 * can cancel one before it is used. Cancelling is a one-click destructive action with confirm. */
import { useCallback, useEffect, useState } from "react";
import { cancelInvite, listPendingInvites, type ApiClient, type PendingInvite } from "@villasync/api-contract";
import { formatVnDateTime } from "@villasync/vi-format";
import { adminErrorMessage } from "../shared/admin_error_message";
import { PANEL } from "../shared/control_classes";
import { ListError, ListLoading } from "../shared/list_states";
import { TwoStepConfirmButton } from "../shared/two_step_confirm_button";

export function PendingInvitesPanel({ api, reloadKey = 0, onCancelled }: { api: ApiClient; reloadKey?: number; onCancelled?: (id: string) => void }) {
  const [invites, setInvites] = useState<PendingInvite[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [tick, setTick] = useState(0);

  useEffect(() => {
    let cancelled = false;
    listPendingInvites(api)
      .then((list) => !cancelled && setInvites(list))
      .catch((e: unknown) => !cancelled && setError(adminErrorMessage(e, "Không tải được danh sách mã mời.")));
    return () => {
      cancelled = true;
    };
  }, [api, reloadKey, tick]);

  const retry = useCallback(() => {
    setError(null);
    setTick((n) => n + 1);
  }, []);

  const cancel = useCallback(
    async (id: string) => {
      setError(null);
      try {
        await cancelInvite(api, id);
        setTick((n) => n + 1);
        onCancelled?.(id);
      } catch (e: unknown) {
        setError(adminErrorMessage(e, "Không hủy được mã mời."));
      }
    },
    [api, onCancelled],
  );

  return (
    <div className={`${PANEL} space-y-3`}>
      <div className="space-y-1">
        <h2 className="text-lg font-semibold">Mã mời đang chờ</h2>
        <p className="text-sm text-slate-600">Máy chủ không lưu mã gốc. Mỗi dòng hiện “mã đối chiếu” in dưới mã lúc tạo (không phải đuôi của mã mời).</p>
      </div>
      {error ? <ListError message={error} onRetry={retry} /> : null}
      {invites === null && !error ? <ListLoading rows={2} /> : null}
      {invites && invites.length === 0 ? <p className="text-slate-700">Không có mã mời đang chờ.</p> : null}
      {invites && invites.length > 0 ? (
        <ul className="divide-y divide-slate-200">
          {invites.map((inv) => (
            <li key={inv.id} className="flex flex-wrap items-center justify-between gap-3 py-3 first:pt-0 last:pb-0">
              <span className="text-sm text-slate-700">
                <span className="font-mono text-base text-slate-900">…{inv.id.slice(-8)}</span> · tạo {formatVnDateTime(inv.createdAt)} · hết hạn {formatVnDateTime(inv.expiresAt)}
              </span>
              <TwoStepConfirmButton label="Hủy mã" confirmLabel="Xác nhận hủy" confirmAriaLabel={`Xác nhận hủy mã …${inv.id.slice(-8)}`} onConfirm={() => cancel(inv.id)} />
            </li>
          ))}
        </ul>
      ) : null}
    </div>
  );
}
