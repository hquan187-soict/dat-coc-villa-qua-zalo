"use client";
/** Pricing page for one property: base rates form, dated overrides (list + delete + batch add). */
import { useCallback, useEffect, useState } from "react";
import { ApiError, deleteRateOverride, getPricing, type ApiClient, type PricingView } from "@villasync/api-contract";
import { formatNightLabel, formatVnd } from "@villasync/vi-format";
import { OverrideForm } from "./override_form";
import { PricingForm } from "./pricing_form";

export function PricingScreen({ api, propertyId, today }: { api: ApiClient; propertyId: number; today: string }) {
  const [view, setView] = useState<PricingView | null>(null);
  const [error, setError] = useState<string | null>(null);
  const reload = useCallback(() => {
    getPricing(api, propertyId).then(setView).catch((e: unknown) => setError(`Không tải được giá (mã: ${e instanceof ApiError ? e.code : "network"}).`));
  }, [api, propertyId]);
  useEffect(reload, [reload]);

  const remove = async (night: string) => {
    try {
      await deleteRateOverride(api, propertyId, night);
      reload();
    } catch (e: unknown) {
      setError(`Xóa thất bại (mã: ${e instanceof ApiError ? e.code : "network"}).`);
    }
  };

  if (error) return <p role="alert" className="font-semibold text-red-700">{error}</p>;
  if (!view) return <p aria-busy="true">Đang tải…</p>;
  return (
    <section className="grid gap-8 md:grid-cols-2">
      <div className="space-y-3">
        <h1 className="text-2xl font-bold">Giá căn #{propertyId}</h1>
        {view.pricing ? null : <p className="font-semibold text-amber-800">Chưa cài giá: CTV chưa giữ căn được (409 pricing_not_configured).</p>}
        <PricingForm api={api} propertyId={propertyId} initial={view.pricing} onSaved={reload} />
      </div>
      <div className="space-y-3">
        <h2 className="text-xl font-bold">Giá theo ngày (ưu tiên hơn giá thường)</h2>
        <OverrideForm api={api} propertyId={propertyId} today={today} onSaved={reload} />
        <ul className="divide-y divide-slate-200">
          {view.overrides.map((o) => (
            <li key={o.night} className="flex items-center justify-between py-2">
              <span>{formatNightLabel(o.night)} · {formatVnd(o.rate)}</span>
              <button type="button" className="rounded border border-red-700 px-3 py-1 text-red-800" onClick={() => void remove(o.night)}>Xóa</button>
            </li>
          ))}
        </ul>
      </div>
    </section>
  );
}
