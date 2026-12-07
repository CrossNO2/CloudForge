import crypto from "node:crypto";
import type { NextRequest, NextResponse } from "next/server";
import { getServerEnv } from "@/lib/config/env";
import {
  BFF_REQUESTED_WITH_HEADER,
  CSRF_COOKIE_HOST,
  CSRF_COOKIE_LOCAL,
  SESSION_COOKIE_HOST,
  SESSION_COOKIE_LOCAL,
  getCsrfCookieName,
  getSessionCookieName,
  readCsrfCookieFromRequest,
  readSessionIdFromRequest,
} from "@/lib/auth/cookie-names";

export {
  BFF_REQUESTED_WITH_HEADER,
  CSRF_COOKIE_HOST,
  CSRF_COOKIE_LOCAL,
  SESSION_COOKIE_HOST,
  SESSION_COOKIE_LOCAL,
  getCsrfCookieName,
  getSessionCookieName,
  readCsrfCookieFromRequest,
  readSessionIdFromRequest,
};

const SEVEN_DAYS_SECONDS = 60 * 60 * 24 * 7;

export function generateRandomToken(bytes = 32): string {
  return crypto.randomBytes(bytes).toString("base64url");
}

export function setAuthCookies(res: NextResponse, sid: string, csrfToken: string): void {
  const { cookieSecure } = getServerEnv();
  const base = {
    path: "/",
    sameSite: "lax" as const,
    secure: cookieSecure,
    maxAge: SEVEN_DAYS_SECONDS,
  };

  res.cookies.set(getSessionCookieName(cookieSecure), sid, {
    ...base,
    httpOnly: true,
  });

  // Double-submit CSRF cookie intentionally readable by same-origin browser JS.
  res.cookies.set(getCsrfCookieName(cookieSecure), csrfToken, {
    ...base,
    httpOnly: false,
  });
}

export function setCsrfCookieOnly(res: NextResponse, csrfToken: string): void {
  const { cookieSecure } = getServerEnv();
  res.cookies.set(getCsrfCookieName(cookieSecure), csrfToken, {
    path: "/",
    sameSite: "lax",
    secure: cookieSecure,
    httpOnly: false,
    maxAge: SEVEN_DAYS_SECONDS,
  });
}

export function clearAuthCookies(res: NextResponse): void {
  const { cookieSecure } = getServerEnv();
  const names = [SESSION_COOKIE_HOST, SESSION_COOKIE_LOCAL, CSRF_COOKIE_HOST, CSRF_COOKIE_LOCAL];
  for (const name of names) {
    res.cookies.set(name, "", {
      path: "/",
      sameSite: "lax",
      secure: name.startsWith("__Host-") ? true : cookieSecure,
      httpOnly: name.includes("_sid"),
      maxAge: 0,
    });
  }
}

function timingSafeEqualString(a: string, b: string): boolean {
  const aBuf = Buffer.from(a, "utf8");
  const bBuf = Buffer.from(b, "utf8");
  if (aBuf.length !== bBuf.length) return false;
  return crypto.timingSafeEqual(aBuf, bBuf);
}

export function verifyCsrf(
  req: NextRequest,
  requireDoubleSubmit: boolean,
): { ok: true } | { ok: false; reason: string } {
  const { allowedOrigins } = getServerEnv();
  const allowedSet = new Set([...allowedOrigins, req.nextUrl.origin]);

  const originHeader = req.headers.get("origin");
  const refererHeader = req.headers.get("referer");

  let requestOrigin: string | null = originHeader;
  if (!requestOrigin && refererHeader) {
    try {
      requestOrigin = new URL(refererHeader).origin;
    } catch {
      return { ok: false, reason: "Malformed Referer header" };
    }
  }

  if (!requestOrigin || !allowedSet.has(requestOrigin)) {
    return { ok: false, reason: "Origin validation failed" };
  }

  if (req.headers.get("x-requested-with") !== BFF_REQUESTED_WITH_HEADER) {
    return { ok: false, reason: "Missing required BFF custom header" };
  }

  if (requireDoubleSubmit) {
    const cookieToken = readCsrfCookieFromRequest(req);
    const headerToken = req.headers.get("x-csrf-token");
    if (!cookieToken || !headerToken || !timingSafeEqualString(cookieToken, headerToken)) {
      return { ok: false, reason: "CSRF token mismatch" };
    }
  }

  return { ok: true };
}
