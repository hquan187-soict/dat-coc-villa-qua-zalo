import { describe, expect, it } from "vitest";
import { pickLoginMode } from "./login_mode";

describe("pickLoginMode", () => {
  it("trong Zalo -> luôn đăng nhập Zalo thật (kể cả bản dev)", () => {
    expect(pickLoginMode({ insideZalo: true, dev: false, devZaloToken: undefined })).toBe("zalo");
    expect(pickLoginMode({ insideZalo: true, dev: true, devZaloToken: "fake" })).toBe("zalo");
  });

  it("bản build (không dev) ngoài Zalo -> chỉ hướng dẫn mở trong Zalo, không có dev token", () => {
    expect(pickLoginMode({ insideZalo: false, dev: false, devZaloToken: undefined })).toBe("open_in_zalo");
    expect(pickLoginMode({ insideZalo: false, dev: false, devZaloToken: "fake" })).toBe("open_in_zalo");
  });

  it("dev ngoài Zalo: có token Zalo giả -> luồng exchange; không có -> dev token gate", () => {
    expect(pickLoginMode({ insideZalo: false, dev: true, devZaloToken: "fake-zalo-token" })).toBe("dev_zalo");
    expect(pickLoginMode({ insideZalo: false, dev: true, devZaloToken: "" })).toBe("dev_token");
    expect(pickLoginMode({ insideZalo: false, dev: true, devZaloToken: undefined })).toBe("dev_token");
  });
});
