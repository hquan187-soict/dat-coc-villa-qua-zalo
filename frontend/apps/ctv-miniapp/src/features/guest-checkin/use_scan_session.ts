/**
 * One scan at a time for the check-in screen. A one-shot port resolves straight to the QR text. A
 * viewfinder scanner first hands back its controller: `video` is then set for the screen to mount,
 * and the camera is stopped on success, timeout, cancel, and when the screen unmounts.
 */
import { useCallback, useEffect, useRef, useState } from "react";
import { SCAN_CANCELLED, SCAN_TIMEOUT } from "./scan_loop";
import type { ScanController, Scanner } from "./scan_port";

const SCAN_BUSY = "scan_busy";

/** Text for a failed scan, or null when there is nothing to tell the user (they cancelled). */
export function scanErrorMessage(e: unknown): string | null {
  const code = e instanceof Error ? e.message : "";
  if (code === SCAN_CANCELLED || code === SCAN_BUSY) return null;
  if (code === SCAN_TIMEOUT) return "Chưa thấy mã QR. Đưa thẻ gần hơn, nơi đủ sáng, rồi thử lại hoặc nhập tay.";
  if (e instanceof Error && e.name === "NotAllowedError") return "Chưa có quyền dùng camera. Cho phép camera rồi thử lại, hoặc nhập tay.";
  return `Không quét được (mã: ${failureCode(e)}). Thử lại hoặc nhập tay.`;
}

/**
 * A short technical code for an unexpected scan failure, so a report from a real phone says which
 * step broke (camera_unavailable, NotReadableError...). Letters and "_" only: no digit can pass,
 * so nothing read from a card can ever be echoed here.
 */
function failureCode(e: unknown): string {
  if (!(e instanceof Error)) return "unknown";
  const code = e.name !== "Error" ? e.name : e.message;
  return /^[A-Za-z_]{1,40}$/.test(code) ? code : "unknown";
}

export function useScanSession(scan: Scanner, active = true) {
  const [video, setVideo] = useState<HTMLVideoElement | null>(null);
  const activeRef = useRef<ScanController | null>(null);
  const opening = useRef(false);
  const mounted = useRef(true);
  const isActive = useRef(active);
  isActive.current = active;

  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
      activeRef.current?.cancel(); // leaving the screen stops the camera
    };
  }, []);

  useEffect(() => {
    isActive.current = active;
    if (!active) activeRef.current?.cancel();
  }, [active]);

  useEffect(() => {
    const onVis = () => {
      if (document.hidden) activeRef.current?.cancel();
    };
    const onHide = () => {
      activeRef.current?.cancel();
    };
    document.addEventListener("visibilitychange", onVis);
    window.addEventListener("pagehide", onHide);
    return () => {
      document.removeEventListener("visibilitychange", onVis);
      window.removeEventListener("pagehide", onHide);
    };
  }, []);

  const run = useCallback(async (): Promise<string> => {
    if (!isActive.current) throw new Error(SCAN_CANCELLED);
    if (opening.current || activeRef.current) throw new Error(SCAN_BUSY);
    opening.current = true;
    let opened: string | ScanController;
    try {
      opened = await scan();
    } finally {
      opening.current = false;
    }
    if (typeof opened === "string") return opened;
    if (!mounted.current || !isActive.current || (typeof document !== "undefined" && document.hidden)) {
      opened.cancel(); // the camera opened after the tab was hidden or unmounted
      throw new Error(SCAN_CANCELLED);
    }
    activeRef.current = opened;
    setVideo(opened.videoElement);
    try {
      return await opened.start();
    } finally {
      activeRef.current = null;
      if (mounted.current) setVideo(null);
    }
  }, [scan]);

  const cancel = useCallback(() => activeRef.current?.cancel(), []);

  return { video, run, cancel };
}
