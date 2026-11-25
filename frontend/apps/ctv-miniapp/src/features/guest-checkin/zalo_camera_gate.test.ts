import { describe, expect, it, vi } from "vitest";
import type { StreamingFrameSource } from "./scan_loop";
import { scanErrorMessage } from "./use_scan_session";
import { zaloGatedCamera } from "./zalo_camera_gate";

const source = { videoElement: {} } as unknown as StreamingFrameSource;

describe("zaloGatedCamera", () => {
  it.each(["granted", "unknown"] as const)("quyền %s -> mở camera đúng 1 lần", async (answer) => {
    const open = vi.fn(async () => source);
    await expect(zaloGatedCamera(async () => answer, open)()).resolves.toBe(source);
    expect(open).toHaveBeenCalledTimes(1);
  });

  it("Zalo từ chối -> không mở camera, báo đúng câu thiếu quyền", async () => {
    const open = vi.fn(async () => source);
    const failure: unknown = await zaloGatedCamera(async () => "denied", open)().catch((e: unknown) => e);
    expect(open).not.toHaveBeenCalled();
    expect(scanErrorMessage(failure)).toMatch(/Chưa có quyền dùng camera/);
  });

  it("hỏi quyền TRƯỚC khi mở camera", async () => {
    const order: string[] = [];
    const gate = zaloGatedCamera(
      async () => { order.push("ask"); return "granted"; },
      async () => { order.push("open"); return source; },
    );
    await gate();
    expect(order).toEqual(["ask", "open"]);
  });
});

describe("scanErrorMessage: mã lỗi kỹ thuật", () => {
  it("lỗi lạ có tên -> kèm mã để báo lại từ điện thoại thật", () => {
    const e = new Error("x");
    e.name = "NotReadableError";
    expect(scanErrorMessage(e)).toBe("Không quét được (mã: NotReadableError). Thử lại hoặc nhập tay.");
    expect(scanErrorMessage(new Error("camera_unavailable"))).toMatch(/mã: camera_unavailable/);
  });

  it("không bao giờ lặp lại nội dung có chữ số hay ký tự lạ (dữ liệu thẻ)", () => {
    expect(scanErrorMessage(new Error("001099012345|Nguyễn Văn A"))).toMatch(/mã: unknown/);
    expect(scanErrorMessage(new Error("id_001099012345"))).toMatch(/mã: unknown/);
    expect(scanErrorMessage("chuỗi lạ")).toMatch(/mã: unknown/);
  });
});
