export type WorkflowState =
  | "RECEIVED"
  | "ANALYZING"
  | "PLANNING"
  | "AWAITING_PLAN_APPROVAL"
  | "DECOMPOSING"
  | "EXECUTING"
  | "TESTING"
  | "REVIEWING"
  | "AWAITING_ACCEPTANCE"
  | "COMPLETED"
  | "FAILED"
  | "CANCELLED";

export type ApprovalGate = "PLAN_APPROVAL" | "FINAL_ACCEPTANCE";

export type ApprovalStatus =
  | "PENDING"
  | "APPROVED"
  | "REJECTED"
  | "REVISION_REQUESTED";

export type ApprovalDecision = "APPROVED" | "REJECTED" | "REVISION_REQUESTED";

export interface AgentSpec {
  agent_id: string;
  name: string;
  version: string;
  role: string;
  description: string;
  model_id: string;
  skills: string[];
  allowed_tools: string[];
  status: "ACTIVE" | "DISABLED";
}

export interface SkillSummary {
  name: string;
  version: string;
  description: string;
  activation_conditions: string[];
  allowed_tags: string[];
  valid: boolean;
}

export interface McpServerSummary {
  server_id: string;
  description: string;
  transport: string;
  permission_mode: "READ_ONLY";
  tools: string[];
  status: "CONFIGURED";
}

export interface WorkflowCreateRequest {
  title: string;
  task_description: string;
  mode: "multi_agent" | "single_agent";
  budget_usd: number;
}

export interface WorkflowSummary {
  id: string;
  title: string;
  task_description: string;
  mode: "multi_agent" | "single_agent";
  state: WorkflowState;
  selected_skills: string[];
  file_ownership: Record<string, string[]>;
  budget_usd: number;
  spent_usd: number;
  step_count: number;
  revision_count: number;
  last_error?: string | null;
  created_at: string;
  updated_at: string;
}

export interface CheckpointView {
  id: string;
  workflow_id: string;
  idempotency_key: string;
  from_state?: string | null;
  to_state: string;
  step_name: string;
  payload: Record<string, unknown>;
  created_at: string;
}

export interface ExecutionContractView {
  execution_id: string;
  workflow_id: string;
  step_id: string;
  agent_id: string;
  agent_version: string;
  task_description: string;
  input_context_refs: string[];
  selected_skills: string[];
  allowed_tools: string[];
  model_config_snapshot: Record<string, unknown>;
  status: string;
  output_artifact_refs: string[];
  token_usage: Record<string, number>;
  estimated_cost_usd: number;
  duration_ms: number;
  error_info?: Record<string, unknown> | null;
  approval_id?: string | null;
  created_at: string;
}

export interface ArtifactView {
  id: string;
  workflow_id: string;
  artifact_type: string;
  title: string;
  sha256: string;
  byte_size: number;
  summary: string;
  storage_path: string;
  created_at: string;
}

export interface ApprovalRequestView {
  id: string;
  workflow_id: string;
  gate: ApprovalGate;
  status: ApprovalStatus;
  requested_by_agent: string;
  artifact_id?: string | null;
  summary: string;
  decided_by?: string | null;
  decision_comment?: string | null;
  created_at: string;
  decided_at?: string | null;
}

export interface WorkflowDetailResponse {
  workflow: WorkflowSummary;
  checkpoints: CheckpointView[];
  executions: ExecutionContractView[];
  artifacts: ArtifactView[];
  approvals: ApprovalRequestView[];
}

export interface ArtifactContentResponse {
  metadata: ArtifactView;
  content: string;
}

export interface ReadyzResponse {
  status: string;
  database: string;
  provider: string;
}
