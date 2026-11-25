/**
 * Viewfinder scanner backed by the in-app WASM camera path (not zmp-sdk scanQRCode, which may
 * persist an image): a live <video> plus the multi-frame decode loop of scan_loop.ts. Deps
 * are injectable so tests exercise the composition without a real camera or the WASM binary.
 */
import type { ScanPortFactory } from "./scan_port";
import { createCameraFrameSource } from "./camera_frame_source";
import { createScanController, DEFAULT_SCAN_TIMING, type ScanTiming, type StreamingFrameSource } from "./scan_loop";
import { zxingBarcodeReader, type BarcodeReader } from "./wasm_qr_decoder";

export interface WasmScanControllerDeps {
  openSource: () => Promise<StreamingFrameSource>;
  reader: BarcodeReader;
  timing: ScanTiming;
}

const defaults: WasmScanControllerDeps = {
  openSource: createCameraFrameSource,
  reader: zxingBarcodeReader,
  timing: DEFAULT_SCAN_TIMING,
};

/** Each call opens the camera (never at construction) and returns the controller for one scan. */
export function createWasmScanController(deps: Partial<WasmScanControllerDeps> = {}): ScanPortFactory {
  const { openSource, reader, timing } = { ...defaults, ...deps };
  return async () => createScanController(await openSource(), reader, timing);
}
