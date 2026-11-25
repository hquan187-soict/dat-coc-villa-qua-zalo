import { buildCheckinPayload, checkinPayloadSchema, decodeCCCDQR } from "@villasync/cccd-core";
import type { PendingCheckin } from "./confirm_card";

/**
 * Decode a scanned QR string into the submit payload: name, CCCD and the four ASM profile fields
 * the QR carries. Throws on any invalid/garbage input. The image never leaves the device.
 */
export function decodeScannedCccd(rawQR: string): PendingCheckin {
  return buildCheckinPayload(decodeCCCDQR(rawQR));
}

/**
 * Re-validate a manual entry at the same boundary as a scan. The form built it with
 * buildManualCheckinPayload: name + number, plus the four ASM profile fields when the CTV typed
 * all of them. Without them those four ASM cells export blank, as before.
 */
export function validateManualCccd(p: PendingCheckin): PendingCheckin {
  return checkinPayloadSchema.parse(p);
}
