/**
 * Mini App login timing + error policy (Week 5 V1). The Zalo access token comes from an injected
 * port (tests never import zmp-sdk) and is used once for POST /auth/zalo/exchange; the API JWT
 * lives 15' in RAM and is re-exchanged with a fresh Zalo token 2' before expiry, by server time.
 */
import { ApiError, NetworkError } from "@villasync/api-contract";

/** Source of Zalo access tokens: zmp-sdk getAccessToken() inside Zalo, a fake in dev/tests. */
export interface ZaloAuthPort {
  getAccessToken(): Promise<string>;
}

export const REFRESH_BEFORE_MS = 2 * 60_000;
const RETRY_BASE_MS = 1_000;
const RETRY_MAX_MS = 30_000;

/** Delay until the re-exchange, measured on the server clock; never negative. */
export function refreshDelayMs(expiresAtMs: number, serverNowMs: number): number {
  return Math.max(0, expiresAtMs - REFRESH_BEFORE_MS - serverNowMs);
}

/** Exponential backoff for retryable failures: 1s, 2s, 4s… capped at 30s. */
export function retryDelayMs(attempt: number): number {
  return Math.min(RETRY_MAX_MS, RETRY_BASE_MS * 2 ** Math.min(attempt, 5));
}

/**
 * not_member: no active membership (or revoked) -> invite screen.
 * retryable: the network, the API or Zalo's Graph hiccuped -> automatic backoff.
 * zalo_rejected: Zalo refused the token or the SDK failed -> manual retry only.
 */
export type ExchangeFailure = "not_member" | "zalo_rejected" | "retryable";

export function classifyExchangeError(e: unknown): ExchangeFailure {
  if (e instanceof NetworkError) return "retryable";
  if (e instanceof ApiError) {
    if (e.status === 403) return "not_member";
    if (e.status === 429 || e.status >= 500 || e.code === "bad_response") return "retryable";
  }
  return "zalo_rejected";
}
