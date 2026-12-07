import type { components, paths } from "./schema";

export type { components, paths };

type Schemas = components["schemas"];

export type RoleCode = Schemas["RoleCode"];
export type ErrorDetail = Schemas["ErrorDetail"];
export type ErrorEnvelope = Schemas["ErrorEnvelope"];
export type RoleBinding = Schemas["RoleBinding"];
export type AccountView = Schemas["AccountView"];
export type AuthResult = Schemas["AuthResult"];
export type MeView = Schemas["MeView"];
export type PaginationMeta = Schemas["PaginationMeta"];

export type MemberStatus = Schemas["MemberStatus"];
export type MemberView = Schemas["MemberView"];
export type MemberListPage = Schemas["MemberListPage"];
export type CohortView = Schemas["CohortView"];
export type StatusHistoryView = Schemas["StatusHistoryView"];

export type DataSourceView = Schemas["DataSourceView"];
export type SyncRunView = Schemas["SyncRunView"];
export type SyncRunItemView = Schemas["SyncRunItemView"];
export type ConflictResolutionStatus = Schemas["ConflictResolutionStatus"];
export type SyncConflictView = Schemas["SyncConflictView"];
export type SyncRunDetailView = Schemas["SyncRunDetailView"];

export type ClubView = Schemas["ClubView"];
export type DepartmentView = Schemas["DepartmentView"];
export type PositionView = Schemas["PositionView"];
export type MemberOrganizationHistoryView = Schemas["MemberOrganizationHistoryView"];

export type EventCategoryView = Schemas["EventCategoryView"];
export type EventView = Schemas["EventView"];
export type EventListPage = Schemas["EventListPage"];
export type EventParticipantView = Schemas["EventParticipantView"];

export type AttendanceSessionView = Schemas["AttendanceSessionView"];
export type AttendanceRecordView = Schemas["AttendanceRecordView"];
export type SessionAttendanceView = Schemas["SessionAttendanceView"];

export type DashboardOverviewResponse = Schemas["DashboardOverviewResponse"];
export type AuditLogEntry = Schemas["AuditLogEntry"];
export type AuditLogPage = Schemas["AuditLogPage"];
