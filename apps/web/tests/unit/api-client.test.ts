import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiError, apiRequest, configureUnauthorizedHandler } from "@/lib/api/client";

describe("apiRequest client helper", () => {
  afterEach(() => {
    vi.restoreAllMocks();
    document.cookie = "clubhub_csrf=; Max-Age=0; path=/";
  });

  it("attaches X-Requested-With and X-CSRF-Token on mutating requests, but not GET", async () => {
    document.cookie = "clubhub_csrf=csrf-token-xyz; path=/";

    const fetchSpy = vi
      .spyOn(globalThis, "fetch")
      .mockImplementation(async () => new Response(JSON.stringify({ ok: true }), { status: 200 }));

    await apiRequest("/api/v1/clubs");
    const getHeaders = fetchSpy.mock.calls[0]?.[1]?.headers as Headers;
    expect(getHeaders.get("X-Requested-With")).toBe("ClubHub-BFF");
    expect(getHeaders.get("X-CSRF-Token")).toBeNull();

    await apiRequest("/api/v1/clubs/c1/members", {
      method: "POST",
      idempotencyKey: "idem-1",
      body: JSON.stringify({ member_code: "CF001", full_name: "Test" }),
    });
    const postInit = fetchSpy.mock.calls[1]?.[1];
    const postHeaders = postInit?.headers as Headers;
    expect(postInit?.credentials).toBe("same-origin");
    expect(postHeaders.get("X-Requested-With")).toBe("ClubHub-BFF");
    expect(postHeaders.get("X-CSRF-Token")).toBe("csrf-token-xyz");
    expect(postHeaders.get("Idempotency-Key")).toBe("idem-1");
  });

  it("invokes unauthorized handler on 401 and throws structured ApiError", async () => {
    const onUnauthorized = vi.fn();
    configureUnauthorizedHandler(onUnauthorized);

    vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(
      new Response(
        JSON.stringify({
          error: {
            code: "UNAUTHORIZED",
            message: "Session expired.",
            request_id: "req-401",
          },
        }),
        { status: 401 },
      ),
    );

    await expect(apiRequest("/api/v1/clubs")).rejects.toMatchObject({
      name: "ApiError",
      status: 401,
      code: "UNAUTHORIZED",
      message: "Session expired.",
      requestId: "req-401",
    } satisfies Partial<ApiError>);

    expect(onUnauthorized).toHaveBeenCalledTimes(1);
  });

  it("returns undefined on 204 No Content", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(new Response(null, { status: 204 }));
    const res = await apiRequest<void>("/api/auth/logout", { method: "POST", skipAuth: true });
    expect(res).toBeUndefined();
  });
});
