/**
 * Zero-Image WASM QR decoder (NĐ 356/2025 + 330/2026 + TT 16/2024/TT-BCA).
 * Decodes the CCCD/Căn cước QR from an in-RAM ImageData via zxing-wasm and zero-fills the pixel
 * buffer in `finally` — including when the reader throws — before anything leaves the device.
 * The reader is injectable so tests never load the WASM binary.
 */

/** One decoded symbol; a structural subset of zxing-wasm's ReadResult. */
export interface DecodedBarcode {
  text: string;
  format: string;
  isValid?: boolean;
}

/** Reads barcodes from an RGBA frame. Default = zxing-wasm; a fake in tests. Must not retain `frame`. */
export type BarcodeReader = (frame: ImageData) => Promise<readonly DecodedBarcode[]>;

function firstQrText(results: readonly DecodedBarcode[]): string | null {
  for (const r of results) {
    if (r.isValid !== false && r.format === "QRCode" && r.text !== "") return r.text;
  }
  return null;
}

/** Decode the QR payload from `frame`; zero-fills `frame.data` in finally. Throws if no valid QR. */
export async function decodeCccdQrFromFrame(frame: ImageData, reader: BarcodeReader): Promise<string> {
  try {
    const text = firstQrText(await reader(frame));
    if (text === null) throw new Error("qr_not_found");
    return text;
  } finally {
    frame.data.fill(0);
  }
}

/**
 * Self-host the WASM binary instead of zxing-wasm's default jsDelivr CDN: Zalo Mini Apps may run
 * offline or with CDNs blocked. The `?url` import makes Vite emit the binary as a hashed build asset
 * (honouring the relative `base`), so it is fetched same-origin. Prepared once; the override object
 * is stable so repeat scans never re-init the module.
 */
let wasmPrepared = false;

/** Default reader: lazy-loads zxing-wasm's reader bundle + self-hosted .wasm only when a scan runs. */
export const zxingBarcodeReader: BarcodeReader = async (frame) => {
  const { prepareZXingModule, readBarcodes } = await import("zxing-wasm/reader");
  if (!wasmPrepared) {
    const { default: wasmUrl } = await import("zxing-wasm/reader/zxing_reader.wasm?url");
    prepareZXingModule({ overrides: { locateFile: () => wasmUrl } });
    wasmPrepared = true;
  }
  return readBarcodes(frame, { formats: ["QRCode"], maxNumberOfSymbols: 1, tryHarder: true });
};
