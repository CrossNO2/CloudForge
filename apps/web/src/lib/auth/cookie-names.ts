import type { NextRequest } from "next/server";

export const SESSION_COOKIE_LOCAL = "clubhub_sid";
export const SESSION_COOKIE_HOST = "__Host-clubhub_sid";
export const CSRF_COOKIE_LOCAL = "clubhub_csrf";
export const CSRF_COOKIE_HOST = "__Host-clubhub_csrf";
export const BFF_REQUESTED_WITH_HEADER = "ClubHub-BFF";

export function getSessionCookieName(secure: boolean): string {
  return secure ? SESSION_COOKIE_HOST : SESSION_COOKIE_LOCAL;
}

export function getCsrfCookieName(secure: boolean): string {
  return secure ? CSRF_COOKIE_HOST : CSRF_COOKIE_LOCAL;
}

export function readSessionIdFromRequest(req: NextRequest): string | null {
  return (
    req.cookies.get(SESSION_COOKIE_HOST)?.value ??
    req.cookies.get(SESSION_COOKIE_LOCAL)?.value ??
    null
  );
}

export function readCsrfCookieFromRequest(req: NextRequest): string | null {
  return (
    req.cookies.get(CSRF_COOKIE_HOST)?.value ??
    req.cookies.get(CSRF_COOKIE_LOCAL)?.value ??
    null
  );
}
