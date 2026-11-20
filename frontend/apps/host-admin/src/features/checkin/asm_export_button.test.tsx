import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { AsmExportButton } from "./asm_export_button";
import { fakeApi } from "../../test/fake_api";

afterEach(cleanup);

function xlsxRoute() {
  return new Response("PKxlsx", { status: 200, headers: { "Content-Disposition": 'attachment; filename="asm_2026-11-01_2026-11-30.xlsx"' } });
}

describe("AsmExportButton", () => {
  it("warns about personal data (Luật Cư trú 68/2020/QH14 Điều 30) before downloading", async () => {
    const download = vi.fn();
    const f = fakeApi({ "GET /api/checkins/export": () => xlsxRoute() });
    render(<AsmExportButton api={f.api} download={download} />);

    fireEvent.change(screen.getByLabelText("Từ ngày"), { target: { value: "2026-11-01" } });
    fireEvent.change(screen.getByLabelText("Đến ngày"), { target: { value: "2026-11-30" } });
    fireEvent.click(screen.getByRole("button", { name: "Tải Excel" }));

    // The PII confirmation must appear and cite the law before any request.
    expect(screen.getByText(/Luật Cư trú 68\/2020\/QH14 Điều 30/)).toBeTruthy();
    expect(screen.getByText(/dữ liệu cá nhân/)).toBeTruthy();
    expect(f.calls("GET /api/checkins/export")).toHaveLength(0);

    fireEvent.click(screen.getByRole("button", { name: /Xác nhận tải tệp/ }));
    await waitFor(() => expect(download).toHaveBeenCalledTimes(1));
    expect(download.mock.calls[0]?.[1]).toBe("asm_2026-11-01_2026-11-30.xlsx");
  });

  it("download disabled until both dates are set", () => {
    const f = fakeApi({ "GET /api/checkins/export": () => xlsxRoute() });
    render(<AsmExportButton api={f.api} download={vi.fn()} />);
    expect((screen.getByRole("button", { name: "Tải Excel" }) as HTMLButtonElement).disabled).toBe(true);
  });
});
