import type { ErrorEnvelope } from "./types";

export class ApiError extends Error {
  readonly status: number;
  readonly code: string;
  readonly requestId?: string;
  readonly details?: Array<{ field: string; reason: string }>;

  constructor(
    status: number,
    code: string,
    message: string,
    requestId?: string,
    details?: Array<{ field: string; reason: string }>,
  ) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
    this.requestId = requestId;
    this.details = details;
  }
}

export interface TokenStore {
  getAccessToken: () => string | null;
  getRefreshToken: () => string | null;
  onTokensRefreshed: (accessToken: string, refreshToken: string) => void;
  onUnauthorized: () => void;
}

let tokenStore: TokenStore | null = null;
let refreshPromise: Promise<string | null> | null = null;

export function configureApiTokenStore(store: TokenStore): void {
  tokenStore = store;
}

async function tryRefreshAccessToken(): Promise<string | null> {
  if (!tokenStore) return null;
  const refreshToken = tokenStore.getRefreshToken();
  if (!refreshToken) return null;

  if (!refreshPromise) {
    refreshPromise = (async () => {
      try {
        const res = await fetch("/api/v1/auth/refresh", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ refresh_token: refreshToken }),
        });
        if (!res.ok) {
          tokenStore?.onUnauthorized();
          return null;
        }
        const data = (await res.json()) as { access_token: string; refresh_token: string };
        tokenStore?.onTokensRefreshed(data.access_token, data.refresh_token);
        return data.access_token;
      } catch {
        tokenStore?.onUnauthorized();
        return null;
      } finally {
        refreshPromise = null;
      }
    })();
  }
  return refreshPromise;
}

export async function apiRequest<T>(
  path: string,
  init: RequestInit & { skipAuth?: boolean; idempotencyKey?: string } = {},
): Promise<T> {
  const { skipAuth = false, idempotencyKey, headers, ...rest } = init;
  const reqHeaders = new Headers(headers);

  if (!(rest.body instanceof FormData) && !reqHeaders.has("Content-Type")) {
    reqHeaders.set("Content-Type", "application/json");
  }
  if (idempotencyKey) {
    reqHeaders.set("Idempotency-Key", idempotencyKey);
  }
  if (!skipAuth && tokenStore?.getAccessToken()) {
    reqHeaders.set("Authorization", `Bearer ${tokenStore.getAccessToken()}`);
  }

  let res = await fetch(path, { ...rest, headers: reqHeaders });

  if (res.status === 401 && !skipAuth) {
    const newAccess = await tryRefreshAccessToken();
    if (newAccess) {
      reqHeaders.set("Authorization", `Bearer ${newAccess}`);
      res = await fetch(path, { ...rest, headers: reqHeaders });
    }
  }

  if (res.status === 204) {
    return undefined as T;
  }

  const text = await res.text();
  const parsed = text ? (JSON.parse(text) as unknown) : null;

  if (!res.ok) {
    const errEnv = parsed as ErrorEnvelope | null;
    if (errEnv?.error) {
      throw new ApiError(
        res.status,
        errEnv.error.code,
        errEnv.error.message,
        errEnv.error.request_id,
        errEnv.error.details,
      );
    }
    throw new ApiError(res.status, "HTTP_ERROR", `Request failed with status ${res.status}`);
  }

  return parsed as T;
}

export function makeIdempotencyKey(prefix: string): string {
  const rand =
    typeof crypto !== "undefined" && typeof crypto.randomUUID === "function"
      ? crypto.randomUUID()
      : `${Date.now()}-${Math.random().toString(36).slice(2, 10)}`;
  return `${prefix}-${rand}`;
}
