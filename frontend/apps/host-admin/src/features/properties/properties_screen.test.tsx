import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { PropertiesScreen } from "./properties_screen";
import { fakeApi, json } from "../../test/fake_api";

afterEach(cleanup);

const villa = { id: 1, name: "Villa Hồ Tràm", roomCount: 4, allowedRooms: [0, 1, 2, 3], address: "123 Hồ Tràm, Bà Rịa" };
const homestay = { id: 2, name: "Homestay Đà Lạt", roomCount: 2, allowedRooms: [0, 1], address: "" };

function routes(state: { properties: unknown[] }) {
  return {
    "GET /api/properties": () => json(200, { properties: state.properties }),
    "POST /api/properties": (init: RequestInit) => {
      const b = JSON.parse(String(init.body)) as { name: string; roomCount: number; address: string };
      const created = { id: 99, name: b.name, roomCount: b.roomCount, allowedRooms: Array.from({ length: b.roomCount }, (_, i) => i), address: b.address };
      state.properties = [...state.properties, created];
      return json(201, created);
    },
    "PUT /api/properties/1": (init: RequestInit) => {
      const b = JSON.parse(String(init.body)) as { name: string; address: string };
      const updated = { ...villa, name: b.name, address: b.address };
      state.properties = state.properties.map((p) => ((p as { id: number }).id === 1 ? updated : p));
      return json(200, updated);
    },
  };
}

function fillCreate(name: string, rooms: string, address: string) {
  fireEvent.change(screen.getByLabelText("Tên căn"), { target: { value: name } });
  fireEvent.change(screen.getByLabelText("Số phòng"), { target: { value: rooms } });
  fireEvent.change(screen.getByLabelText("Địa chỉ (cho ASM)"), { target: { value: address } });
  fireEvent.click(screen.getByRole("button", { name: "Thêm căn" }));
}

describe("PropertiesScreen", () => {
  it("liệt kê property với tên, số phòng, địa chỉ", async () => {
    fakeApi(routes({ properties: [villa, homestay] }));
    const f = fakeApi(routes({ properties: [villa, homestay] }));
    render(<PropertiesScreen api={f.api} />);
    const row1 = await screen.findByRole("row", { name: /Villa Hồ Tràm/ });
    expect(within(row1).getByText("4")).toBeTruthy();
    expect(within(row1).getByText(/123 Hồ Tràm/)).toBeTruthy();
    const row2 = screen.getByRole("row", { name: /Homestay Đà Lạt/ });
    expect(within(row2).getByText("2")).toBeTruthy();
    expect(within(row2).getByText("chưa có")).toBeTruthy();
  });

  it("danh sách rỗng -> hiện hướng dẫn", async () => {
    const f = fakeApi(routes({ properties: [] }));
    render(<PropertiesScreen api={f.api} />);
    expect(await screen.findByText(/Chưa có căn nào/)).toBeTruthy();
  });

  it("tạo căn mới: validate cục bộ, rồi gọi API, rồi tải lại", async () => {
    const f = fakeApi(routes({ properties: [] }));
    render(<PropertiesScreen api={f.api} />);
    await screen.findByText(/Chưa có căn nào/);
    fireEvent.click(screen.getByRole("button", { name: "+ Thêm căn" }));
    fillCreate("", "4", "");
    expect(await screen.findByRole("alert")).toBeTruthy();
    expect(f.calls("POST /api/properties")).toHaveLength(0);

    fillCreate("Villa Mới", "3", "456 Vũng Tàu");
    await waitFor(() => expect(screen.getByRole("row", { name: /Villa Mới/ })).toBeTruthy());
    expect(f.calls("POST /api/properties")).toHaveLength(1);
  });

  it("sửa tên + địa chỉ: form pre-fill, PUT, tải lại", async () => {
    const f = fakeApi(routes({ properties: [villa, homestay] }));
    render(<PropertiesScreen api={f.api} />);
    const row = await screen.findByRole("row", { name: /Villa Hồ Tràm/ });
    fireEvent.click(within(row).getByRole("button", { name: "Sửa" }));
    const nameInput = screen.getByLabelText("Tên căn") as HTMLInputElement;
    expect(nameInput.value).toBe("Villa Hồ Tràm");
    expect(screen.queryByLabelText("Số phòng")).toBeNull();
    fireEvent.change(nameInput, { target: { value: "Villa Hồ Tràm Premium" } });
    fireEvent.change(screen.getByLabelText("Địa chỉ (cho ASM)"), { target: { value: "789 Hồ Tràm Mới" } });
    fireEvent.click(screen.getByRole("button", { name: "Lưu" }));
    await waitFor(() => expect(screen.getByRole("row", { name: /Villa Hồ Tràm Premium/ })).toBeTruthy());
    expect(f.calls("PUT /api/properties/1")).toHaveLength(1);
  });

  it("hủy form -> ẩn form, không gọi API", async () => {
    const f = fakeApi(routes({ properties: [villa] }));
    render(<PropertiesScreen api={f.api} />);
    await screen.findByRole("row", { name: /Villa Hồ Tràm/ });
    fireEvent.click(screen.getByRole("button", { name: "+ Thêm căn" }));
    expect(screen.getByLabelText("Tên căn")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Hủy" }));
    expect(screen.queryByLabelText("Tên căn")).toBeNull();
    expect(f.calls("POST /api/properties")).toHaveLength(0);
  });
});
