/** Confirmation shows only the last 4 digits of the CCCD (C8): never the full 12 on screen. */
export function maskCccd(idNumber: string): string {
  const last4 = idNumber.slice(-4);
  return `•••• •••• ${last4}`;
}
