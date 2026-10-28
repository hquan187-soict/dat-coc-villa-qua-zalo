/**
 * TrustStay (Week 5 TASK 3b): Host badge links, per-hold check links (Host or the creating CTV),
 * and the public check used server-side by the /v/[token] page. Tokens are opaque; a link must
 * be https and point at /v/{its own token}.
 */
import { z } from "zod";
import { ApiError, NetworkError, assertPositiveId, createApiClient, requestJson, type ApiClient, type FetchFn } from "./http_client";

const TOKEN_PATTERN = /^[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+$/;
const MAX_TOKEN = 512;
const IP_PATTERN = /^[0-9A-Fa-f:.]{2,45}$/;
const instant = z.iso.datetime({ offset: true });

// https everywhere; plain http only for a loopback dev server (TRUSTSTAY_PUBLIC_BASE_URL in dev).
const isAllowedLinkOrigin = (u: URL) => u.protocol === "https:" || (u.protocol === "http:" && (u.hostname === "127.0.0.1" || u.hostname === "localhost"));

export const trustLinkSchema = z
  .object({
    url: z.url({ protocol: /^https?$/ }).refine((s) => isAllowedLinkOrigin(new URL(s)), { message: "link must be https" }),
    token: z.string().max(MAX_TOKEN).regex(TOKEN_PATTERN),
    createdAt: instant.optional(),
    expiresAt: instant.optional(),
  })
  .refine((l) => new URL(l.url).pathname === `/v/${l.token}`, { message: "url does not carry its token" });
export type TrustLink = z.infer<typeof trustLinkSchema>;

export const trustReportSchema = z.object({
  status: z.enum(["valid", "revoked", "expired"]),
  kind: z.enum(["badge", "hold"]),
  propertyName: z.string().max(200),
  hostName: z.string().max(200),
  checkedAt: instant,
  banks: z.array(z.object({
    bin: z.string().regex(/^[0-9]{6}$/),
    bankName: z.string().max(120),
    bankFullName: z.string().max(240),
    accountNo: z.string().regex(/^[0-9A-Z]{1,19}$/),
    accountName: z.string().max(400),
    verifiedAt: instant,
  })).max(5),
  hold: z.object({ paymentRef: z.string().regex(/^VS[0-9A-Z]{8}$/), amount: z.number().int().positive(), payBefore: instant }).nullable(),
});
export type TrustReport = z.infer<typeof trustReportSchema>;

export type PublicCheck =
  | { kind: "report"; report: TrustReport }
  | { kind: "not_found" }
  | { kind: "rate_limited" }
  | { kind: "unavailable" };

/** Create-or-get the property's badge link (Host). */
export async function issueBadge(client: ApiClient, propertyId: number): Promise<TrustLink> {
  assertPositiveId(propertyId, "propertyId");
  return (await requestJson(client, { method: "POST", path: `/api/properties/${propertyId}/truststay-badge` }, trustLinkSchema)).data;
}

export async function revokeBadge(client: ApiClient, propertyId: number): Promise<void> {
  assertPositiveId(propertyId, "propertyId");
  await requestJson(client, { method: "DELETE", path: `/api/properties/${propertyId}/truststay-badge` }, z.null());
}

/** Check link for one deposit, valid until the hold's hard TTL. */
export async function getHoldTicket(client: ApiClient, holdId: number): Promise<TrustLink> {
  assertPositiveId(holdId, "holdId");
  return (await requestJson(client, { method: "GET", path: `/api/holds/${holdId}/truststay` }, trustLinkSchema)).data;
}

/**
 * Server-side (Next SSR) public check. The visitor IP (CF-Connecting-IP) is forwarded so the API
 * rate-limits per guest, not per Next server (Z7). Never throws: every failure maps to a kind.
 */
export async function fetchPublicCheck(fetchFn: FetchFn, apiOrigin: string, token: string, clientIp: string | null): Promise<PublicCheck> {
  if (token.length > MAX_TOKEN || !TOKEN_PATTERN.test(token)) return { kind: "not_found" };
  const headers: Record<string, string> = clientIp && IP_PATTERN.test(clientIp) ? { "CF-Connecting-IP": clientIp } : {};
  const client = createApiClient({ fetchFn, baseUrl: apiOrigin, getToken: () => null });
  try {
    const out = await requestJson(client, { method: "GET", path: `/public/truststay/${token}`, headers }, trustReportSchema);
    return { kind: "report", report: out.data };
  } catch (e: unknown) {
    if (e instanceof ApiError && e.status === 404) return { kind: "not_found" };
    if (e instanceof ApiError && e.status === 429) return { kind: "rate_limited" };
    if (e instanceof ApiError || e instanceof NetworkError || e instanceof DOMException) return { kind: "unavailable" };
    throw e;
  }
}
