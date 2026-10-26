/**
 * Zero-Image check-in pipeline: camera frame (RAM) -> QR decoder (WASM, injected) ->
 * decodeCCCDQR -> {idNumber, fullName} -> API. Pixels are zero-filled in decodeFrameSafely's
 * finally block BEFORE anything leaves the device, including when the decoder throws.
 */
import { decodeCCCDQR } from "./cccd_qr_decoder";
import { buildCheckinPayload } from "./checkin_payload_schema";
import { submitCheckin, type FetchFn } from "./checkin_api_client";
import { decodeFrameSafely, type PixelDecoder } from "./ram_frame_wiper";

export interface ScanAndSubmitInput {
  frame: ImageData;
  qrDecoder: PixelDecoder<string>;
  fetchFn: FetchFn;
  bookingId: number;
}

export async function scanAndSubmit(input: ScanAndSubmitInput): Promise<void> {
  const { data: rawQR } = await decodeFrameSafely(input.frame, input.qrDecoder);
  const payload = buildCheckinPayload(decodeCCCDQR(rawQR));
  await submitCheckin(input.fetchFn, input.bookingId, payload);
}
