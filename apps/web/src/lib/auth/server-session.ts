import crypto from "node:crypto";
import { cookies } from "next/headers";
import type { BackendServiceName } from "@/lib/api/allowlist";
import type { ClubView } from "@/lib/api/types";
import { SESSION_COOKIE_HOST, SESSION_COOKIE_LOCAL } from "@/lib/auth/cookie-names";
import type { BffSessionSnapshot } from "@/lib/auth/session";
import { ensureValidSession } from "@/lib/auth/single-flight";
import { getServerEnv } from "@/lib/config/env";

export interface ServerSessionResult {
  sid: string;
  accessToken: string;
  snapshot: BffSessionSnapshot;
  activeClubId: string;
}

function getServiceBaseUrl(service: BackendServiceName): string {
  const env = getServerEnv();
  const baseByService: Record<BackendServiceName, string> = {
    identity: env.identityServiceUrl,
    member: env.memberServiceUrl,
    organization: env.organizationServiceUrl,
    event: env.eventServiceUrl,
    attendance: env.attendanceServiceUrl,
    dashboard: env.dashboardServiceUrl,
  };
  return baseByService[service];
}

export async function hasSessionCookie(): Promise<boolean> {
  const jar = await cookies();
  return Boolean(jar.get(SESSION_COOKIE_HOST)?.value || jar.get(SESSION_COOKIE_LOCAL)?.value);
}

export async function getServerSession(): Promise<ServerSessionResult | null> {
  try {
    const jar = await cookies();
    const sid = jar.get(SESSION_COOKIE_HOST)?.value || jar.get(SESSION_COOKIE_LOCAL)?.value || null;
    if (!sid) return null;

    const session = await ensureValidSession(sid);
    if (!session) return null;

    let activeClubId = session.activeClubId || session.roles.find((r) => r.club_id)?.club_id || "";
    const isSuperAdmin = session.roles.some((r) => r.role_code === "SUPER_ADMIN" && !r.club_id);

    if (!activeClubId && isSuperAdmin) {
      const clubsRes = await serverBackendFetch<{ data: ClubView[] }>(
        "organization",
        "/api/v1/clubs",
        session.accessToken,
      );
      if (clubsRes?.data && clubsRes.data.length > 0) {
        activeClubId = clubsRes.data[0].id;
      }
    }

    return {
      sid,
      accessToken: session.accessToken,
      activeClubId,
      snapshot: {
        authenticated: true,
        account: session.account,
        roles: session.roles,
        activeClubId,
      },
    };
  } catch {
    return null;
  }
}

export async function serverBackendFetch<T>(
  service: BackendServiceName,
  path: string,
  accessToken: string,
): Promise<T | null> {
  try {
    const baseUrl = getServiceBaseUrl(service);
    const res = await fetch(`${baseUrl}${path}`, {
      method: "GET",
      headers: {
        Authorization: `Bearer ${accessToken}`,
        "X-Request-ID": crypto.randomUUID(),
      },
      cache: "no-store",
      signal: AbortSignal.timeout(5_000),
    });
    if (!res.ok) return null;
    return (await res.json()) as T;
  } catch {
    return null;
  }
}
