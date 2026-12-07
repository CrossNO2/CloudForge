import { NextRequest, NextResponse } from "next/server";
import { afterEach, describe, expect, it } from "vitest";
import {
  clearAuthCookies,
  CSRF_COOKIE_HOST,
  CSRF_COOKIE_LOCAL,
  SESSION_COOKIE_HOST,
  SESSION_COOKIE_LOCAL,
  setAuthCookies,
  verifyCsrf,
} from "@/lib/auth/cookies";

describe("BFF cookies & CSRF verification", () => {
  const originalCookieSecure = process.env.COOKIE_SECURE;

  afterEach(() => {
    if (originalCookieSecure === undefined) {
      delete process.env.COOKIE_SECURE;
    } else {
      process.env.COOKIE_SECURE = originalCookieSecure;
    }
  });

  it("sets HttpOnly session cookie and non-HttpOnly CSRF cookie", () => {
    process.env.COOKIE_SECURE = "false";
    const res = NextResponse.json({ ok: true });
    setAuthCookies(res, "sid-123", "csrf-456");

    const sidCookie = res.cookies.get(SESSION_COOKIE_LOCAL);
    const csrfCookie = res.cookies.get(CSRF_COOKIE_LOCAL);

    expect(sidCookie?.value).toBe("sid-123");
    expect(sidCookie?.httpOnly).toBe(true);
    expect(sidCookie?.sameSite).toBe("lax");

    expect(csrfCookie?.value).toBe("csrf-456");
    expect(csrfCookie?.httpOnly).toBe(false);
    expect(csrfCookie?.sameSite).toBe("lax");
  });

  it("uses __Host- cookie prefix and Secure flag when COOKIE_SECURE=true", () => {
    process.env.COOKIE_SECURE = "true";
    const res = NextResponse.json({ ok: true });
    setAuthCookies(res, "sid-sec", "csrf-sec");

    const sidCookie = res.cookies.get(SESSION_COOKIE_HOST);
    const csrfCookie = res.cookies.get(CSRF_COOKIE_HOST);

    expect(sidCookie?.value).toBe("sid-sec");
    expect(sidCookie?.httpOnly).toBe(true);
    expect(sidCookie?.secure).toBe(true);

    expect(csrfCookie?.value).toBe("csrf-sec");
    expect(csrfCookie?.httpOnly).toBe(false);
    expect(csrfCookie?.secure).toBe(true);
  });

  it("expires all auth and CSRF cookies cleanly on clearAuthCookies", () => {
    process.env.COOKIE_SECURE = "false";
    const res = NextResponse.json({ ok: true });
    clearAuthCookies(res);

    for (const name of [SESSION_COOKIE_HOST, SESSION_COOKIE_LOCAL, CSRF_COOKIE_HOST, CSRF_COOKIE_LOCAL]) {
      const cookie = res.cookies.get(name);
      expect(cookie?.value).toBe("");
      expect(cookie?.maxAge).toBe(0);
    }
  });

  it("enforces Origin, custom BFF header, and double-submit CSRF tokens", () => {
    process.env.COOKIE_SECURE = "false";

    const loginReq = new NextRequest("http://localhost:3000/api/auth/login", {
      method: "POST",
      headers: {
        origin: "http://localhost:3000",
        "x-requested-with": "ClubHub-BFF",
      },
    });
    expect(verifyCsrf(loginReq, false)).toEqual({ ok: true });

    const foreignOriginReq = new NextRequest("http://localhost:3000/api/auth/login", {
      method: "POST",
      headers: {
        origin: "https://evil.example",
        "x-requested-with": "ClubHub-BFF",
      },
    });
    expect(verifyCsrf(foreignOriginReq, false)).toEqual({ ok: false, reason: "Origin validation failed" });

    const missingHeaderReq = new NextRequest("http://localhost:3000/api/auth/login", {
      method: "POST",
      headers: { origin: "http://localhost:3000" },
    });
    expect(verifyCsrf(missingHeaderReq, false)).toEqual({
      ok: false,
      reason: "Missing required BFF custom header",
    });

    const badDoubleSubmitReq = new NextRequest("http://localhost:3000/api/v1/clubs", {
      method: "POST",
      headers: {
        origin: "http://localhost:3000",
        "x-requested-with": "ClubHub-BFF",
        "x-csrf-token": "wrong-token",
        cookie: `${CSRF_COOKIE_LOCAL}=valid-token`,
      },
    });
    expect(verifyCsrf(badDoubleSubmitReq, true)).toEqual({ ok: false, reason: "CSRF token mismatch" });

    const validMutationReq = new NextRequest("http://localhost:3000/api/v1/clubs", {
      method: "POST",
      headers: {
        origin: "http://localhost:3000",
        "x-requested-with": "ClubHub-BFF",
        "x-csrf-token": "valid-token",
        cookie: `${CSRF_COOKIE_LOCAL}=valid-token`,
      },
    });
    expect(verifyCsrf(validMutationReq, true)).toEqual({ ok: true });
  });
});
