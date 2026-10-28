/**
 * Mini App login (Week 5 V1/X2): a Zalo access token is exchanged for a 15' API JWT. The Zalo
 * token goes only to POST /auth/zalo/exchange, never with a bearer header, never stored.
 */
import { z } from "zod";
import { assertPositiveId, requestJson, type ApiClient, type Timed } from "./http_client";

const MAX_ZALO_TOKEN = 2048;
const ZALO_TOKEN_PATTERN = /^[\x21-\x7e]+$/;

const roleSchema = z.enum(["host", "ctv"]);
const hostIdSchema = z.number().int().positive();
const instantSchema = z.iso.datetime({ offset: true });

export const hostChoiceSchema = z.object({ hostId: hostIdSchema, hostName: z.string().min(1).max(200), role: roleSchema });
export type HostChoice = z.infer<typeof hostChoiceSchema>;

export const zaloSessionSchema = z.object({
  kind: z.literal("session"),
  token: z.string().min(1).max(4096),
  expiresAt: instantSchema,
  serverTime: instantSchema,
  hostId: hostIdSchema,
  role: roleSchema,
});
export type ZaloSession = z.infer<typeof zaloSessionSchema>;

export const exchangeResultSchema = z.discriminatedUnion("kind", [
  zaloSessionSchema,
  z.object({ kind: z.literal("choose_host"), hosts: z.array(hostChoiceSchema).min(2).max(20) }),
]);
export type ExchangeResult = z.infer<typeof exchangeResultSchema>;

/** Invalid input throws RangeError before any request (the token is not echoed). */
export function assertZaloToken(accessToken: string): void {
  if (accessToken.length > MAX_ZALO_TOKEN || !ZALO_TOKEN_PATTERN.test(accessToken)) throw new RangeError("accessToken is not a Zalo token");
}

export async function exchangeZaloToken(client: ApiClient, accessToken: string, hostId?: number): Promise<Timed<ExchangeResult>> {
  assertZaloToken(accessToken);
  if (hostId !== undefined) assertPositiveId(hostId, "hostId");
  const anonymous: ApiClient = { ...client, getToken: () => null };
  const body = hostId === undefined ? { accessToken } : { accessToken, hostId };
  return requestJson(anonymous, { method: "POST", path: "/auth/zalo/exchange", body }, exchangeResultSchema);
}

/**
 * Host admin web session (TASK 6): the refresh cookie (sent by the browser, credentials:include)
 * is rotated into a 15' JWT. Never sends a bearer. Logout revokes the session.
 */
export async function refreshSession(client: ApiClient): Promise<Timed<ZaloSession>> {
  const anonymous: ApiClient = { ...client, getToken: () => null };
  return requestJson(anonymous, { method: "POST", path: "/auth/session/refresh", credentials: "include" }, zaloSessionSchema);
}

export async function logoutSession(client: ApiClient): Promise<void> {
  const anonymous: ApiClient = { ...client, getToken: () => null };
  await requestJson(anonymous, { method: "POST", path: "/auth/session/logout", credentials: "include" }, z.null());
}
