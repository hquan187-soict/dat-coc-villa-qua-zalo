import { describe, expect, it } from "vitest";
import { createApiClient } from "./http_client";
import { exportCheckinsAsm } from "./checkin_api";
import { callAt, queuedFetch } from "./contract_test_fetch";

function client(fetchFn: ReturnType<typeof queuedFetch>) {
  return createApiClient({ fetchFn, baseUrl: "", getToken: () => "host-jwt" });
}

function xlsxResponse(body: string, filename?: string): Response {
  const headers: Record<string, string> = { "Content-Type": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" };
  if (filename) headers["Content-Disposition"] = `attachment; filename="${filename}"`;
  return new Response(body, { status: 200, headers });
}

describe("exportCheckinsAsm", () => {
  it("GET /api/checkins/export?from&to (Bearer) -> blob + filename", async () => {
    const fetchFn = queuedFetch(xlsxResponse("PKxlsxbytes", "asm_2026-11-01_2026-11-30.xlsx"));
    const out = await exportCheckinsAsm(client(fetchFn), "2026-11-01", "2026-11-30");
    const [url, init] = callAt(fetchFn, 0);
    expect([url, init.method, new Headers(init.headers).get("Authorization")]).toEqual([
      "/api/checkins/export?from=2026-11-01&to=2026-11-30", "GET", "Bearer host-jwt",
    ]);
    expect(out.filename).toBe("asm_2026-11-01_2026-11-30.xlsx");
    expect(await out.blob.text()).toBe("PKxlsxbytes");
  });

  it("falls back to a computed filename when the header is absent", async () => {
    const fetchFn = queuedFetch(xlsxResponse("PK"));
    const out = await exportCheckinsAsm(client(fetchFn), "2026-11-01", "2026-11-30");
    expect(out.filename).toBe("asm_2026-11-01_2026-11-30.xlsx");
  });

  it("rejects a bad date before any request", async () => {
    const fetchFn = queuedFetch();
    await expect(exportCheckinsAsm(client(fetchFn), "2026/11/01", "2026-11-30")).rejects.toBeInstanceOf(RangeError);
    expect(fetchFn).not.toHaveBeenCalled();
  });

  it("non-2xx -> preserves JSON error code, falls back to export_failed", async () => {
    const fetchFn = queuedFetch(
      new Response(JSON.stringify({ error: "export_deadline_passed" }), { status: 409 }),
      new Response("bad gateway", { status: 502 }),
    );
    await expect(exportCheckinsAsm(client(fetchFn), "2026-11-01", "2026-11-30")).rejects.toMatchObject({ status: 409, code: "export_deadline_passed" });
    await expect(exportCheckinsAsm(client(fetchFn), "2026-11-01", "2026-11-30")).rejects.toMatchObject({ status: 502, code: "export_failed" });
  });
});
