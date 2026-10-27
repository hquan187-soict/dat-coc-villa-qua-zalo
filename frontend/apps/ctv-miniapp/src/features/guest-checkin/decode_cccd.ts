import { buildCheckinPayload, decodeCCCDQR } from "@villasync/cccd-core";
import type { PendingCheckin } from "./confirm_card";

/** Decode a scanned QR string to {idNumber, fullName}; throws on any invalid/garbage input. */
export function decodeScannedCccd(rawQR: string): PendingCheckin {
  return buildCheckinPayload(decodeCCCDQR(rawQR));
}

/** Validate manual entry through the same boundary as a scan. */
export function validateManualCccd(p: PendingCheckin): PendingCheckin {
  return buildCheckinPayload({ idNumber: p.idNumber, fullName: p.fullName } as never);
}
