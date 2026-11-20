"use client";
/**
 * Compact 4-step readiness strip on CalendarScreen: connects the prerequisites a Host must finish
 * before CTVs can hold a room (Properties -> Pricing -> Verified Bank Account -> Active CTV).
 */
import Link from "next/link";
import { useEffect, useState } from "react";
import { getPricing, listBankAccounts, listCtvs, type ApiClient, type Property } from "@villasync/api-contract";
import { PANEL, TAG_OK, TAG_WARN, TEXT_ACTION } from "./control_classes";

interface Readiness {
  unpricedId: number | null;
  verifiedBanks: number;
  activeCtvs: number;
}

export function HostReadinessBar({ api, properties }: { api: ApiClient; properties: Property[] }) {
  const [state, setState] = useState<Readiness | null>(null);
  const sample = properties.slice(0, 20);
  const sampleKey = sample.map((p) => p.id).join(",");

  useEffect(() => {
    let cancelled = false;
    Promise.all([
      listBankAccounts(api),
      listCtvs(api),
      Promise.all(sample.map((p) => getPricing(api, p.id).then((v) => (v.pricing === null ? p.id : null)))),
    ])
      .then(([accounts, ctvs, pricingIds]) => {
        if (cancelled) return;
        setState({
          unpricedId: pricingIds.find((id) => id !== null) ?? null,
          verifiedBanks: accounts.filter((a) => a.status === "verified").length,
          activeCtvs: ctvs.filter((c) => c.revokedAt === null).length,
        });
      })
      .catch(() => {
        // Optional strip: a failed check hides it instead of blocking the calendar.
        if (!cancelled) setState(null);
      });
    return () => { cancelled = true; };
  }, [api, sampleKey]);

  if (!state) return null;
  const steps = [
    { done: properties.length > 0, label: "1. Thêm căn", href: "/properties" },
    { done: properties.length > 0 && state.unpricedId === null, label: "2. Cài giá", href: state.unpricedId ? `/properties/${state.unpricedId}/pricing` : "/properties" },
    { done: state.verifiedBanks > 0, label: "3. Xác minh STK", href: "/bank-accounts" },
    { done: state.activeCtvs > 0, label: "4. Mời CTV", href: "/ctvs" },
  ];
  const pending = steps.filter((s) => !s.done);
  if (pending.length === 0) return null;

  return (
    <aside aria-label="Tiến độ thiết lập" className={`${PANEL} flex flex-wrap items-center justify-between gap-3`}>
      <div className="flex flex-wrap items-center gap-2">
        <span className={TAG_WARN}>Cần hoàn tất trước khi CTV giữ căn</span>
        <span className="text-sm text-slate-700">Còn {pending.length}/4 bước:</span>
      </div>
      <div className="flex flex-wrap items-center gap-3">
        {steps.map((s) => (
          s.done
            ? <span key={s.label} className={TAG_OK}>{s.label}</span>
            : <Link key={s.label} href={s.href} className={TEXT_ACTION}>{s.label}</Link>
        ))}
      </div>
    </aside>
  );
}
