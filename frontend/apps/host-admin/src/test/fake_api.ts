/** Scripted FetchFn for admin component tests (no network): routes by "METHOD path". */
import { vi } from "vitest";
import { createApiClient, type FetchFn } from "@villasync/api-contract";

export const json = (status: number, body: unknown) =>
  new Response(body === null ? null : JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });

export function fakeApi(routes: Record<string, (init: RequestInit, url: string) => Response>) {
  const fetchFn = vi.fn<FetchFn>(async (url, init) => {
    const key = `${init.method ?? "GET"} ${url.replace(/\?.*$/, "")}`;
    const h = routes[key];
    if (!h) throw new Error(`route chưa khai báo: ${key}`);
    return h(init, url);
  });
  const api = createApiClient({ fetchFn, baseUrl: "", getToken: () => "t" });
  const calls = (key: string) =>
    fetchFn.mock.calls.filter(([url, init]) => `${init.method ?? "GET"} ${url.replace(/\?.*$/, "")}` === key);
  return { api, fetchFn, calls };
}
