import { getServerEnv } from "@/lib/config/env";

export type BackendServiceName =
  | "identity"
  | "member"
  | "organization"
  | "event"
  | "attendance"
  | "dashboard";

interface AllowlistRule {
  service: BackendServiceName;
  methods: ReadonlySet<string>;
  pattern: RegExp;
}

const READ_AND_CREATE = new Set(["GET", "POST"]);

const ALLOWLIST_RULES: AllowlistRule[] = [
  // Identity service (M2) — /api/v1/auth/* lifecycle endpoints are intentionally mediated via /api/auth/*
  {
    service: "identity",
    methods: new Set(["POST"]),
    pattern: /^\/api\/v1\/accounts$/,
  },
  {
    service: "identity",
    methods: new Set(["POST"]),
    pattern: /^\/api\/v1\/clubs\/[^/]+\/admin-accounts$/,
  },
  {
    service: "identity",
    methods: new Set(["POST"]),
    pattern: /^\/api\/v1\/clubs\/[^/]+\/accounts\/[^/]+\/roles$/,
  },
  {
    service: "identity",
    methods: new Set(["DELETE"]),
    pattern: /^\/api\/v1\/clubs\/[^/]+\/accounts\/[^/]+\/roles\/[^/]+$/,
  },

  // Member & Sync service (M3 + M4)
  {
    service: "member",
    methods: READ_AND_CREATE,
    pattern: /^\/api\/v1\/clubs\/[^/]+\/(?:university-cohorts|club-cohorts|members)$/,
  },
  {
    service: "member",
    methods: new Set(["GET", "PATCH"]),
    pattern: /^\/api\/v1\/clubs\/[^/]+\/members\/[^/]+$/,
  },
  {
    service: "member",
    methods: new Set(["POST"]),
    pattern: /^\/api\/v1\/clubs\/[^/]+\/members\/[^/]+\/status$/,
  },
  {
    service: "member",
    methods: new Set(["GET"]),
    pattern: /^\/api\/v1\/clubs\/[^/]+\/members\/[^/]+\/status-history$/,
  },
  {
    service: "member",
    methods: READ_AND_CREATE,
    pattern: /^\/api\/v1\/clubs\/[^/]+\/sync\/sources$/,
  },
  {
    service: "member",
    methods: new Set(["POST"]),
    pattern: /^\/api\/v1\/clubs\/[^/]+\/sync\/imports\/preview$/,
  },
  {
    service: "member",
    methods: new Set(["POST"]),
    pattern: /^\/api\/v1\/clubs\/[^/]+\/sync\/google-sheets\/preview$/,
  },
  {
    service: "member",
    methods: new Set(["GET"]),
    pattern: /^\/api\/v1\/clubs\/[^/]+\/sync\/runs$/,
  },
  {
    service: "member",
    methods: new Set(["POST"]),
    pattern: /^\/api\/v1\/clubs\/[^/]+\/sync\/runs\/[^/]+\/(?:confirm|cancel)$/,
  },
  {
    service: "member",
    methods: new Set(["GET"]),
    pattern: /^\/api\/v1\/clubs\/[^/]+\/sync\/runs\/[^/]+\/conflicts$/,
  },
  {
    service: "member",
    methods: new Set(["POST"]),
    pattern: /^\/api\/v1\/clubs\/[^/]+\/sync\/runs\/[^/]+\/conflicts\/[^/]+\/resolve$/,
  },

  // Organization service (M6)
  {
    service: "organization",
    methods: READ_AND_CREATE,
    pattern: /^\/api\/v1\/clubs$/,
  },
  {
    service: "organization",
    methods: READ_AND_CREATE,
    pattern: /^\/api\/v1\/clubs\/[^/]+\/(?:departments|positions)$/,
  },
  {
    service: "organization",
    methods: new Set(["POST"]),
    pattern: /^\/api\/v1\/clubs\/[^/]+\/members\/[^/]+\/(?:department-assignment|position-appointments)$/,
  },
  {
    service: "organization",
    methods: new Set(["POST"]),
    pattern: /^\/api\/v1\/clubs\/[^/]+\/position-appointments\/[^/]+\/revoke$/,
  },
  {
    service: "organization",
    methods: new Set(["GET"]),
    pattern: /^\/api\/v1\/clubs\/[^/]+\/members\/[^/]+\/organization-history$/,
  },

  // Attendance service (M8) — matched before general /events routes
  {
    service: "attendance",
    methods: READ_AND_CREATE,
    pattern: /^\/api\/v1\/clubs\/[^/]+\/events\/[^/]+\/attendance-sessions$/,
  },
  {
    service: "attendance",
    methods: new Set(["POST"]),
    pattern: /^\/api\/v1\/clubs\/[^/]+\/events\/[^/]+\/attendance-sessions\/[^/]+\/(?:open|close)$/,
  },
  {
    service: "attendance",
    methods: READ_AND_CREATE,
    pattern: /^\/api\/v1\/clubs\/[^/]+\/events\/[^/]+\/attendance-sessions\/[^/]+\/records$/,
  },
  {
    service: "attendance",
    methods: new Set(["POST"]),
    pattern: /^\/api\/v1\/clubs\/[^/]+\/events\/[^/]+\/attendance-sessions\/[^/]+\/records\/bulk$/,
  },
  {
    service: "attendance",
    methods: new Set(["PATCH"]),
    pattern: /^\/api\/v1\/clubs\/[^/]+\/attendance-records\/[^/]+$/,
  },

  // Event service (M7)
  {
    service: "event",
    methods: READ_AND_CREATE,
    pattern: /^\/api\/v1\/clubs\/[^/]+\/(?:event-categories|events)$/,
  },
  {
    service: "event",
    methods: new Set(["GET", "PATCH"]),
    pattern: /^\/api\/v1\/clubs\/[^/]+\/events\/[^/]+$/,
  },
  {
    service: "event",
    methods: new Set(["POST"]),
    pattern: /^\/api\/v1\/clubs\/[^/]+\/events\/[^/]+\/(?:publish|cancel|complete)$/,
  },
  {
    service: "event",
    methods: READ_AND_CREATE,
    pattern: /^\/api\/v1\/clubs\/[^/]+\/events\/[^/]+\/participants$/,
  },
  {
    service: "event",
    methods: new Set(["DELETE"]),
    pattern: /^\/api\/v1\/clubs\/[^/]+\/events\/[^/]+\/participants\/[^/]+$/,
  },

  // Dashboard & Audit service (M9)
  {
    service: "dashboard",
    methods: new Set(["GET"]),
    pattern: /^\/api\/v1\/clubs\/[^/]+\/dashboard\/overview$/,
  },
  {
    service: "dashboard",
    methods: new Set(["GET"]),
    pattern: /^\/api\/v1\/clubs\/[^/]+\/audit-logs$/,
  },
];

export function resolveBackendTarget(
  pathname: string,
  method: string,
): { service: BackendServiceName; baseUrl: string } | null {
  const decoded = decodeURIComponent(pathname);
  if (decoded.includes("..") || decoded.includes("\\")) {
    return null;
  }

  const rule = ALLOWLIST_RULES.find(
    (entry) => entry.methods.has(method.toUpperCase()) && entry.pattern.test(pathname),
  );
  if (!rule) return null;

  const env = getServerEnv();
  const baseByService: Record<BackendServiceName, string> = {
    identity: env.identityServiceUrl,
    member: env.memberServiceUrl,
    organization: env.organizationServiceUrl,
    event: env.eventServiceUrl,
    attendance: env.attendanceServiceUrl,
    dashboard: env.dashboardServiceUrl,
  };

  return { service: rule.service, baseUrl: baseByService[rule.service] };
}
