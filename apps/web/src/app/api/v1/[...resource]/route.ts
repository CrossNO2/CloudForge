import crypto from "node:crypto";
import { NextResponse, type NextRequest } from "next/server";
import { resolveBackendTarget } from "@/lib/api/allowlist";
import { forwardToBackend } from "@/lib/api/server-client";
import { clearAuthCookies, readSessionIdFromRequest, verifyCsrf } from "@/lib/auth/cookies";
import { getSessionStore } from "@/lib/auth/session-store";
import { ensureValidSession } from "@/lib/auth/single-flight";

const MUTATION_METHODS = new Set(["POST", "PATCH", "PUT", "DELETE"]);

async function handleProxy(req: NextRequest): Promise<Response> {
  const target = resolveBackendTarget(req.nextUrl.pathname, req.method);
  if (!target) {
    return NextResponse.json(
      { error: { code: "NOT_FOUND", message: "Endpoint is not allowlisted.", request_id: crypto.randomUUID() } },
      { status: 404 },
    );
  }

  if (MUTATION_METHODS.has(req.method.toUpperCase())) {
    const csrf = verifyCsrf(req, true);
    if (!csrf.ok) {
      return NextResponse.json(
        { error: { code: "CSRF_REJECTED", message: csrf.reason, request_id: crypto.randomUUID() } },
        { status: 403 },
      );
    }
  }

  const sid = readSessionIdFromRequest(req);
  if (!sid) {
    return NextResponse.json(
      { error: { code: "UNAUTHORIZED", message: "Authentication session required.", request_id: crypto.randomUUID() } },
      { status: 401 },
    );
  }

  const session = await ensureValidSession(sid);
  if (!session) {
    const res = NextResponse.json(
      { error: { code: "UNAUTHORIZED", message: "Session expired.", request_id: crypto.randomUUID() } },
      { status: 401 },
    );
    clearAuthCookies(res);
    return res;
  }

  const rawBody =
    req.method !== "GET" && req.method !== "HEAD" ? await req.arrayBuffer() : null;

  const targetUrl = `${target.baseUrl}${req.nextUrl.pathname}${req.nextUrl.search}`;

  let backendRes: Response;
  try {
    backendRes = await forwardToBackend({
      req,
      targetUrl,
      accessToken: session.accessToken,
      rawBody,
    });

    if (backendRes.status === 401 && req.method === "GET") {
      const refreshed = await ensureValidSession(sid, { forceRefresh: true });
      if (refreshed) {
        backendRes = await forwardToBackend({
          req,
          targetUrl,
          accessToken: refreshed.accessToken,
          rawBody: null,
        });
      }
    }
  } catch {
    return NextResponse.json(
      {
        error: {
          code: "UPSTREAM_UNAVAILABLE",
          message: `Unable to reach ${target.service}-service.`,
          request_id: crypto.randomUUID(),
        },
      },
      { status: 502 },
    );
  }

  if (backendRes.status === 401) {
    await getSessionStore().delete(sid);
    const res = new NextResponse(await backendRes.text(), {
      status: 401,
      headers: { "Content-Type": backendRes.headers.get("content-type") ?? "application/json" },
    });
    clearAuthCookies(res);
    return res;
  }

  if (backendRes.status === 204) {
    return new NextResponse(null, { status: 204 });
  }

  const outHeaders = new Headers();
  const ct = backendRes.headers.get("content-type");
  if (ct) outHeaders.set("Content-Type", ct);
  const reqId = backendRes.headers.get("x-request-id");
  if (reqId) outHeaders.set("X-Request-ID", reqId);

  const bytes = await backendRes.arrayBuffer();
  return new NextResponse(bytes, {
    status: backendRes.status,
    headers: outHeaders,
  });
}

export const GET = handleProxy;
export const POST = handleProxy;
export const PATCH = handleProxy;
export const PUT = handleProxy;
export const DELETE = handleProxy;
