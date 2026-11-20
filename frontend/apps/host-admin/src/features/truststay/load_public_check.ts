/**
 * Server-side loader for /v/[token]: calls the Go API directly (API_ORIGIN, server env, never
 * NEXT_PUBLIC_*), uncached, 5s timeout, forwarding the visitor IP for per-guest rate limits.
 */
import { z } from "zod";
import { fetchPublicCheck, type FetchFn, type PublicCheck } from "@villasync/api-contract";

const API_TIMEOUT_MS = 5_000;

export async function loadPublicCheck(token: string, clientIp: string | null): Promise<PublicCheck> {
  const apiOrigin = z.url({ protocol: /^https?$/ }).parse(process.env.API_ORIGIN ?? "http://127.0.0.1:8080").replace(/\/$/, "");
  const fetchFn: FetchFn = (input, init) => fetch(input, { ...init, cache: "no-store", signal: AbortSignal.timeout(API_TIMEOUT_MS) });
  return fetchPublicCheck(fetchFn, apiOrigin, token, clientIp);
}
