/** "Khách đến" tab: pick an arriving booking, scan its CCCD (or type it), confirm, check in. */
import { useState } from "react";
import { Box, Button, Text } from "zmp-ui";
import type { ApiClient, Arrival } from "@villasync/api-contract";
import { ConfirmCard } from "./confirm_card";
import { ManualEntryForm } from "./manual_entry_form";
import type { ScanPort } from "./scan_port";
import { useGuestCheckin } from "./use_guest_checkin";

export interface GuestCheckinProps {
  api: ApiClient;
  scan: ScanPort;
  haptic: () => void;
  today: () => string;
}

export function GuestCheckinScreen({ api, scan, haptic, today }: GuestCheckinProps) {
  const s = useGuestCheckin(api, scan, haptic, today);
  const [open, setOpen] = useState<Arrival | null>(null);
  const [manual, setManual] = useState(false);

  if (s.stage.view === "confirm") {
    return <ConfirmCard pending={s.stage.pending} propertyName={s.stage.booking.propertyName} busy={s.busy} onConfirm={() => void s.confirm()} onCancel={s.cancel} />;
  }

  const pick = (a: Arrival) => {
    setOpen(a);
    setManual(false);
  };

  return (
    <Box p={4} className="ctv-screen ctv-page">
      <Text.Title size="large">Khách đến hôm nay</Text.Title>
      {s.done ? <p className="ctv-banner ctv-banner-ok" role="status">{s.done}</p> : null}
      {s.error ? <p role="alert">{s.error}</p> : null}
      {s.arrivals && s.arrivals.length === 0 ? <p className="ctv-summary">Chưa có khách đến hôm nay.</p> : null}
      <ul className="ctv-nights">
        {(s.arrivals ?? []).map((a) => (
          <li key={a.bookingId}>
            <Button fullWidth size="large" variant={open?.bookingId === a.bookingId ? "primary" : "secondary"} onClick={() => pick(a)}>
              {a.propertyName} · {a.guestName}
              {a.checkedInAt ? ` · Đã check-in lúc ${new Date(a.checkedInAt).toLocaleTimeString("vi-VN", { timeZone: "Asia/Ho_Chi_Minh", hour: "2-digit", minute: "2-digit" })}` : ""}
            </Button>
            {open?.bookingId === a.bookingId ? (
              <div className="ctv-checkin-actions">
                <Button fullWidth size="large" onClick={() => void s.scanFor(a)}>Quét CCCD</Button>
                <Button fullWidth size="large" variant="tertiary" onClick={() => setManual((m) => !m)}>Nhập tay</Button>
                {manual ? <ManualEntryForm onSubmit={(entry) => s.manualFor(a, entry)} /> : null}
              </div>
            ) : null}
          </li>
        ))}
      </ul>
    </Box>
  );
}
