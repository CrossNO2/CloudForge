import crypto from "node:crypto";
import { NextResponse, type NextRequest } from "next/server";
import {
  clearAuthCookies,
  generateRandomToken,
  readCsrfCookieFromRequest,
  readSessionIdFromRequest,
  setCsrfCookieOnly,
  verifyCsrf,
} from "@/lib/auth/cookies";
import { getSessionStore } from "@/lib/auth/session-store";
import { ensureValidSession } from "@/lib/auth/single-flight";

export async function GET(req: NextRequest) {
  const sid = readSessionIdFromRequest(req);
  const existingCsrf = readCsrfCookieFromRequest(req);

  if (!sid) {
    const res = NextResponse.json({ authenticated: false }, { status: 200 });
    if (!existingCsrf) {
      setCsrfCookieOnly(res, generateRandomToken(24));
    }
    return res;
  }

  const session = await ensureValidSession(sid);
  if (!session) {
    const res = NextResponse.json({ authenticated: false }, { status: 200 });
    clearAuthCookies(res);
    setCsrfCookieOnly(res, generateRandomToken(24));
    return res;
  }

  const res = NextResponse.json(
    {
      authenticated: true,
      account: session.account,
      roles: session.roles,
      activeClubId: session.activeClubId ?? "",
    },
    { status: 200 },
  );
  if (!existingCsrf) {
    setCsrfCookieOnly(res, generateRandomToken(24));
  }
  return res;
}

export async function PATCH(req: NextRequest) {
  const csrf = verifyCsrf(req, true);
  if (!csrf.ok) {
    return NextResponse.json(
      { error: { code: "CSRF_REJECTED", message: csrf.reason, request_id: crypto.randomUUID() } },
      { status: 403 },
    );
  }

  const sid = readSessionIdFromRequest(req);
  if (!sid) {
    return NextResponse.json(
      { error: { code: "UNAUTHORIZED", message: "Authentication required.", request_id: crypto.randomUUID() } },
      { status: 401 },
    );
  }

  const store = getSessionStore();
  const session = await store.get(sid);
  if (!session) {
    return NextResponse.json(
      { error: { code: "UNAUTHORIZED", message: "Session expired.", request_id: crypto.randomUUID() } },
      { status: 401 },
    );
  }

  const body = (await req.json()) as { activeClubId?: string };
  const activeClubId = typeof body.activeClubId === "string" ? body.activeClubId : "";
  await store.set({ ...session, activeClubId });

  return NextResponse.json({ activeClubId }, { status: 200 });
}
