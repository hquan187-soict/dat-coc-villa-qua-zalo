/**
 * Guest check-in state: arrivals roster + a per-booking scan/manual -> confirm -> submit
 * flow. Decoded CCCD lives only in `pending` and is cleared on submit or cancel. While a
 * viewfinder scan runs, `scanVideo` is the live camera element for the screen to show.
 */
import { useCallback, useEffect, useMemo, useState } from "react";
import { ApiError, listArrivals, submitCheckin, type ApiClient, type Arrival } from "@villasync/api-contract";
import { addDays } from "../ctv-calendar/night_selection";
import type { PendingCheckin } from "./confirm_card";
import { decodeScannedCccd, validateManualCccd } from "./decode_cccd";
import type { Scanner } from "./scan_port";
import { scanErrorMessage, useScanSession } from "./use_scan_session";

const CHECKIN_CODES: Record<string, string> = {
  already_checked_in: "Khách này đã check-in rồi.",
  booking_not_found: "Không tìm thấy booking.",
  checkin_not_allowed: "Chưa thể check-in booking này.",
  invalid_cccd: "Số CCCD không hợp lệ.",
  invalid_guest_profile: "Thông tin hồ sơ không hợp lệ.",
};

type Stage = { view: "list" } | { view: "confirm"; booking: Arrival; pending: PendingCheckin };

export function useGuestCheckin(api: ApiClient, scan: Scanner, haptic: () => void, today: () => string, active = true) {
  const { video: scanVideo, run: runScan, cancel: cancelScan } = useScanSession(scan, active);
  const [dayOffset, setDayOffset] = useState<0 | -1>(0);
  const [arrivals, setArrivals] = useState<Arrival[] | null>(null);
  const [stage, setStage] = useState<Stage>({ view: "list" });
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [done, setDone] = useState<string | null>(null);
  const [reload, setReload] = useState(0);
  const activeDay = dayOffset === 0 ? today() : addDays(today(), -1);

  useEffect(() => {
    let cancelled = false;
    const ac = new AbortController();
    listArrivals(api, activeDay, ac.signal)
      .then((list) => {
        if (!cancelled) setArrivals(list);
      })
      .catch((e: unknown) => {
        if (cancelled || (e instanceof Error && e.name === "AbortError")) return;
        setError("Không tải được danh sách khách đến.");
      });
    return () => {
      cancelled = true;
      ac.abort();
    };
  }, [api, activeDay, reload]);

  const toConfirm = useCallback((booking: Arrival, pending: PendingCheckin) => {
    setError(null);
    setStage({ view: "confirm", booking, pending });
  }, []);
  const cancel = useCallback(() => {
    setStage({ view: "list" }); // drops `pending` -> decoded CCCD leaves memory
    setError(null);
  }, []);

  const scanFor = useCallback(async (booking: Arrival) => {
    setError(null);
    setDone(null);
    let raw: string;
    try {
      raw = await runScan();
    } catch (e: unknown) {
      const message = scanErrorMessage(e); // null = the CTV cancelled: nothing to report
      if (message !== null) setError(message);
      return;
    }
    try {
      toConfirm(booking, decodeScannedCccd(raw));
    } catch {
      setError("Mã QR không đọc được hoặc không hợp lệ. Thử lại hoặc nhập tay.");
    }
  }, [runScan, toConfirm]);

  const manualFor = useCallback((booking: Arrival, entry: PendingCheckin) => {
    try {
      toConfirm(booking, validateManualCccd(entry));
    } catch {
      setError("Số CCCD không hợp lệ.");
    }
  }, [toConfirm]);

  const confirm = useCallback(async (): Promise<boolean> => {
    if (stage.view !== "confirm") return false;
    const { booking, pending } = stage;
    setBusy(true);
    setError(null);
    try {
      await submitCheckin(api, booking.bookingId, pending);
      haptic();
      const nowIso = new Date().toISOString();
      setArrivals((prev) => (prev ? prev.map((x) => (x.bookingId === booking.bookingId ? { ...x, checkedInAt: nowIso } : x)) : prev));
      setDone(`Đã check-in ${pending.fullName} tại ${booking.propertyName}.`);
      setStage({ view: "list" }); // clear pending
      setReload((n) => n + 1);
      return true;
    } catch (e: unknown) {
      setError(e instanceof ApiError ? (CHECKIN_CODES[e.code] ?? "Không gửi được check-in. Thử lại.") : "Không gửi được check-in. Thử lại.");
      return false;
    } finally {
      setBusy(false);
    }
  }, [api, haptic, stage]);

  const retryLoad = useCallback(() => {
    setError(null);
    setDone(null);
    setReload((n) => n + 1);
  }, []);

  const switchDay = useCallback((next: 0 | -1) => {
    setError(null);
    setDone(null);
    setArrivals(null);
    setDayOffset(next);
  }, []);
  const clearError = useCallback(() => setError(null), []);

  return useMemo(
    () => ({ arrivals, dayOffset, stage, error, busy, done, scanVideo, retryLoad, switchDay, scanFor, manualFor, confirm, cancel, cancelScan, clearError }),
    [arrivals, dayOffset, stage, error, busy, done, scanVideo, retryLoad, switchDay, scanFor, manualFor, confirm, cancel, cancelScan, clearError],
  );
}
