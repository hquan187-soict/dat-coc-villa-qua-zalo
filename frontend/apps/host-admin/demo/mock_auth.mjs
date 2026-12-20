// Simulate the Host OAuth callback on the admin origin. Sessions live only in this process.
import { randomUUID } from "node:crypto";

const maxAge = 7 * 24 * 60 * 60;
const tokenTTL = 15 * 60_000;
const sessions = new Map();
const bearers = new Map();

function setCookie(res, id) {
  res.setHeader("Set-Cookie", `__Secure-vs_refresh=${id}; Path=/auth/; Max-Age=${id ? maxAge : 0}; HttpOnly; Secure; SameSite=Strict`);
}

function rotate(res, session) {
  sessions.delete(session.id);
  session.id = randomUUID();
  sessions.set(session.id, session);
  setCookie(res, session.id);
}

export function handleSession(req, res, key, send) {
  res.setHeader("Cache-Control", "no-store");
  const id = req.headers.cookie?.match(/(?:^|;\s*)__Secure-vs_refresh=([^;]+)/)?.[1];
  const session = sessions.get(id);
  if (key === "GET /auth/zalo/web/start") {
    const fresh = {};
    sessions.delete(id);
    rotate(res, fresh);
    setTimeout(() => sessions.delete(fresh.id), maxAge * 1000).unref();
    return res.writeHead(302, { Location: "/" }).end();
  }
  if (key !== "POST /auth/session/refresh" && key !== "POST /auth/session/logout") {
    return send(res, 404, { error: "not_found" });
  }
  if (req.headers["sec-fetch-site"] && req.headers["sec-fetch-site"] !== "same-origin") {
    return send(res, 403, { error: "forbidden_origin" });
  }
  if (key === "POST /auth/session/logout") {
    sessions.delete(id);
    setCookie(res, "");
    return res.writeHead(204).end();
  }
  if (!session) {
    if (id) setCookie(res, "");
    return send(res, 401, { error: "no_session" });
  }
  rotate(res, session);
  const now = new Date();
  const token = randomUUID();
  bearers.set(token, session);
  setTimeout(() => bearers.delete(token), tokenTTL).unref();
  return send(res, 200, {
    kind: "session", token, expiresAt: new Date(now.getTime() + tokenTTL).toISOString(),
    serverTime: now.toISOString(), hostId: 1, role: "host",
  });
}

export function requireBearer(req, res, send) {
  const auth = req.headers.authorization;
  const token = auth?.match(/^Bearer (\S+)$/i)?.[1];
  const session = bearers.get(token);
  // Tabs share a rotating cookie. Logout invalidates every token for this browser only.
  if (session && sessions.has(session.id)) return true;
  const error = auth ? "invalid_token" : "missing_token";
  res.setHeader("WWW-Authenticate", 'Bearer realm="villasync"' + (auth ? ', error="invalid_token"' : ""));
  send(res, 401, { error });
  return false;
}
