/**
 * Multi-frame scan loop for the zero-image path. Grabs a RAM frame, decodes it, and repeats every
 * ~250 ms until a QR is read, the caller cancels, or the 20 s budget runs out. A camera needs a
 * moment to focus, so the first frames usually miss. Every frame is zero-filled in
 * decodeCccdQrFromFrame's `finally`, hit or miss, and every exit closes the camera.
 */
import type { ScanController } from "./scan_port";
import { decodeCccdQrFromFrame, type BarcodeReader } from "./wasm_qr_decoder";

/**
 * A source of in-RAM frames that can be grabbed repeatedly and shows its live stream in
 * `videoElement`. `close` must stop the camera; it may be called more than once.
 */
export interface StreamingFrameSource {
  videoElement: HTMLVideoElement;
  grab(): Promise<ImageData>;
  close(): void;
}

export interface ScanTiming {
  /** Pause between a missed frame and the next grab. */
  intervalMs: number;
  /** Total budget for one scan. */
  timeoutMs: number;
}

export const DEFAULT_SCAN_TIMING: ScanTiming = { intervalMs: 250, timeoutMs: 20_000 };
export const SCAN_TIMEOUT = "scan_timeout";
export const SCAN_CANCELLED = "scan_cancelled";

function missCode(e: unknown): string {
  return e instanceof Error ? e.message : "scan_frame_failed";
}

/** Wrap an open source in a controller. The source is closed exactly once, on the first exit. */
export function createScanController(
  source: StreamingFrameSource,
  reader: BarcodeReader,
  timing: ScanTiming = DEFAULT_SCAN_TIMING,
): ScanController {
  let stopped = false;
  let started = false;
  let lastMiss = "no_frame_decoded";
  let nextGrab: ReturnType<typeof setTimeout> | undefined;
  let budget: ReturnType<typeof setTimeout> | undefined;
  let rejectRun: ((e: Error) => void) | undefined;

  /** First caller wins: stops the timers and the camera, and reports whether it was the one. */
  const stop = (): boolean => {
    if (stopped) return false;
    stopped = true;
    clearTimeout(nextGrab);
    clearTimeout(budget);
    source.close();
    return true;
  };

  return {
    videoElement: source.videoElement,
    start(): Promise<string> {
      if (started) return Promise.reject(new Error("scan_already_started"));
      started = true;
      if (stopped) return Promise.reject(new Error(SCAN_CANCELLED));
      return new Promise<string>((resolve, reject) => {
        rejectRun = reject;
        budget = setTimeout(() => {
          // `cause` keeps why the last frame missed (no QR vs camera/WASM fault) for diagnosis.
          if (stop()) reject(new Error(SCAN_TIMEOUT, { cause: lastMiss }));
        }, timing.timeoutMs);
        const step = async (): Promise<void> => {
          let text: string;
          try {
            text = await decodeCccdQrFromFrame(await source.grab(), reader);
          } catch (e: unknown) {
            // No QR yet, or a transient camera/WASM fault: remember why and try the next frame.
            lastMiss = missCode(e);
            if (!stopped) nextGrab = setTimeout(() => void step(), timing.intervalMs);
            return;
          }
          if (stop()) resolve(text);
        };
        void step();
      });
    },
    cancel(): void {
      if (stop()) rejectRun?.(new Error(SCAN_CANCELLED));
    },
  };
}
