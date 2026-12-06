import type { NextConfig } from "next";

const identityURL = process.env.IDENTITY_SERVICE_URL ?? "http://localhost:8081";
const memberURL = process.env.MEMBER_SERVICE_URL ?? "http://localhost:8082";
const orgURL = process.env.ORGANIZATION_SERVICE_URL ?? "http://localhost:8083";
const eventURL = process.env.EVENT_SERVICE_URL ?? "http://localhost:8084";
const attendanceURL = process.env.ATTENDANCE_SERVICE_URL ?? "http://localhost:8085";
const dashboardURL = process.env.DASHBOARD_SERVICE_URL ?? "http://localhost:8086";

const nextConfig: NextConfig = {
  output: "standalone",
  async rewrites() {
    return [
      // Identity service (M2)
      { source: "/api/v1/auth/:path*", destination: `${identityURL}/api/v1/auth/:path*` },
      { source: "/api/v1/accounts", destination: `${identityURL}/api/v1/accounts` },
      { source: "/api/v1/clubs/:club_id/admin-accounts", destination: `${identityURL}/api/v1/clubs/:club_id/admin-accounts` },
      { source: "/api/v1/clubs/:club_id/accounts/:account_id/roles/:path*", destination: `${identityURL}/api/v1/clubs/:club_id/accounts/:account_id/roles/:path*` },
      { source: "/api/v1/clubs/:club_id/accounts/:account_id/roles", destination: `${identityURL}/api/v1/clubs/:club_id/accounts/:account_id/roles` },

      // Member & Spreadsheet Sync service (M3 + M4)
      { source: "/api/v1/clubs/:club_id/university-cohorts", destination: `${memberURL}/api/v1/clubs/:club_id/university-cohorts` },
      { source: "/api/v1/clubs/:club_id/club-cohorts", destination: `${memberURL}/api/v1/clubs/:club_id/club-cohorts` },
      { source: "/api/v1/clubs/:club_id/members", destination: `${memberURL}/api/v1/clubs/:club_id/members` },
      { source: "/api/v1/clubs/:club_id/members/:member_id", destination: `${memberURL}/api/v1/clubs/:club_id/members/:member_id` },
      { source: "/api/v1/clubs/:club_id/members/:member_id/status", destination: `${memberURL}/api/v1/clubs/:club_id/members/:member_id/status` },
      { source: "/api/v1/clubs/:club_id/members/:member_id/status-history", destination: `${memberURL}/api/v1/clubs/:club_id/members/:member_id/status-history` },
      { source: "/api/v1/clubs/:club_id/sync/:path*", destination: `${memberURL}/api/v1/clubs/:club_id/sync/:path*` },

      // Organization service (M6)
      { source: "/api/v1/clubs", destination: `${orgURL}/api/v1/clubs` },
      { source: "/api/v1/clubs/:club_id/departments", destination: `${orgURL}/api/v1/clubs/:club_id/departments` },
      { source: "/api/v1/clubs/:club_id/positions", destination: `${orgURL}/api/v1/clubs/:club_id/positions` },
      { source: "/api/v1/clubs/:club_id/members/:member_id/department-assignment", destination: `${orgURL}/api/v1/clubs/:club_id/members/:member_id/department-assignment` },
      { source: "/api/v1/clubs/:club_id/members/:member_id/position-appointments", destination: `${orgURL}/api/v1/clubs/:club_id/members/:member_id/position-appointments` },
      { source: "/api/v1/clubs/:club_id/position-appointments/:appointment_id/revoke", destination: `${orgURL}/api/v1/clubs/:club_id/position-appointments/:appointment_id/revoke` },
      { source: "/api/v1/clubs/:club_id/members/:member_id/organization-history", destination: `${orgURL}/api/v1/clubs/:club_id/members/:member_id/organization-history` },

      // Attendance service (M8) — matched before general /events/:event_id routes
      { source: "/api/v1/clubs/:club_id/events/:event_id/attendance-sessions/:path*", destination: `${attendanceURL}/api/v1/clubs/:club_id/events/:event_id/attendance-sessions/:path*` },
      { source: "/api/v1/clubs/:club_id/events/:event_id/attendance-sessions", destination: `${attendanceURL}/api/v1/clubs/:club_id/events/:event_id/attendance-sessions` },
      { source: "/api/v1/clubs/:club_id/attendance-records/:record_id", destination: `${attendanceURL}/api/v1/clubs/:club_id/attendance-records/:record_id` },

      // Event service (M7)
      { source: "/api/v1/clubs/:club_id/event-categories", destination: `${eventURL}/api/v1/clubs/:club_id/event-categories` },
      { source: "/api/v1/clubs/:club_id/events/:path*", destination: `${eventURL}/api/v1/clubs/:club_id/events/:path*` },
      { source: "/api/v1/clubs/:club_id/events", destination: `${eventURL}/api/v1/clubs/:club_id/events` },

      // Dashboard & Audit Log service (M9)
      { source: "/api/v1/clubs/:club_id/dashboard/:path*", destination: `${dashboardURL}/api/v1/clubs/:club_id/dashboard/:path*` },
      { source: "/api/v1/clubs/:club_id/audit-logs", destination: `${dashboardURL}/api/v1/clubs/:club_id/audit-logs` },
    ];
  },
};

export default nextConfig;
