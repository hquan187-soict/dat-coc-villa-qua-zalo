/**
 * CTV invites: the Host creates one-time codes and revokes CTVs; a Zalo user
 * joins with a code. Codes follow the server's rules exactly ("VI" + 10 Crockford symbols).
 */
import { z } from "zod";
import { requestJson, type ApiClient, type Timed } from "./http_client";
import { assertZaloToken, zaloSessionSchema, type ZaloSession } from "./auth_api";

const CROCKFORD = "0123456789ABCDEFGHJKMNPQRSTVWXYZ";
const INVITE_SYMBOLS = 10;
const MAX_DISPLAY_NAME = 80;
const USER_ID_PATTERN = /^[A-Za-z0-9_-]{1,64}$/;

export const ctvInviteSchema = z.object({
  code: z.string().regex(/^VI-[0-9A-HJKMNP-TV-Z]{5}-[0-9A-HJKMNP-TV-Z]{5}$/),
  expiresAt: z.iso.datetime({ offset: true }),
});
export type CtvInvite = z.infer<typeof ctvInviteSchema>;

/** Same as the server: any case, spaces/'-' ignored, O->0 and I/L->1 after "VI". */
export function normalizeInviteCode(input: string): string | null {
  const up = input.replace(/[ -]/g, "").toUpperCase();
  if (!up.startsWith("VI")) return null;
  const rest = up.slice(2);
  if (rest.length !== INVITE_SYMBOLS) return null;
  let out = "VI";
  for (const ch of rest) {
    const c = ch === "O" ? "0" : ch === "I" || ch === "L" ? "1" : ch;
    if (!CROCKFORD.includes(c)) return null;
    out += c;
  }
  return out;
}

/** Trimmed, 1..80 code points, no control characters (= host_members.display_name). */
export function cleanDisplayName(raw: string): string | null {
  const s = raw.trim();
  const runes = [...s].length;
  return runes === 0 || runes > MAX_DISPLAY_NAME || /\p{Cc}/u.test(s) ? null : s;
}

/** POST /api/ctv-invites (Host). The code is shown once; it is not retrievable later. */
export async function createCtvInvite(client: ApiClient): Promise<CtvInvite> {
  return (await requestJson(client, { method: "POST", path: "/api/ctv-invites" }, ctvInviteSchema)).data;
}

const INVITE_HASH_PATTERN = /^[0-9a-f]{64}$/;

// A pending invite is identified by its SHA-256 hash (never the raw code: the code is unrecoverable).
export const pendingInviteSchema = z.object({
  id: z.string().regex(INVITE_HASH_PATTERN),
  createdBy: z.string().regex(USER_ID_PATTERN),
  createdAt: z.iso.datetime({ offset: true }),
  expiresAt: z.iso.datetime({ offset: true }),
});
export type PendingInvite = z.infer<typeof pendingInviteSchema>;

/** GET /api/invites (Host): still-pending invites, by hash — the raw code is never returned. */
export async function listPendingInvites(client: ApiClient): Promise<PendingInvite[]> {
  const out = await requestJson(client, { method: "GET", path: "/api/invites" }, z.object({ invites: z.array(pendingInviteSchema) }));
  return out.data.invites;
}

/** DELETE /api/invites/{id} (Host): cancel a pending invite by its hash. */
export async function cancelInvite(client: ApiClient, id: string): Promise<void> {
  if (!INVITE_HASH_PATTERN.test(id)) throw new RangeError("invite id must be a 64-char hex hash");
  await requestJson(client, { method: "DELETE", path: `/api/invites/${id}` }, z.null());
}

/** DELETE /api/ctvs/{userId} (Host): idempotent; the CTV's next Zalo login is refused. */
export async function revokeCtv(client: ApiClient, userId: string): Promise<void> {
  if (!USER_ID_PATTERN.test(userId)) throw new RangeError("userId is not a member id");
  await requestJson(client, { method: "DELETE", path: `/api/ctvs/${userId}` }, z.null());
}

/** POST /auth/zalo/join: never sends a bearer; success is a session like the exchange. */
export async function joinWithInvite(client: ApiClient, accessToken: string, code: string, displayName: string): Promise<Timed<ZaloSession>> {
  assertZaloToken(accessToken);
  const canonical = normalizeInviteCode(code);
  if (canonical === null) throw new RangeError("invite code malformed");
  const name = cleanDisplayName(displayName);
  if (name === null) throw new RangeError("displayName must be 1..80 characters");
  const anonymous: ApiClient = { ...client, getToken: () => null };
  return requestJson(anonymous, { method: "POST", path: "/auth/zalo/join", body: { accessToken, code: canonical, displayName: name } }, zaloSessionSchema);
}
