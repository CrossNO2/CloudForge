const SAFE_ID_RE = /^[a-zA-Z0-9][a-zA-Z0-9_-]{0,127}$/;

function normalizeSegments(pathSegments: string[]): string[] | null {
  if (!Array.isArray(pathSegments) || pathSegments.length === 0) {
    return null;
  }
  const clean: string[] = [];
  for (const raw of pathSegments) {
    let decoded = raw;
    try {
      decoded = decodeURIComponent(raw);
    } catch {
      return null;
    }
    if (
      !decoded ||
      decoded === "." ||
      decoded === ".." ||
      decoded.includes("..") ||
      decoded.includes("/") ||
      decoded.includes("\\") ||
      decoded.includes("\0")
    ) {
      return null;
    }
    clean.push(decoded);
  }
  return clean;
}

export function isAllowedHubPath(method: string, pathSegments: string[]): boolean {
  const upperMethod = method.toUpperCase();
  const segments = normalizeSegments(pathSegments);
  if (!segments) {
    return false;
  }

  const joined = segments.join("/");

  if (upperMethod === "GET") {
    if (
      joined === "healthz" ||
      joined === "readyz" ||
      joined === "api/v1/agents" ||
      joined === "api/v1/skills" ||
      joined === "api/v1/mcp-servers" ||
      joined === "api/v1/workflows" ||
      joined === "api/v1/approvals" ||
      joined === "api/v1/telemetry/summary"
    ) {
      return true;
    }

    if (
      segments.length === 4 &&
      segments[0] === "api" &&
      segments[1] === "v1" &&
      (segments[2] === "workflows" || segments[2] === "artifacts")
    ) {
      return SAFE_ID_RE.test(segments[3]);
    }

    if (
      segments.length === 5 &&
      segments[0] === "api" &&
      segments[1] === "v1" &&
      segments[2] === "workflows" &&
      SAFE_ID_RE.test(segments[3]) &&
      segments[4] === "traces"
    ) {
      return true;
    }

    return false;
  }

  if (upperMethod === "POST") {
    if (joined === "api/v1/workflows") {
      return true;
    }

    if (
      segments.length === 5 &&
      segments[0] === "api" &&
      segments[1] === "v1" &&
      segments[2] === "workflows" &&
      SAFE_ID_RE.test(segments[3])
    ) {
      return segments[4] === "start" || segments[4] === "resume" || segments[4] === "cancel";
    }

    if (
      segments.length === 5 &&
      segments[0] === "api" &&
      segments[1] === "v1" &&
      segments[2] === "approvals" &&
      SAFE_ID_RE.test(segments[3]) &&
      segments[4] === "decide"
    ) {
      return true;
    }

    return false;
  }

  return false;
}
