import crypto from "node:crypto";
import { NextResponse, type NextRequest } from "next/server";
import type { AuthResult } from "@/lib/api/types";
import { buildClientForwardHeaders } from "@/lib/api/server-client";
import { generateRandomToken, setAuthCookies, verifyCsrf } from "@/lib/auth/cookies";
import { getSessionStore } from "@/lib/auth/session-store";
import { getServerEnv } from "@/lib/config/env";

const REFRESH_TTL_MS = 7 * 24 * 60 * 60 * 1000;

export async function POST(req: NextRequest) {
  const csrf = verifyCsrf(req, false);
  if (!csrf.ok) {
    return NextResponse.json(
      { error: { code: "CSRF_REJECTED", message: csrf.reason, request_id: crypto.randomUUID() } },
      { status: 403 },
    );
  }

  let body: string;
  try {
    body = await req.text();
  } catch {
    return NextResponse.json(
      { error: { code: "BAD_REQUEST", message: "Invalid request payload.", request_id: crypto.randomUUID() } },
      { status: 400 },
    );
  }

  const { identityServiceUrl } = getServerEnv();
  const headers = buildClientForwardHeaders(req);
  headers.set("Content-Type", "application/json");

  let backendRes: Response;
  try {
    backendRes = await fetch(`${identityServiceUrl}/api/v1/auth/login`, {
      method: "POST",
      headers,
      body,
      signal: AbortSignal.timeout(8_000),
    });
  } catch {
    return NextResponse.json(
      {
        error: {
          code: "IDENTITY_UNAVAILABLE",
          message: "Unable to reach identity-service.",
          request_id: crypto.randomUUID(),
        },
      },
      { status: 502 },
    );
  }

  const text = await backendRes.text();
  if (!backendRes.ok) {
    return new NextResponse(text, {
      status: backendRes.status,
      headers: { "Content-Type": backendRes.headers.get("content-type") ?? "application/json" },
    });
  }

  const authResult = JSON.parse(text) as AuthResult;
  const sid = generateRandomToken(32);
  const csrfToken = generateRandomToken(24);
  const activeClubId = authResult.roles.find((r) => r.club_id)?.club_id ?? "";

  await getSessionStore().set({
    sid,
    accessToken: authResult.access_token,
    refreshToken: authResult.refresh_token,
    accessExpiresAt: Date.now() + authResult.expires_in * 1000,
    refreshExpiresAt: Date.now() + REFRESH_TTL_MS,
    account: authResult.account,
    roles: authResult.roles,
    activeClubId,
  });

  // Never forward raw JWTs or refresh tokens to browser storage/responses.
  const response = NextResponse.json(
    {
      authenticated: true,
      account: authResult.account,
      roles: authResult.roles,
      activeClubId,
    },
    { status: 200 },
  );
  setAuthCookies(response, sid, csrfToken);
  return response;
}
