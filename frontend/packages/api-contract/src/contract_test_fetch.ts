/**
 * Test double for FetchFn: records calls, replies from a queue. Test-only (not exported by index).
 */
import { vi } from "vitest";
import type { FetchFn } from "./http_client";

export type Reply = Response | Error;

export function queuedFetch(...replies: Reply[]) {
  const fn = vi.fn<FetchFn>(async () => {
    const next = replies.shift();
    if (next === undefined) throw new Error("fetch gọi quá số lần dự kiến");
    if (next instanceof Error) throw next;
    return next;
  });
  return fn;
}

export function jsonResponse(status: number, body: unknown, headers: Record<string, string> = {}): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json", ...headers },
  });
}

export function callAt(fn: ReturnType<typeof queuedFetch>, i: number): [string, RequestInit] {
  const call = fn.mock.calls[i];
  if (!call) throw new Error(`fetch chưa được gọi lần ${i + 1}`);
  return call;
}
