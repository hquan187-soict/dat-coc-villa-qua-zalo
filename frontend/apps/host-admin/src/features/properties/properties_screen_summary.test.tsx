import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { PropertiesScreen } from "./properties_screen";
import { fakeApi, json } from "../../test/fake_api";

afterEach(cleanup);

const villa = { id: 1, name: "Villa Hồ Tràm", roomCount: 4, allowedRooms: [0, 1, 2, 3], address: "123 Hồ Tràm, Bà Rịa" };
const homestay = { id: 2, name: "Homestay Đà Lạt", roomCount: 2, allowedRooms: [0, 1], address: "" };
const partlyClosed = { id: 3, name: "Villa Long Hải", roomCount: 5, allowedRooms: [0, 1, 2], address: "27 Long Hải" };

describe("PropertiesScreen: dòng tóm tắt và việc cần làm", () => {
  it("tổng số căn và phòng cộng từ các dòng; nêu căn thiếu địa chỉ", async () => {
    const f = fakeApi({ "GET /api/properties": () => json(200, { properties: [villa, homestay] }) });
    render(<PropertiesScreen api={f.api} />);
    expect(await screen.findByText(/2 căn, 6 phòng\./)).toBeTruthy();
    expect(screen.getByText(/1 căn chưa có địa chỉ/)).toBeTruthy();
  });

  it("đủ địa chỉ -> không nêu thiếu", async () => {
    const f = fakeApi({ "GET /api/properties": () => json(200, { properties: [villa, partlyClosed] }) });
    render(<PropertiesScreen api={f.api} />);
    expect(await screen.findByText(/2 căn, 9 phòng\./)).toBeTruthy();
    expect(screen.queryByText(/chưa có địa chỉ/)).toBeNull();
  });

  it("mỗi dòng dẫn tới trang giá của đúng căn; phòng không bán được nêu bằng chữ", async () => {
    const f = fakeApi({ "GET /api/properties": () => json(200, { properties: [villa, partlyClosed] }) });
    render(<PropertiesScreen api={f.api} />);
    const row = await screen.findByRole("row", { name: /Villa Long Hải/ });
    expect(within(row).getByRole("link", { name: "Giá" }).getAttribute("href")).toBe("/properties/3/pricing");
    expect(within(row).getByText("2 phòng không bán")).toBeTruthy();
    expect(within(screen.getByRole("row", { name: /Villa Hồ Tràm/ })).queryByText(/không bán/)).toBeNull();
  });

  it("tải lỗi -> báo lỗi kèm Thử lại; bấm thì tải lại và hiện danh sách", async () => {
    let attempt = 0;
    const f = fakeApi({
      "GET /api/properties": () => {
        attempt += 1;
        return attempt === 1 ? json(500, { error: "internal" }) : json(200, { properties: [villa] });
      },
    });
    render(<PropertiesScreen api={f.api} />);
    expect((await screen.findByRole("alert")).textContent).toMatch(/Không tải được danh sách căn/);
    fireEvent.click(screen.getByRole("button", { name: "Thử lại" }));
    expect(await screen.findByRole("row", { name: /Villa Hồ Tràm/ })).toBeTruthy();
    expect(screen.queryByRole("alert")).toBeNull();
  });
});
