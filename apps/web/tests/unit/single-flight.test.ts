import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { getSessionStore, type BffSessionData } from "@/lib/auth/session-store";
import { ensureValidSession } from "@/lib/auth/single-flight";

function makeSession(overrides: Partial<BffSessionData> = {}): BffSessionData {
  return {
    sid: "test-sid-1",
    accessToken: "access-old",
    refreshToken: "refresh-old",
    accessExpiresAt: Date.now() + 300_000,
    refreshExpiresAt: Date.now() + 86_400_000,
    account: {
      id: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa",
      email: "admin@clubhub.edu",
      full_name: "Club Admin",
      status: "ACTIVE",
      created_at: new Date().toISOString(),
    },
    roles: [{ role_code: "CLUB_ADMIN", club_id: "11111111-1111-4111-8111-111111111111" }],
    ...overrides,
  };
}

describe("ensureValidSession single-flight refresh", () => {
  const originalRedisUrl = process.env.REDIS_URL;

  beforeEach(() => {
    delete process.env.REDIS_URL;
  });

  afterEach(async () => {
    vi.restoreAllMocks();
    const store = getSessionStore();
    await store.delete("test-sid-1");
    if (originalRedisUrl !== undefined) {
      process.env.REDIS_URL = originalRedisUrl;
    }
  });

  it("returns valid non-expired session without calling identity-service", async () => {
    const store = getSessionStore();
    await store.set(makeSession());
    const fetchSpy = vi.spyOn(globalThis, "fetch");

    const resolved = await ensureValidSession("test-sid-1");
    expect(resolved?.accessToken).toBe("access-old");
    expect(fetchSpy).not.toHaveBeenCalled();
  });

  it("coalesces 5 concurrent expired-token requests into a single refresh call", async () => {
    const store = getSessionStore();
    await store.set(
      makeSession({
        accessExpiresAt: Date.now() - 5_000,
      }),
    );

    const fetchSpy = vi.spyOn(globalThis, "fetch").mockImplementation(async () => {
      await new Promise((r) => setTimeout(r, 80));
      return new Response(
        JSON.stringify({
          access_token: "access-rotated",
          refresh_token: "refresh-rotated",
          expires_in: 900,
        }),
        { status: 200, headers: { "Content-Type": "application/json" } },
      );
    });

    const results = await Promise.all(
      Array.from({ length: 5 }, () => ensureValidSession("test-sid-1")),
    );

    expect(fetchSpy).toHaveBeenCalledTimes(1);
    for (const item of results) {
      expect(item?.accessToken).toBe("access-rotated");
      expect(item?.refreshToken).toBe("refresh-rotated");
    }
  });

  it("deletes session and returns null when identity-service rejects refresh with 401", async () => {
    const store = getSessionStore();
    await store.set(
      makeSession({
        accessExpiresAt: Date.now() - 5_000,
      }),
    );

    vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(new Response(null, { status: 401 }));

    const resolved = await ensureValidSession("test-sid-1");
    expect(resolved).toBeNull();
    expect(await store.get("test-sid-1")).toBeNull();
  });
});
