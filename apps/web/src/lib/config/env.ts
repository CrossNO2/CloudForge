import { z } from "zod";

const serverEnvSchema = z.object({
  IDENTITY_SERVICE_URL: z.string().url().default("http://localhost:8081"),
  MEMBER_SERVICE_URL: z.string().url().default("http://localhost:8082"),
  ORGANIZATION_SERVICE_URL: z.string().url().default("http://localhost:8083"),
  EVENT_SERVICE_URL: z.string().url().default("http://localhost:8084"),
  ATTENDANCE_SERVICE_URL: z.string().url().default("http://localhost:8085"),
  DASHBOARD_SERVICE_URL: z.string().url().default("http://localhost:8086"),
  REDIS_URL: z.string().trim().optional().or(z.literal("")),
  APP_ORIGIN: z.string().default("http://localhost:3000"),
  COOKIE_SECURE: z.enum(["true", "false"]).optional(),
});

export interface ServerEnv {
  identityServiceUrl: string;
  memberServiceUrl: string;
  organizationServiceUrl: string;
  eventServiceUrl: string;
  attendanceServiceUrl: string;
  dashboardServiceUrl: string;
  redisUrl: string | null;
  allowedOrigins: string[];
  cookieSecure: boolean;
}

/**
 * Validates and returns server-side runtime configuration.
 * Evaluated dynamically from process.env so container images remain topology-agnostic.
 */
export function getServerEnv(): ServerEnv {
  const parsed = serverEnvSchema.parse(process.env);
  const allowedOrigins = parsed.APP_ORIGIN.split(",")
    .map((o) => o.trim())
    .filter(Boolean);

  const cookieSecure =
    parsed.COOKIE_SECURE !== undefined
      ? parsed.COOKIE_SECURE === "true"
      : allowedOrigins.some((o) => o.startsWith("https://"));

  return {
    identityServiceUrl: parsed.IDENTITY_SERVICE_URL.replace(/\/+$/, ""),
    memberServiceUrl: parsed.MEMBER_SERVICE_URL.replace(/\/+$/, ""),
    organizationServiceUrl: parsed.ORGANIZATION_SERVICE_URL.replace(/\/+$/, ""),
    eventServiceUrl: parsed.EVENT_SERVICE_URL.replace(/\/+$/, ""),
    attendanceServiceUrl: parsed.ATTENDANCE_SERVICE_URL.replace(/\/+$/, ""),
    dashboardServiceUrl: parsed.DASHBOARD_SERVICE_URL.replace(/\/+$/, ""),
    redisUrl: parsed.REDIS_URL && parsed.REDIS_URL.length > 0 ? parsed.REDIS_URL : null,
    allowedOrigins,
    cookieSecure,
  };
}
