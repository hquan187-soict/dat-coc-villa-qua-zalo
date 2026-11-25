import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";

// NĐ 356/2025 + 330/2026 zero-image: không API nào trong luồng scan được tạo ảnh/blob bền vững.
const FILES = ["wasm_qr_decoder.ts", "camera_frame_source.ts", "wasm_scan_port.ts"];
const BANNED = /toDataURL|toBlob|createObjectURL/;

describe("zero-image: luồng WASM scan không có đường lưu ảnh", () => {
  for (const f of FILES) {
    it(`${f}: không dùng toDataURL/toBlob/createObjectURL`, () => {
      const src = readFileSync(new URL(f, import.meta.url), "utf8");
      expect(BANNED.test(src)).toBe(false);
    });
  }
});
