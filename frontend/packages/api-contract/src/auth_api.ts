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

export const exchangeResultSchema = z.discriminatedUnion("kind", [
  z.object({
    kind: z.literal("session"),
    token: z.string().min(1).max(4096),
    expiresAt: instantSchema,
    serverTime: instantSchema,
    hostId: hostIdSchema,
    role: roleSchema,
  }),
  z.object({ kind: z.literal("choose_host"), hosts: z.array(hostChoiceSchema).min(2).max(20) }),
]);
export type ExchangeResult = z.infer<typeof exchangeResultSchema>;
export type ZaloSession = Extract<ExchangeResult, { kind: "session" }>;

/** Invalid input throws RangeError before any request (the token is not echoed). */
export async function exchangeZaloToken(client: ApiClient, accessToken: string, hostId?: number): Promise<Timed<ExchangeResult>> {
  if (accessToken.length > MAX_ZALO_TOKEN || !ZALO_TOKEN_PATTERN.test(accessToken)) throw new RangeError("accessToken is not a Zalo token");
  if (hostId !== undefined) assertPositiveId(hostId, "hostId");
  const anonymous: ApiClient = { ...client, getToken: () => null };
  const body = hostId === undefined ? { accessToken } : { accessToken, hostId };
  return requestJson(anonymous, { method: "POST", path: "/auth/zalo/exchange", body }, exchangeResultSchema);
}
