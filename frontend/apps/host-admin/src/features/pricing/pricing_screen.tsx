"use client";
/** Pricing page for one property: base rates form, dated overrides (list + delete + batch add). */
import { useCallback, useEffect, useState } from "react";
import { deleteRateOverride, getPricing, listProperties, type ApiClient, type PricingView } from "@villasync/api-contract";
import { formatNightLabelWithYear, formatVnd } from "@villasync/vi-format";
import Link from "next/link";
import { adminErrorMessage } from "../shared/admin_error_message";
import { PANEL, TEXT_ACTION } from "../shared/control_classes";
import { ListError, ListLoading } from "../shared/list_states";
import { TwoStepConfirmButton } from "../shared/two_step_confirm_button";
import { OverrideForm } from "./override_form";
import { PricingForm } from "./pricing_form";

export function PricingScreen({ api, propertyId, today }: { api: ApiClient; propertyId: number; today: string }) {
  const [view, setView] = useState<PricingView | null>(null);
  const [propertyName, setPropertyName] = useState<string | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [actionError, setActionError] = useState<string | null>(null);
  const reload = useCallback(() => {
    setLoadError(null);
    getPricing(api, propertyId).then(setView).catch((e: unknown) => setLoadError(`Không tải được giá. ${adminErrorMessage(e)}`));
  }, [api, propertyId]);
  useEffect(reload, [reload]);
  useEffect(() => {
    let cancelled = false;
    listProperties(api)
      .then((ps) => { if (!cancelled) setPropertyName(ps.find((p) => p.id === propertyId)?.name ?? `#${propertyId}`); })
      .catch(() => { if (!cancelled) setPropertyName(`#${propertyId}`); });
    return () => { cancelled = true; };
  }, [api, propertyId]);

  const remove = async (night: string) => {
    setActionError(null);
    try {
      await deleteRateOverride(api, propertyId, night);
      reload();
    } catch (e: unknown) {
      setActionError(`Không xóa được giá ngày ${formatNightLabelWithYear(night)}. ${adminErrorMessage(e)}`);
    }
  };

  if (loadError) return <ListError message={loadError} onRetry={reload} />;
  if (!view) return <div aria-busy="true"><ListLoading rows={2} /></div>;
  return (
    <section className="space-y-5">
      <div className="space-y-1">
        <Link href="/properties" className={TEXT_ACTION}>‹ Căn hộ</Link>
        <h1 className="text-2xl font-bold">{propertyName ? `Giá căn ${propertyName}` : "Giá căn"}</h1>
        {view.pricing ? (
          <p className="text-slate-700">Ngày thường {formatVnd(view.pricing.weekdayRate)}, cuối tuần {formatVnd(view.pricing.weekendRate)}, cọc {view.pricing.depositPercent}%. {view.overrides.length} đêm có giá riêng.</p>
        ) : (
          <p className="font-semibold text-amber-900">Chưa cài giá: CTV chưa giữ căn này được.</p>
        )}
      </div>
      <div className="space-y-6">
        <div className={`${PANEL} space-y-3`}>
          <h2 className="text-lg font-semibold">Giá thường</h2>
          <PricingForm api={api} propertyId={propertyId} initial={view.pricing} onSaved={reload} />
        </div>
        <div className={`${PANEL} space-y-3`}>
          <h2 className="text-balance text-lg font-semibold">Giá riêng theo ngày</h2>
          <OverrideForm api={api} propertyId={propertyId} today={today} onSaved={reload} />
          {actionError ? <p role="alert" className="font-semibold text-red-700">{actionError}</p> : null}
          {view.overrides.length === 0 ? <p className="text-sm text-slate-600">Chưa có đêm nào đặt giá riêng.</p> : null}
          <ul className="divide-y divide-slate-200">
            {view.overrides.map((o) => (
              <li key={o.night} className="flex items-center justify-between gap-3 py-2">
                <span className="tabular-nums">{formatNightLabelWithYear(o.night)} · {formatVnd(o.rate)}</span>
                <TwoStepConfirmButton
                  label="Xóa"
                  confirmLabel="Xác nhận xóa"
                  confirmAriaLabel={`Xác nhận xóa giá ${formatNightLabelWithYear(o.night)}`}
                  onConfirm={() => remove(o.night)}
                />
              </li>
            ))}
          </ul>
        </div>
      </div>
    </section>
  );
}
