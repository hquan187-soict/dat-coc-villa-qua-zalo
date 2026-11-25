import { act, cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { HoldQrScreen } from "./hold_qr_screen";
import { createServerClock } from "./server_clock";
import { T0, created, fakeServer, holdStatus, json } from "./ctv_test_server";

const MIN = 60_000;
const advance = (ms: number) => act(() => vi.advanceTimersByTimeAsync(ms));

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

describe("HoldQrScreen sau khi đã nhận đủ cọc", () => {
  it("không còn đồng hồ giữ căn và không rung lúc 'còn 1 phút'", async () => {
    const server = fakeServer({
      "GET /api/holds/9": [() => json(200, holdStatus(Date.now(), { status: "CONFIRMED", receivedAmount: 500000, remainingAmount: 0, payable: false, bookingId: 777 }))],
    });
    vi.useFakeTimers({ shouldAdvanceTime: false, now: T0 });
    const clock = createServerClock();
    clock.sync(T0, Date.now(), Date.now());
    const haptic = vi.fn();
    render(<HoldQrScreen api={server.api} clock={clock} hold={created} haptic={haptic} onNewHold={vi.fn()} />);
    expect(screen.getByRole("timer")).toBeTruthy(); // still waiting before the first poll

    await advance(5_000);
    expect(screen.getByText(/booking #777/)).toBeTruthy();
    expect(screen.queryByRole("timer")).toBeNull();

    await advance(14 * MIN);
    expect(haptic).not.toHaveBeenCalled();
  });
});
