"use client";
/** CTVs of this Host (host_members role=ctv); revoked members stay listed, marked. Invite + revoke (TASK 2/6). */
import { useEffect, useState } from "react";
import { ApiError, listCtvs, type ApiClient, type Ctv } from "@villasync/api-contract";
import { formatVnDateTime } from "@villasync/vi-format";
import { InvitePanel } from "./invite_panel";
import { RevokeCtvButton } from "./revoke_ctv_button";

export function CtvListScreen({ api }: { api: ApiClient }) {
  const [ctvs, setCtvs] = useState<Ctv[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [reload, setReload] = useState(0);

  useEffect(() => {
    let cancelled = false;
    listCtvs(api)
      .then((list) => !cancelled && setCtvs(list))
      .catch((e: unknown) => !cancelled && setError(`Không tải được danh sách (mã: ${e instanceof ApiError ? e.code : "network"}).`));
    return () => {
      cancelled = true;
    };
  }, [api, reload]);

  return (
    <section className="space-y-4">
      <h1 className="text-2xl font-bold">Cộng tác viên</h1>
      <InvitePanel api={api} />
      {error ? <p role="alert" className="font-semibold text-red-700">{error}</p> : null}
      {ctvs && ctvs.length === 0 ? <p>Chưa có CTV nào.</p> : null}
      {ctvs && ctvs.length > 0 ? (
        <table className="min-w-full border-collapse">
          <thead>
            <tr className="bg-slate-100 text-left">
              <th className="px-3 py-2">Tên</th><th className="px-3 py-2">Mã người dùng</th><th className="px-3 py-2">Tham gia</th><th className="px-3 py-2">Trạng thái</th><th className="px-3 py-2">Thao tác</th>
            </tr>
          </thead>
          <tbody>
            {ctvs.map((c) => (
              <tr key={c.userId} className="border-b border-slate-200">
                <td className="px-3 py-2 font-semibold">{c.displayName}</td>
                <td className="px-3 py-2 font-mono text-sm">{c.userId}</td>
                <td className="px-3 py-2">{formatVnDateTime(c.createdAt)}</td>
                <td className={`px-3 py-2 font-semibold ${c.revokedAt ? "text-red-700" : "text-emerald-800"}`}>{c.revokedAt ? "Đã thu hồi" : "Đang hoạt động"}</td>
                <td className="px-3 py-2">
                  {c.revokedAt ? null : <RevokeCtvButton api={api} userId={c.userId} displayName={c.displayName} onRevoked={() => setReload((n) => n + 1)} />}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      ) : null}
    </section>
  );
}
