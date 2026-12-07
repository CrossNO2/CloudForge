import { getServerEnv } from "@/lib/config/env";
import { generateRandomToken } from "@/lib/auth/cookies";
import { getSessionStore, type BffSessionData } from "@/lib/auth/session-store";

interface IdentityRefreshResponse {
  access_token: string;
  refresh_token: string;
  expires_in: number;
}

const EXPIRY_BUFFER_MS = 30_000;
const LOCK_TTL_MS = 5_000;

async function sleep(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

/**
 * Ensures the session has a valid non-expired access token, coordinating refresh token rotation
 * across concurrent requests and multiple Next.js instances via a distributed single-flight lock.
 */
export async function ensureValidSession(
  sid: string,
  options?: { forceRefresh?: boolean },
): Promise<BffSessionData | null> {
  const store = getSessionStore();
  const initial = await store.get(sid);
  if (!initial) return null;

  const force = options?.forceRefresh ?? false;
  if (!force && initial.accessExpiresAt > Date.now() + EXPIRY_BUFFER_MS) {
    return initial;
  }

  const lockToken = generateRandomToken(16);
  const acquired = await store.acquireRefreshLock(sid, lockToken, LOCK_TTL_MS);

  if (!acquired) {
    for (let i = 0; i < 40; i++) {
      await sleep(50);
      const updated = await store.get(sid);
      if (!updated) return null;
      if (updated.accessToken !== initial.accessToken && updated.accessExpiresAt > Date.now() + 10_000) {
        return updated;
      }
    }
    return ensureValidSession(sid, { forceRefresh: false });
  }

  try {
    // Re-read inside lock in case another instance completed rotation right before lock acquisition.
    const latest = await store.get(sid);
    if (!latest) return null;
    if (!force && latest.accessExpiresAt > Date.now() + EXPIRY_BUFFER_MS) {
      return latest;
    }

    const { identityServiceUrl } = getServerEnv();
    const res = await fetch(`${identityServiceUrl}/api/v1/auth/refresh`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ refresh_token: latest.refreshToken }),
      signal: AbortSignal.timeout(8_000),
    });

    if (!res.ok) {
      if (res.status === 401 || res.status === 403) {
        await store.delete(sid);
        return null;
      }
      throw new Error(`Identity refresh failed with status ${res.status}`);
    }

    const refreshed = (await res.json()) as IdentityRefreshResponse;
    const nextSession: BffSessionData = {
      ...latest,
      accessToken: refreshed.access_token,
      refreshToken: refreshed.refresh_token,
      accessExpiresAt: Date.now() + refreshed.expires_in * 1000,
    };
    await store.set(nextSession);
    return nextSession;
  } catch {
    return null;
  } finally {
    await store.releaseRefreshLock(sid, lockToken);
  }
}
