/** Injected one-shot QR scanner: a fixed QR in dev, zmp-sdk scanQRCode if ever allowed, a fake in tests. */
export type ScanPort = () => Promise<string>;

/** A camera scan in progress: a live viewfinder plus a multi-frame decode loop. */
export interface ScanController {
  /** The live <video> to mount in the DOM as a viewfinder. A stream only: it is never captured. */
  videoElement: HTMLVideoElement;
  /** Run the decode loop. Resolves with the QR text; rejects `scan_timeout` or `scan_cancelled`. */
  start(): Promise<string>;
  /** Stop the loop and the camera. Safe to call at any time, more than once. */
  cancel(): void;
}

/** Opens the camera and returns the controller for one scan. Rejects if the camera cannot open. */
export type ScanPortFactory = () => Promise<ScanController>;

/** What the check-in screen accepts: a one-shot port (no viewfinder) or a viewfinder scan. */
export type Scanner = ScanPort | ScanPortFactory;
