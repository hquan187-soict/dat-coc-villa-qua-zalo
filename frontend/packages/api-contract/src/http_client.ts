/**
 * Typed API client core — fetch is injected (tests never touch the network).
 * Every response body is parsed as `unknown` and validated by the caller's zod schema; error
 * bodies yield only a fixed `code`, nothing from the payload is echoed. The bearer token is
 * read per request from memory (getToken) and never logged.
 */
import { z } from "zod";

export type FetchFn = (input: string, init: RequestInit) => Promise<Response>;

export interface ApiClientOptions {
  fetchFn: FetchFn;
  /** "" = same origin (Next.js rewrite); Mini App: public API origin, never a secret. */
  baseUrl: string;
  getToken: () => string | null;
}

export interface ApiClient extends ApiClientOptions {
  readonly kind: "villasync-api";
}

/** Server answered with an error status (or a body that breaks the contract: bad_response). */
export class ApiError extends Error {
  readonly status: number;
  readonly code: string;

  constructor(status: number, code: string) {
    super(`API error: HTTP ${status} (${code})`);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
  }
}

/** The request never got an answer (offline, DNS, CORS). Safe to retry with the same key. */
export class NetworkError extends Error {
  constructor() {
    super("Network request failed");
    this.name = "NetworkError";
  }
}

/** Body + timing so callers can estimate server time. */
export interface Timed<T> {
  data: T;
  /** serverTime from the body when present, else the Date header (+500ms midpoint), else null. */
  serverTimeMs: number | null;
  sentAtMs: number;
  receivedAtMs: number;
}

const errorBodySchema = z.object({ error: z.string().regex(/^[a-z_]{1,40}$/) });

export function createApiClient(options: ApiClientOptions): ApiClient {
  return { ...options, kind: "villasync-api" };
}

export interface RequestSpec {
  method: "GET" | "POST" | "PUT" | "DELETE";
  path: string;
  body?: unknown;
  headers?: Record<string, string>;
  /** "include" sends the session cookie (web refresh/logout); defaults to "omit" (bearer only). */
  credentials?: RequestCredentials;
  signal?: AbortSignal;
}

/** Sends one request; 2xx -> schema-validated body, else ApiError, no answer -> NetworkError. */
export async function requestJson<T>(client: ApiClient, spec: RequestSpec, schema: z.ZodType<T>): Promise<Timed<T>> {
  const headers = new Headers(spec.headers);
  const token = client.getToken();
  if (token) headers.set("Authorization", `Bearer ${token}`);
  const init: RequestInit = { method: spec.method, headers, credentials: spec.credentials ?? "omit" };
  if (spec.signal) init.signal = spec.signal;
  if (spec.body !== undefined) {
    headers.set("Content-Type", "application/json");
    init.body = JSON.stringify(spec.body);
  }
  const sentAtMs = Date.now();
  let res: Response;
  try {
    res = await client.fetchFn(client.baseUrl + spec.path, init);
  } catch (e: unknown) {
    if (e instanceof TypeError) throw new NetworkError();
    throw e;
  }
  const receivedAtMs = Date.now();
  const parsed = await readJson(res);
  if (!res.ok) {
    const err = errorBodySchema.safeParse(parsed);
    throw new ApiError(res.status, err.success ? err.data.error : "unknown");
  }
  const body = schema.safeParse(parsed);
  if (!body.success) throw new ApiError(res.status, "bad_response");
  return { data: body.data, serverTimeMs: serverTimeOf(parsed, res), sentAtMs, receivedAtMs };
}

async function readJson(res: Response): Promise<unknown> {
  const text = await res.text();
  if (text === "") return null;
  try {
    return JSON.parse(text);
  } catch (e: unknown) {
    if (e instanceof SyntaxError) return null;
    throw e;
  }
}

const serverTimeSchema = z.object({ serverTime: z.iso.datetime({ offset: true }) });

function serverTimeOf(body: unknown, res: Response): number | null {
  const fromBody = serverTimeSchema.safeParse(body);
  if (fromBody.success) return Date.parse(fromBody.data.serverTime);
  const date = res.headers.get("Date");
  const ms = date === null ? Number.NaN : Date.parse(date);
  // Date is truncated to whole seconds: the true instant is in [ms, ms+1000) -> use the midpoint.
  return Number.isFinite(ms) ? ms + 500 : null;
}

export function assertPositiveId(id: number, name: string): void {
  if (!Number.isSafeInteger(id) || id <= 0) throw new RangeError(`${name} must be a positive integer`);
}
