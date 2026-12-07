import crypto from "node:crypto";
import { NextResponse, type NextRequest } from "next/server";
import { buildClientForwardHeaders } from "@/lib/api/server-client";
import { clearAuthCookies, readSessionIdFromRequest, verifyCsrf } from "@/lib/auth/cookies";
import { getSessionStore } from "@/lib/auth/session-store";
import { getServerEnv } from "@/lib/config/env";

export async function POST(req: NextRequest) {
  const csrf = verifyCsrf(req, true);
  if (!csrf.ok) {
    return NextResponse.json(
      { error: { code: "CSRF_REJECTED", message: csrf.reason, request_id: crypto.randomUUID() } },
      { status: 403 },
    );
  }

  const sid = readSessionIdFromRequest(req);
  if (sid) {
    const store = getSessionStore();
    const session = await store.get(sid);
    if (session) {
      const { identityServiceUrl } = getServerEnv();
      try {
        const headers = buildClientForwardHeaders(req, session.accessToken);
        headers.set("Content-Type", "application/json");
        await fetch(`${identityServiceUrl}/api/v1/auth/logout`, {
          method: "POST",
          headers,
          body: JSON.stringify({ refresh_token: session.refreshToken }),
          signal: AbortSignal.timeout(5_000),
        });
      } catch {
        // Best-effort backend revocation; server session store is cleared regardless.
      }
      await store.delete(sid);
    }
  }

  const response = new NextResponse(null, { status: 204 });
  clearAuthCookies(response);
  return response;
}
