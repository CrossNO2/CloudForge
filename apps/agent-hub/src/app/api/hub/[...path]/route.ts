import { NextRequest, NextResponse } from "next/server";
import { isAllowedHubPath } from "@/lib/allowlist";

const UPSTREAM_BASE = (process.env.AGENT_HUB_API_URL || "http://127.0.0.1:8090").replace(/\/+$/, "");

async function forwardRequest(
  req: NextRequest,
  context: { params: Promise<{ path: string[] }> },
): Promise<NextResponse> {
  const { path } = await context.params;

  if (!isAllowedHubPath(req.method, path)) {
    return NextResponse.json(
      { detail: `Blocked by Agent Hub BFF allowlist (${req.method} /${path.join("/")}).` },
      { status: 403 },
    );
  }

  const upstreamUrl = new URL(`${UPSTREAM_BASE}/${path.map((seg) => encodeURIComponent(seg)).join("/")}`);
  req.nextUrl.searchParams.forEach((value, key) => {
    upstreamUrl.searchParams.append(key, value);
  });

  try {
    const bodyText = req.method === "POST" ? await req.text() : undefined;
    const upstreamRes = await fetch(upstreamUrl.toString(), {
      method: req.method,
      headers: {
        "Content-Type": "application/json",
        Accept: "application/json",
      },
      body: bodyText && bodyText.length > 0 ? bodyText : undefined,
      cache: "no-store",
    });

    const rawText = await upstreamRes.text();
    const contentType = upstreamRes.headers.get("content-type") || "application/json";

    return new NextResponse(rawText, {
      status: upstreamRes.status,
      headers: {
        "Content-Type": contentType,
        "Cache-Control": "no-store",
      },
    });
  } catch (err) {
    const message = err instanceof Error ? err.message : "Failed to reach Agent Hub API upstream.";
    return NextResponse.json(
      { detail: `Agent Hub API unreachable: ${message}` },
      { status: 502 },
    );
  }
}

export async function GET(
  req: NextRequest,
  context: { params: Promise<{ path: string[] }> },
): Promise<NextResponse> {
  return forwardRequest(req, context);
}

export async function POST(
  req: NextRequest,
  context: { params: Promise<{ path: string[] }> },
): Promise<NextResponse> {
  return forwardRequest(req, context);
}
