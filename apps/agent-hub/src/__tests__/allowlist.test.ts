import { describe, expect, it } from "vitest";
import { isAllowedHubPath } from "@/lib/allowlist";

describe("isAllowedHubPath", () => {
  it("allows valid GET read routes and workflow/artifact ID routes", () => {
    expect(isAllowedHubPath("GET", ["healthz"])).toBe(true);
    expect(isAllowedHubPath("GET", ["readyz"])).toBe(true);
    expect(isAllowedHubPath("GET", ["api", "v1", "agents"])).toBe(true);
    expect(isAllowedHubPath("GET", ["api", "v1", "skills"])).toBe(true);
    expect(isAllowedHubPath("GET", ["api", "v1", "mcp-servers"])).toBe(true);
    expect(isAllowedHubPath("GET", ["api", "v1", "workflows"])).toBe(true);
    expect(isAllowedHubPath("GET", ["api", "v1", "workflows", "wf-123_abc"])).toBe(true);
    expect(isAllowedHubPath("GET", ["api", "v1", "approvals"])).toBe(true);
    expect(isAllowedHubPath("GET", ["api", "v1", "artifacts", "art-9876"])).toBe(true);
    expect(isAllowedHubPath("GET", ["api", "v1", "telemetry", "summary"])).toBe(true);
    expect(isAllowedHubPath("GET", ["api", "v1", "workflows", "wf-123_abc", "traces"])).toBe(true);
  });

  it("allows valid POST workflow lifecycle and approval decision routes", () => {
    expect(isAllowedHubPath("POST", ["api", "v1", "workflows"])).toBe(true);
    expect(isAllowedHubPath("POST", ["api", "v1", "workflows", "wf-1", "start"])).toBe(true);
    expect(isAllowedHubPath("POST", ["api", "v1", "workflows", "wf-1", "resume"])).toBe(true);
    expect(isAllowedHubPath("POST", ["api", "v1", "workflows", "wf-1", "cancel"])).toBe(true);
    expect(isAllowedHubPath("POST", ["api", "v1", "approvals", "app-1", "decide"])).toBe(true);
  });

  it("rejects traversal attempts, disallowed HTTP methods, and unknown routes", () => {
    expect(isAllowedHubPath("GET", ["secret"])).toBe(false);
    expect(isAllowedHubPath("GET", ["api", "v1", "workflows", ".."])).toBe(false);
    expect(isAllowedHubPath("GET", ["api", "v1", "workflows", "%2e%2e"])).toBe(false);
    expect(isAllowedHubPath("DELETE", ["api", "v1", "workflows", "wf-1"])).toBe(false);
    expect(isAllowedHubPath("PUT", ["api", "v1", "workflows", "wf-1"])).toBe(false);
    expect(isAllowedHubPath("POST", ["api", "v1", "workflows", "wf-1", "drop"])).toBe(false);
    expect(isAllowedHubPath("POST", ["api", "v1", "agents"])).toBe(false);
  });
});
