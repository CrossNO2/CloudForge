import { expect, test } from "@playwright/test";

test.describe("Live Next.js BFF Security Gates (No Route Mocking)", () => {
  test("redirects unauthenticated requests on protected pages to /login", async ({ request }) => {
    for (const protectedPath of [
      "/dashboard",
      "/members",
      "/members/66666666-6666-4666-8666-666666666666",
      "/audit-logs",
    ]) {
      const res = await request.get(protectedPath, { maxRedirects: 0 });
      expect(res.status()).toBe(307);
      expect(res.headers()["location"]).toContain("/login");
    }
  });

  test("enforces Origin, custom header, and double-submit CSRF tokens on BFF auth & proxy routes", async ({
    request,
    baseURL,
  }) => {
    const trustedOrigin = baseURL ?? "http://127.0.0.1:3100";

    // 1. Untrusted Origin rejected on login
    const evilOriginRes = await request.post("/api/auth/login", {
      headers: {
        origin: "https://evil.example",
        "x-requested-with": "ClubHub-BFF",
        "content-type": "application/json",
      },
      data: { email: "admin@clubhub.edu", password: "test" },
    });
    expect(evilOriginRes.status()).toBe(403);
    expect((await evilOriginRes.json()).error.code).toBe("CSRF_REJECTED");

    // 2. Missing X-Requested-With custom header rejected on login
    const missingCustomHeaderRes = await request.post("/api/auth/login", {
      headers: {
        origin: trustedOrigin,
        "content-type": "application/json",
      },
      data: { email: "admin@clubhub.edu", password: "test" },
    });
    expect(missingCustomHeaderRes.status()).toBe(403);
    expect((await missingCustomHeaderRes.json()).error.code).toBe("CSRF_REJECTED");

    // 3. Wrong double-submit CSRF token rejected on /api/auth/logout
    const badCsrfLogoutRes = await request.post("/api/auth/logout", {
      headers: {
        origin: trustedOrigin,
        "x-requested-with": "ClubHub-BFF",
        "x-csrf-token": "forged-token",
        cookie: "clubhub_csrf=real-token",
      },
    });
    expect(badCsrfLogoutRes.status()).toBe(403);
    expect((await badCsrfLogoutRes.json()).error.code).toBe("CSRF_REJECTED");

    // 4. Missing double-submit CSRF token rejected on /api/auth/logout-all
    const noCsrfLogoutAllRes = await request.post("/api/auth/logout-all", {
      headers: {
        origin: trustedOrigin,
        "x-requested-with": "ClubHub-BFF",
      },
    });
    expect(noCsrfLogoutAllRes.status()).toBe(403);
    expect((await noCsrfLogoutAllRes.json()).error.code).toBe("CSRF_REJECTED");
  });

  test("returns unauthenticated snapshot + CSRF cookie on GET /api/auth/session and blocks direct auth proxy", async ({
    request,
    baseURL,
  }) => {
    const trustedOrigin = baseURL ?? "http://127.0.0.1:3100";

    const sessionRes = await request.get("/api/auth/session");
    expect(sessionRes.status()).toBe(200);
    expect(await sessionRes.json()).toEqual({ authenticated: false });

    const setCookieHeader = sessionRes.headers()["set-cookie"] ?? "";
    expect(setCookieHeader).toContain("clubhub_csrf=");
    expect(setCookieHeader).not.toContain("clubhub_sid=");

    // Direct forwarding to /api/v1/auth/login must never bypass BFF auth route handlers
    const blockedProxyRes = await request.post("/api/v1/auth/login", {
      headers: {
        origin: trustedOrigin,
        "x-requested-with": "ClubHub-BFF",
        "x-csrf-token": "csrf-1",
        cookie: "clubhub_csrf=csrf-1",
        "content-type": "application/json",
      },
      data: { email: "admin@clubhub.edu", password: "test" },
    });
    expect([401, 403, 404]).toContain(blockedProxyRes.status());
  });
});
