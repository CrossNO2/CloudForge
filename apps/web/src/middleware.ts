import { NextResponse, type NextRequest } from "next/server";
import { readSessionIdFromRequest } from "@/lib/auth/cookie-names";

const PROTECTED_PREFIXES = [
  "/dashboard",
  "/members",
  "/sync",
  "/organization",
  "/events",
  "/attendance",
  "/audit-logs",
  "/accounts",
];

export function middleware(req: NextRequest) {
  const { pathname } = req.nextUrl;
  const isProtected = PROTECTED_PREFIXES.some(
    (prefix) => pathname === prefix || pathname.startsWith(`${prefix}/`),
  );
  if (!isProtected) {
    return NextResponse.next();
  }

  const sid = readSessionIdFromRequest(req);
  if (!sid) {
    const loginUrl = new URL("/login", req.url);
    return NextResponse.redirect(loginUrl);
  }

  return NextResponse.next();
}

export const config = {
  matcher: [
    "/dashboard/:path*",
    "/members/:path*",
    "/sync/:path*",
    "/organization/:path*",
    "/events/:path*",
    "/attendance/:path*",
    "/audit-logs/:path*",
    "/accounts/:path*",
  ],
};
