import { readdirSync, readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";

// NĐ 356/2025 + 330/2026 zero-image: MỌI file nguồn của luồng check-in (kể cả file thêm sau này)
// không được chạm API biến khung hình thành ảnh/blob/bản ghi, hay kho lưu của trình duyệt.
const DIR = dirname(fileURLToPath(import.meta.url));
const SOURCES = readdirSync(DIR).filter((f) => /\.tsx?$/.test(f) && !/\.test\.tsx?$/.test(f));
const BANNED = /toDataURL|toBlob|createObjectURL|convertToBlob|captureStream|MediaRecorder|ImageCapture|localStorage|sessionStorage|indexedDB/;

describe("zero-image: không file nào trong guest-checkin có đường lưu/ghi khung hình", () => {
  it("thấy đủ các file của luồng quét", () => {
    for (const f of ["camera_frame_source.ts", "scan_loop.ts", "wasm_scan_port.ts", "wasm_qr_decoder.ts", "viewfinder_overlay.tsx", "use_scan_session.ts"]) {
      expect(SOURCES).toContain(f);
    }
  });

  for (const f of SOURCES) {
    it(`${f}: không dùng API chụp/lưu ảnh`, () => {
      const src = readFileSync(join(DIR, f), "utf8");
      expect(src.match(BANNED)?.[0] ?? null).toBeNull();
    });
  }
});
