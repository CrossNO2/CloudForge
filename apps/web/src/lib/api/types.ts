export type RoleCode = "SUPER_ADMIN" | "CLUB_ADMIN" | "BOARD_MEMBER" | "DEPARTMENT_LEADER";

export interface ErrorDetail {
  field: string;
  reason: string;
}

export interface ErrorEnvelope {
  error: {
    code: string;
    message: string;
    request_id: string;
    details?: ErrorDetail[];
  };
}

export interface RoleBinding {
  assignment_id?: string;
  role_code: RoleCode;
  club_id?: string | null;
  department_id?: string | null;
}

export interface AccountView {
  id: string;
  email: string;
  full_name: string;
  status: string;
  created_at: string;
}

export interface AuthResult {
  access_token: string;
  refresh_token: string;
  token_type: string;
  expires_in: number;
  account: AccountView;
  roles: RoleBinding[];
}

export interface MeView {
  account: AccountView;
  roles: RoleBinding[];
}

export interface PaginationMeta {
  page: number;
  page_size: number;
  total_items: number;
  total_pages: number;
}

export type MemberStatus = "ACTIVE" | "SUSPENDED" | "ON_LEAVE" | "ALUMNI" | "INACTIVE" | "REJOINED";

export interface MemberView {
  id: string;
  club_id: string;
  account_id?: string;
  member_code: string;
  full_name: string;
  date_of_birth?: string;
  email?: string;
  phone?: string;
  gender?: string;
  hometown?: string;
  university_cohort_id?: string;
  club_cohort_id?: string;
  current_department_id?: string;
  status: MemberStatus;
  joined_at?: string;
  missing_from_source: boolean;
  created_at: string;
  updated_at: string;
}

export interface MemberListPage {
  data: MemberView[];
  pagination: PaginationMeta;
}

export interface CohortView {
  id: string;
  club_id: string;
  code: string;
  label: string;
  created_at: string;
}

export interface StatusHistoryView {
  id: string;
  club_id: string;
  member_id: string;
  from_status?: string;
  to_status: string;
  reason: string;
  changed_by_account_id: string;
  changed_at: string;
}

export interface DataSourceView {
  id: string;
  club_id: string;
  source_type: "CSV" | "EXCEL" | "GOOGLE_SHEETS";
  source_name: string;
  external_resource_id?: string;
  status: string;
  field_mappings?: Array<{ id: string; source_column: string; target_field: string }>;
  created_at: string;
}

export interface SyncRunView {
  id: string;
  club_id: string;
  data_source_id: string;
  triggered_by_account_id: string;
  idempotency_key?: string;
  status: "PENDING" | "PROCESSING" | "COMPLETED" | "COMPLETED_WITH_ERRORS" | "FAILED" | "CANCELLED";
  total_read: number;
  created_count: number;
  updated_count: number;
  unchanged_count: number;
  error_count: number;
  conflict_count: number;
  missing_from_source_count?: number;
  started_at: string;
  finished_at?: string;
}

export interface SyncRunItemView {
  id: string;
  row_number: number;
  member_id?: string;
  classification: "NEW" | "UPDATED" | "UNCHANGED" | "DUPLICATE" | "CONFLICT" | "INVALID" | "ARCHIVED";
  raw_payload: Record<string, unknown>;
  error_message?: string;
}

export type ConflictResolutionStatus = "OPEN" | "KEEP_CLUBHUB" | "USE_SOURCE" | "IGNORED";

export interface SyncConflictView {
  id: string;
  sync_run_id: string;
  member_id: string;
  field_name: string;
  clubhub_value?: string;
  source_value?: string;
  resolution_status: ConflictResolutionStatus;
  resolved_by_account_id?: string;
  resolved_at?: string;
}

export interface SyncRunDetailView {
  sync_run: SyncRunView;
  import_record?: { id: string; file_name: string; checksum_sha256: string; created_at: string };
  items?: SyncRunItemView[];
  conflicts?: SyncConflictView[];
  missing_member_ids?: string[];
  replayed?: boolean;
}

export interface ClubView {
  id: string;
  code: string;
  name: string;
  description?: string;
  status: string;
  created_at: string;
}

export interface DepartmentView {
  id: string;
  club_id: string;
  code: string;
  name: string;
  description?: string;
  status: string;
  created_at: string;
}

export interface PositionView {
  id: string;
  club_id: string;
  code: string;
  name: string;
  scope: "CLUB" | "DEPARTMENT";
  created_at: string;
}

export interface MemberOrganizationHistoryView {
  club_id: string;
  member_id: string;
  current_department?: { id: string; department_id: string; start_date: string; note?: string };
  department_assignments: Array<{
    id: string;
    department_id: string;
    start_date: string;
    end_date?: string;
    note?: string;
  }>;
  position_appointments: Array<{
    id: string;
    position_id: string;
    scope: "CLUB" | "DEPARTMENT";
    department_id?: string;
    start_date: string;
    end_date?: string;
    note?: string;
  }>;
}

export interface EventCategoryView {
  id: string;
  club_id: string;
  code: string;
  name: string;
}

export interface EventView {
  id: string;
  club_id: string;
  department_id?: string;
  category_id?: string;
  title: string;
  description?: string;
  location?: string;
  starts_at: string;
  ends_at: string;
  capacity: number;
  registered_count: number;
  status: "DRAFT" | "PUBLISHED" | "CANCELLED" | "COMPLETED";
  created_by_account_id: string;
  created_at: string;
}

export interface EventListPage {
  data: EventView[];
  pagination: PaginationMeta;
}

export interface EventParticipantView {
  id: string;
  club_id: string;
  event_id: string;
  member_id: string;
  status: "REGISTERED" | "CANCELLED";
  registered_at: string;
  cancelled_at?: string;
  replayed?: boolean;
}

export interface AttendanceSessionView {
  id: string;
  club_id: string;
  event_id: string;
  name: string;
  session_type: "MORNING" | "AFTERNOON" | "WORKSHOP" | "OUTDOOR" | "GENERAL";
  starts_at: string;
  ends_at: string;
  status: "SCHEDULED" | "OPEN" | "CLOSED";
  created_at: string;
}

export interface AttendanceRecordView {
  id: string;
  club_id: string;
  session_id: string;
  event_id: string;
  member_id: string;
  status: "PRESENT" | "ABSENT" | "EXCUSED";
  recorded_at: string;
  updated_at?: string;
  note?: string;
}

export interface SessionAttendanceView {
  session: AttendanceSessionView;
  records: AttendanceRecordView[];
  change_history: Array<{
    id: string;
    attendance_record_id: string;
    from_status?: string;
    to_status: string;
    reason: string;
    changed_by_account_id: string;
    changed_at: string;
  }>;
}

export interface DashboardOverviewResponse {
  club_id: string;
  scoped_department_id?: string;
  generated_at: string;
  members: {
    total: number;
    active: number;
    inactive: number;
    alumni: number;
    on_leave: number;
    suspended: number;
    rejoined: number;
    missing_from_source: number;
  };
  department_breakdown: Array<{ department_id?: string; department_name: string; member_count: number }>;
  university_cohorts: Array<{ code: string; label: string; member_count: number }>;
  club_cohorts: Array<{ code: string; label: string; member_count: number }>;
  organization: { active_departments: number; positions_count: number };
  events: {
    total: number;
    draft: number;
    published: number;
    completed: number;
    cancelled: number;
    registered_participations: number;
  };
  attendance: {
    total_sessions: number;
    present_count: number;
    absent_count: number;
    excused_count: number;
    attendance_rate: number;
  };
}

export interface AuditLogEntry {
  id: string;
  service_source: string;
  club_id?: string;
  actor_account_id?: string;
  action: string;
  entity_type: string;
  entity_id?: string;
  metadata: Record<string, unknown>;
  created_at: string;
}

export interface AuditLogPage {
  data: AuditLogEntry[];
  pagination: PaginationMeta;
}
