import crypto from "node:crypto";
import { NextResponse, type NextRequest } from "next/server";
import { clearAuthCookies, readSessionIdFromRequest, verifyCsrf } from "@/lib/auth/cookies";
import { ensureValidSession } from "@/lib/auth/single-flight";

export async function POST(req: NextRequest) {
  const csrf = verifyCsrf(req, true);
  if (!csrf.ok) {
    return NextResponse.json(
      { error: { code: "CSRF_REJECTED", message: csrf.reason, request_id: crypto.randomUUID() } },
      { status: 403 },
    );
  }

  const sid = readSessionIdFromRequest(req);
  if (!sid) {
    const res = NextResponse.json(
      { error: { code: "UNAUTHORIZED", message: "No active session.", request_id: crypto.randomUUID() } },
      { status: 401 },
    );
    clearAuthCookies(res);
    return res;
  }

  const session = await ensureValidSession(sid, { forceRefresh: true });
  if (!session) {
    const res = NextResponse.json(
      { error: { code: "UNAUTHORIZED", message: "Session expired.", request_id: crypto.randomUUID() } },
      { status: 401 },
    );
    clearAuthCookies(res);
    return res;
  }

  return NextResponse.json({ authenticated: true }, { status: 200 });
}
