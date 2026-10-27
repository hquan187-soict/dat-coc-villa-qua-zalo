/**
 * One Idempotency-Key per "Giữ căn" press. randomUUID where available, else 128 random bits as hex
 * (older Zalo webviews). Both match the server's ^[A-Za-z0-9_-]{8,64}$.
 */
export interface KeyEntropy {
  randomUUID?: () => string;
  getRandomValues: (array: Uint8Array<ArrayBuffer>) => Uint8Array<ArrayBuffer>;
}

export function newIdempotencyKey(c: KeyEntropy = globalThis.crypto): string {
  if (typeof c.randomUUID === "function") return c.randomUUID();
  const bytes = c.getRandomValues(new Uint8Array(16));
  return Array.from(bytes, (b) => b.toString(16).padStart(2, "0")).join("");
}
