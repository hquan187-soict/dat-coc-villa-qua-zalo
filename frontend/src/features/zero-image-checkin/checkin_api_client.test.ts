import { describe, expect, it, vi } from "vitest";
import { CheckinApiError, submitCheckin, type FetchFn } from "./checkin_api_client";

const payload = { idNumber: "001099012345", fullName: "Nguyễn Văn A" }; // tổng hợp

function fetchReturning(res: () => Response) {
  return vi.fn<FetchFn>(async () => res());
}

function firstCall(fn: ReturnType<typeof fetchReturning>): [string, RequestInit] {
  const call = fn.mock.calls[0];
  if (!call) throw new Error("fetch chưa được gọi");
  return call;
}

describe("submitCheckin", () => {
  it("POST JSON đúng 2 key tới /api/bookings/{id}/checkin; 204 -> resolve", async () => {
    const fetchFn = fetchReturning(() => new Response(null, { status: 204 }));
    await expect(submitCheckin(fetchFn, 555, payload)).resolves.toBeUndefined();

    expect(fetchFn).toHaveBeenCalledTimes(1);
    const [url, init] = firstCall(fetchFn);
    expect(url).toBe("/api/bookings/555/checkin");
    expect(init.method).toBe("POST");
    expect(new Headers(init.headers).get("Content-Type")).toBe("application/json");
    expect(JSON.parse(String(init.body))).toEqual(payload);
  });

  it("payload bị chèn field ảnh lúc runtime -> từ chối, KHÔNG gọi fetch", async () => {
    const fetchFn = fetchReturning(() => new Response(null, { status: 204 }));
    const tampered = { ...payload, image: "iVBORw0KGgo=" };
    await expect(submitCheckin(fetchFn, 555, tampered)).rejects.toThrow();
    expect(fetchFn).not.toHaveBeenCalled();
  });

  it.each([0, -1, 1.5, Number.NaN])("bookingId %s không hợp lệ -> không gọi fetch", async (id) => {
    const fetchFn = fetchReturning(() => new Response(null, { status: 204 }));
    await expect(submitCheckin(fetchFn, id, payload)).rejects.toThrow();
    expect(fetchFn).not.toHaveBeenCalled();
  });

  it("422 -> CheckinApiError(status, code) từ body đã validate; message không lộ CCCD", async () => {
    const fetchFn = fetchReturning(
      () => new Response(JSON.stringify({ error: "invalid_cccd" }), { status: 422 }),
    );
    const err: unknown = await submitCheckin(fetchFn, 555, payload).catch((e: unknown) => e);
    expect(err).toBeInstanceOf(CheckinApiError);
    if (!(err instanceof CheckinApiError)) return;
    expect(err.status).toBe(422);
    expect(err.code).toBe("invalid_cccd");
    expect(err.message).not.toContain(payload.idNumber);
  });

  it("body lỗi không phải JSON hợp lệ -> code 'unknown'", async () => {
    const fetchFn = fetchReturning(() => new Response("<html>bad gateway</html>", { status: 502 }));
    const err: unknown = await submitCheckin(fetchFn, 555, payload).catch((e: unknown) => e);
    expect(err).toBeInstanceOf(CheckinApiError);
    if (!(err instanceof CheckinApiError)) return;
    expect(err.status).toBe(502);
    expect(err.code).toBe("unknown");
  });
});
