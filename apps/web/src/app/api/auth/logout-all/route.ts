import crypto from "node:crypto";
import { NextResponse, type NextRequest } from "next/server";
import { buildClientForwardHeaders } from "@/lib/api/server-client";
import { clearAuthCookies, readSessionIdFromRequest, verifyCsrf } from "@/lib/auth/cookies";
import { getSessionStore } from "@/lib/auth/session-store";
import { ensureValidSession } from "@/lib/auth/single-flight";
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
    const session = await ensureValidSession(sid);
    if (session) {
      const { identityServiceUrl } = getServerEnv();
      try {
        await fetch(`${identityServiceUrl}/api/v1/auth/logout-all`, {
          method: "POST",
          headers: buildClientForwardHeaders(req, session.accessToken),
          signal: AbortSignal.timeout(5_000),
        });
      } catch {
        // Best-effort remote revoke; clear all local BFF sessions for this account regardless.
      }
      await store.deleteAllForAccount(session.account.id);
    } else {
      await store.delete(sid);
    }
  }

  const response = new NextResponse(null, { status: 204 });
  clearAuthCookies(response);
  return response;
}
