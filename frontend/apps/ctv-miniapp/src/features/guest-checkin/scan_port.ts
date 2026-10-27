/** Injected QR scanner: zmp-sdk scanQRCode inside Zalo, a fake in tests (never imports the SDK). */
export type ScanPort = () => Promise<string>;
