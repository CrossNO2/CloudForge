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

let unauthorizedHandler: (() => void) | null = null;

export function configureUnauthorizedHandler(handler: () => void): void {
  unauthorizedHandler = handler;
}

function readCsrfTokenFromCookie(): string | null {
  if (typeof document === "undefined") return null;
  const cookies = document.cookie.split(";");
  for (const part of cookies) {
    const trimmed = part.trim();
    if (trimmed.startsWith("__Host-clubhub_csrf=")) {
      return decodeURIComponent(trimmed.slice("__Host-clubhub_csrf=".length));
    }
    if (trimmed.startsWith("clubhub_csrf=")) {
      return decodeURIComponent(trimmed.slice("clubhub_csrf=".length));
    }
  }
  return null;
}

export async function apiRequest<T>(
  path: string,
  init: RequestInit & { skipAuth?: boolean; idempotencyKey?: string } = {},
): Promise<T> {
  const { skipAuth = false, idempotencyKey, headers, ...rest } = init;
  const reqHeaders = new Headers(headers);
  const method = (rest.method ?? "GET").toUpperCase();

  if (!(rest.body instanceof FormData) && !reqHeaders.has("Content-Type")) {
    reqHeaders.set("Content-Type", "application/json");
  }
  if (idempotencyKey) {
    reqHeaders.set("Idempotency-Key", idempotencyKey);
  }

  reqHeaders.set("X-Requested-With", "ClubHub-BFF");

  if (method !== "GET" && method !== "HEAD" && method !== "OPTIONS") {
    const csrf = readCsrfTokenFromCookie();
    if (csrf) {
      reqHeaders.set("X-CSRF-Token", csrf);
    }
  }

  const res = await fetch(path, {
    ...rest,
    method,
    headers: reqHeaders,
    credentials: "same-origin",
  });

  if (res.status === 401 && !skipAuth) {
    unauthorizedHandler?.();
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

export function makeIdempotencyKey(prefix = "clubhub"): string {
  if (typeof crypto !== "undefined" && typeof crypto.randomUUID === "function") {
    return `${prefix}-${crypto.randomUUID()}`;
  }
  return `${prefix}-${Date.now()}-${Math.random().toString(36).slice(2, 10)}`;
}
