/**
 * Guest check-in state (TASK 4): arrivals roster + a per-booking scan/manual -> confirm -> submit
 * flow. Decoded CCCD lives only in `pending` and is cleared on submit or cancel (C8).
 */
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { listArrivals, submitCheckin, type ApiClient, type Arrival } from "@villasync/api-contract";
import type { PendingCheckin } from "./confirm_card";
import { decodeScannedCccd, validateManualCccd } from "./decode_cccd";
import type { ScanPort } from "./scan_port";

type Stage = { view: "list" } | { view: "confirm"; booking: Arrival; pending: PendingCheckin };

export function useGuestCheckin(api: ApiClient, scan: ScanPort, haptic: () => void, today: () => string) {
  const [arrivals, setArrivals] = useState<Arrival[] | null>(null);
  const [stage, setStage] = useState<Stage>({ view: "list" });
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [done, setDone] = useState<string | null>(null);
  const [reload, setReload] = useState(0);
  const alive = useRef(true);

  useEffect(() => {
    alive.current = true;
    listArrivals(api, today())
      .then((list) => alive.current && setArrivals(list))
      .catch(() => alive.current && setError("Không tải được danh sách khách đến."));
    return () => {
      alive.current = false;
    };
  }, [api, today, reload]);

  const toConfirm = (booking: Arrival, pending: PendingCheckin) => {
    setError(null);
    setStage({ view: "confirm", booking, pending });
  };
  const cancel = useCallback(() => {
    setStage({ view: "list" }); // drops `pending` -> decoded CCCD leaves memory
    setError(null);
  }, []);

  const scanFor = async (booking: Arrival) => {
    setError(null);
    setDone(null);
    let raw: string;
    try {
      raw = await scan();
    } catch {
      setError("Không quét được. Thử lại hoặc nhập tay.");
      return;
    }
    try {
      toConfirm(booking, decodeScannedCccd(raw));
    } catch {
      setError("Mã QR không đọc được hoặc không hợp lệ. Thử lại hoặc nhập tay.");
    }
  };

  const manualFor = (booking: Arrival, entry: PendingCheckin) => {
    try {
      toConfirm(booking, validateManualCccd(entry));
    } catch {
      setError("Số CCCD không hợp lệ.");
    }
  };

  const confirm = useCallback(async () => {
    if (stage.view !== "confirm") return;
    const { booking, pending } = stage;
    setBusy(true);
    setError(null);
    try {
      await submitCheckin(api, booking.bookingId, pending.idNumber, pending.fullName);
      haptic();
      setDone(`Đã check-in ${booking.propertyName}.`);
      setStage({ view: "list" }); // clear pending
      setReload((n) => n + 1);
    } catch {
      setError("Không gửi được check-in. Thử lại.");
    } finally {
      setBusy(false);
    }
  }, [api, haptic, stage]);

  return useMemo(() => ({ arrivals, stage, error, busy, done, scanFor, manualFor, confirm, cancel }), [arrivals, stage, error, busy, done, confirm, cancel]);
}
