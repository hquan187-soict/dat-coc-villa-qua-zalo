import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { GuestCheckinScreen } from "./guest_checkin_screen";
import { checkinServer, sampleArrival } from "./guest_checkin_test_server";

afterEach(cleanup);

describe("GuestCheckinScreen — giờ check-in", () => {
  it("hiện giờ Việt Nam (UTC+7) dạng HH:mm, không phụ thuộc múi giờ của máy", async () => {
    // 18:05 UTC ngày 05/11 = 01:05 ngày 06/11 giờ Việt Nam.
    const checkedIn = { ...sampleArrival, guestName: "Nguyễn Văn A", checkedInAt: "2026-11-05T18:05:00Z" };
    const server = checkinServer([checkedIn]);
    render(<GuestCheckinScreen api={server.api} scan={() => Promise.resolve("")} haptic={vi.fn()} today={() => "2026-11-05"} />);
    expect(await screen.findByText(/Đã check-in lúc 01:05/)).toBeTruthy();
  });
});
