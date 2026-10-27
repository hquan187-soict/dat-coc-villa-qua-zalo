import { describe, expect, it } from "vitest";
import { idempotencyKeySchema } from "@villasync/api-contract";
import { newIdempotencyKey } from "./idempotency_key";

describe("newIdempotencyKey", () => {
  it("randomUUID có sẵn -> dùng nó; khớp regex server", () => {
    const key = newIdempotencyKey({ randomUUID: () => "4f9c2a7e-1b3d-4c5e-8f6a-7b8c9d0e1f2a", getRandomValues: (a) => a });
    expect(key).toBe("4f9c2a7e-1b3d-4c5e-8f6a-7b8c9d0e1f2a");
  });

  it("webview cũ không có randomUUID -> 32 hex từ getRandomValues, mỗi lần khác nhau", () => {
    const keys = new Set(Array.from({ length: 20 }, () => newIdempotencyKey({ getRandomValues: (a) => globalThis.crypto.getRandomValues(a) })));
    expect(keys.size).toBe(20);
    for (const k of keys) expect(idempotencyKeySchema.safeParse(k).success && /^[0-9a-f]{32}$/.test(k)).toBe(true);
  });
});
