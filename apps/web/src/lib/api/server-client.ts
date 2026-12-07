import crypto from "node:crypto";
import type { NextRequest } from "next/server";

const MAX_UPLOAD_BYTES = 10 * 1024 * 1024; // 10 MB

export function buildClientForwardHeaders(req: NextRequest, accessToken?: string): Headers {
  const headers = new Headers();
  headers.set("X-Request-ID", req.headers.get("x-request-id") ?? crypto.randomUUID());

  const ua = req.headers.get("user-agent");
  if (ua) headers.set("User-Agent", ua);

  const xff = req.headers.get("x-forwarded-for");
  if (xff) headers.set("X-Forwarded-For", xff);

  const idemp = req.headers.get("idempotency-key");
  if (idemp) headers.set("Idempotency-Key", idemp);

  const contentType = req.headers.get("content-type");
  if (contentType) headers.set("Content-Type", contentType);

  if (accessToken) {
    headers.set("Authorization", `Bearer ${accessToken}`);
  }
  return headers;
}

export async function forwardToBackend(params: {
  req: NextRequest;
  targetUrl: string;
  accessToken?: string;
  rawBody?: ArrayBuffer | null;
}): Promise<Response> {
  const { req, targetUrl, accessToken, rawBody } = params;
  const contentType = req.headers.get("content-type") ?? "";
  const isMultipart = contentType.includes("multipart/form-data");

  if (rawBody && rawBody.byteLength > MAX_UPLOAD_BYTES) {
    return Response.json(
      {
        error: {
          code: "PAYLOAD_TOO_LARGE",
          message: "Upload size exceeds 10 MB limit.",
          request_id: req.headers.get("x-request-id") ?? crypto.randomUUID(),
        },
      },
      { status: 413 },
    );
  }

  const headers = buildClientForwardHeaders(req, accessToken);
  const timeoutMs = isMultipart ? 30_000 : 8_000;

  return fetch(targetUrl, {
    method: req.method,
    headers,
    body: req.method !== "GET" && req.method !== "HEAD" && rawBody ? rawBody : undefined,
    signal: AbortSignal.timeout(timeoutMs),
  });
}
