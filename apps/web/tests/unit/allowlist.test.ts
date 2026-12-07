import { describe, expect, it } from "vitest";
import { resolveBackendTarget } from "@/lib/api/allowlist";

describe("BFF proxy allowlist", () => {
  it("resolves valid routes across all 6 Go services", () => {
    expect(resolveBackendTarget("/api/v1/accounts", "POST")?.service).toBe("identity");
    expect(resolveBackendTarget("/api/v1/clubs/c1/members", "GET")?.service).toBe("member");
    expect(resolveBackendTarget("/api/v1/clubs/c1/sync/google-sheets/preview", "POST")?.service).toBe("member");
    expect(resolveBackendTarget("/api/v1/clubs/c1/departments", "POST")?.service).toBe("organization");
    expect(resolveBackendTarget("/api/v1/clubs/c1/events", "GET")?.service).toBe("event");
    expect(
      resolveBackendTarget("/api/v1/clubs/c1/events/e1/attendance-sessions/s1/records", "POST")?.service,
    ).toBe("attendance");
    expect(resolveBackendTarget("/api/v1/clubs/c1/dashboard/overview", "GET")?.service).toBe("dashboard");
    expect(resolveBackendTarget("/api/v1/clubs/c1/audit-logs", "GET")?.service).toBe("dashboard");
  });

  it("blocks direct forwarding to /api/v1/auth/* lifecycle endpoints", () => {
    expect(resolveBackendTarget("/api/v1/auth/login", "POST")).toBeNull();
    expect(resolveBackendTarget("/api/v1/auth/refresh", "POST")).toBeNull();
    expect(resolveBackendTarget("/api/v1/auth/logout", "POST")).toBeNull();
    expect(resolveBackendTarget("/api/v1/auth/logout-all", "POST")).toBeNull();
    expect(resolveBackendTarget("/api/v1/auth/me", "GET")).toBeNull();
  });

  it("blocks path traversal and disallowed HTTP methods", () => {
    expect(resolveBackendTarget("/api/v1/clubs/../admin", "GET")).toBeNull();
    expect(resolveBackendTarget("/api/v1/clubs/%2e%2e/secrets", "GET")).toBeNull();
    expect(resolveBackendTarget("/api/v1/clubs/c1/members\\extra", "GET")).toBeNull();
    expect(resolveBackendTarget("/api/v1/clubs/c1/members", "DELETE")).toBeNull();
    expect(resolveBackendTarget("/api/v1/clubs/c1/audit-logs", "POST")).toBeNull();
    expect(resolveBackendTarget("/api/v1/clubs/c1/sync/google-sheets/preview", "GET")).toBeNull();
  });
});
