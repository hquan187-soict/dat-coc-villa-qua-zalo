/** "Khách đến" tab: pick an arriving booking, scan its CCCD (or type it), confirm, check in. */
import { useState } from "react";
import { Box, Button } from "zmp-ui";
import type { ApiClient, Arrival } from "@villasync/api-contract";
import { formatVnTime } from "@villasync/vi-format";
import { ConfirmCard } from "./confirm_card";
import { ManualEntryForm } from "./manual_entry_form";
import type { Scanner } from "./scan_port";
import { useGuestCheckin } from "./use_guest_checkin";
import { ViewfinderOverlay } from "./viewfinder_overlay";

export interface GuestCheckinProps {
  api: ApiClient;
  /** One-shot port, or a viewfinder scanner (camera + multi-frame loop). */
  scan: Scanner;
  active?: boolean;
  haptic: () => void;
  today: () => string;
}

/** Guests still waiting come first; the ones already checked in sink to the bottom. */
const waitingFirst = (list: Arrival[]) => [...list].sort((x, y) => Number(x.checkedInAt !== null) - Number(y.checkedInAt !== null));

export function GuestCheckinScreen({ api, scan, active = true, haptic, today }: GuestCheckinProps) {
  const s = useGuestCheckin(api, scan, haptic, today, active);
  const [open, setOpen] = useState<Arrival | null>(null);
  const [manual, setManual] = useState(false);

  if (s.scanVideo) return <ViewfinderOverlay video={s.scanVideo} onCancel={s.cancelScan} />;
  if (s.stage.view === "confirm") {
    const onConfirm = async () => {
      if (await s.confirm()) {
        setOpen(null);
        setManual(false);
      }
    };
    return (
      <ConfirmCard
        pending={s.stage.pending}
        booking={s.stage.booking}
        busy={s.busy}
        error={s.error}
        onConfirm={() => void onConfirm()}
        onCancel={s.cancel}
      />
    );
  }

  const pick = (a: Arrival) => {
    s.clearError();
    setOpen(a);
    setManual(false);
  };

  return (
    <Box p={4} className="ctv-screen ctv-screen-list">
      <h1 className="ctv-title">{s.dayOffset === 0 ? "Khách đến hôm nay" : "Khách đến hôm qua"}</h1>
      <div className="ctv-day-switch" role="group" aria-label="Chọn ngày khách đến">
        <Button size="large" variant={s.dayOffset === 0 ? "primary" : "secondary"} aria-pressed={s.dayOffset === 0}
          onClick={() => { setOpen(null); s.switchDay(0); }}>Hôm nay</Button>
        <Button size="large" variant={s.dayOffset === -1 ? "primary" : "secondary"} aria-pressed={s.dayOffset === -1}
          onClick={() => { setOpen(null); s.switchDay(-1); }}>Hôm qua</Button>
      </div>
      {s.arrivals && s.arrivals.length > 0 ? (
        <p className="ctv-queue-count">Còn <strong>{s.arrivals.filter((a) => !a.checkedInAt).length}</strong> khách chờ check-in · {s.arrivals.length} khách</p>
      ) : null}
      {s.done ? <p className="ctv-banner ctv-banner-ok" role="status">{s.done}</p> : null}
      {s.error && !open ? (
        <div className="ctv-banner ctv-banner-warn" role="alert">
          <p>{s.error}</p>
          <button type="button" className="ctv-retry" onClick={s.retryLoad}>Tải lại</button>
        </div>
      ) : null}
      {s.arrivals === null && !s.error ? (
        <div aria-busy="true">
          <p className="ctv-sub">Đang tải danh sách khách đến…</p>
          <ul className="ctv-picks" aria-hidden="true">
            <li><span className="ctv-pick ctv-skeleton" /></li>
            <li><span className="ctv-pick ctv-skeleton" /></li>
          </ul>
        </div>
      ) : null}
      {s.arrivals && s.arrivals.length === 0 ? <p className="ctv-empty">Chưa có khách đến trong ngày này.</p> : null}
      <ul className="ctv-nights">
        {waitingFirst(s.arrivals ?? []).map((a) => {
          const selected = open?.bookingId === a.bookingId && !a.checkedInAt;
          return (
            <li key={a.bookingId}>
              {/* A native two-line button: a zmp Button keeps its label on one line, which pushed the
                  whole list past the right edge of a real phone (2026-11-12). */}
              <button type="button" disabled={Boolean(a.checkedInAt)} aria-expanded={a.checkedInAt ? undefined : selected}
                className={`ctv-arrival${selected ? " ctv-arrival-on" : ""}`} onClick={() => pick(a)}>
                <span className="ctv-arrival-name">{a.guestName}</span>
                <span className="ctv-arrival-meta">{a.propertyName} · phòng {a.rooms.map((r) => r + 1).join(", ")}</span>
                {a.checkedInAt ? <span className="ctv-arrival-done">Đã check-in lúc {formatVnTime(a.checkedInAt)}</span> : null}
              </button>
              {selected ? (
                <div className="ctv-checkin-actions">
                  {s.error ? <p role="alert" className="ctv-banner ctv-banner-warn">{s.error}</p> : null}
                  <Button fullWidth size="large" onClick={() => void s.scanFor(a)}>Quét CCCD</Button>
                  <Button fullWidth size="large" variant="secondary" onClick={() => { s.clearError(); setManual((m) => !m); }}>Nhập tay</Button>
                  {manual ? <ManualEntryForm key={a.bookingId} defaultFullName={a.guestName} onSubmit={(entry) => s.manualFor(a, entry)} /> : null}
                </div>
              ) : null}
            </li>
          );
        })}
      </ul>
    </Box>
  );
}
