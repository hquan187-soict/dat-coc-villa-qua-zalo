import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { AsmExportButton } from "./asm_export_button";
import { fakeApi, json } from "../../test/fake_api";

afterEach(cleanup);

function requestExport() {
  fireEvent.change(screen.getByLabelText("Từ ngày"), { target: { value: "2026-01-01" } });
  fireEvent.change(screen.getByLabelText("Đến ngày"), { target: { value: "2026-12-31" } });
  fireEvent.click(screen.getByRole("button", { name: "Tải Excel" }));
  fireEvent.click(screen.getByRole("button", { name: /Xác nhận tải tệp/ }));
}

describe("AsmExportButton — khoảng ngày quá lớn", () => {
  it("413 too_many_rows -> bảo Host chia nhỏ khoảng ngày, không tải tệp nào", async () => {
    const download = vi.fn();
    const f = fakeApi({ "GET /api/checkins/export": () => json(413, { error: "too_many_rows" }) });
    render(<AsmExportButton api={f.api} download={download} />);
    requestExport();
    expect((await screen.findByRole("alert")).textContent).toMatch(/hơn 5\.000 lượt khách.*khoảng ngày ngắn hơn/);
    expect(download).not.toHaveBeenCalled();
  });

  it("lỗi khác -> thông báo tiếng Việt, không lộ mã kỹ thuật", async () => {
    const f = fakeApi({ "GET /api/checkins/export": () => json(500, { error: "internal" }) });
    render(<AsmExportButton api={f.api} download={vi.fn()} />);
    requestExport();
    const text = (await screen.findByRole("alert")).textContent ?? "";
    expect(text).toMatch(/Không tải được báo cáo lưu trú/);
    expect(text).not.toMatch(/export_failed|internal/);
  });
});
