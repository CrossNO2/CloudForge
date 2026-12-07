import type {
  AgentSpec,
  ApprovalDecision,
  ApprovalRequestView,
  ArtifactContentResponse,
  McpServerSummary,
  ReadyzResponse,
  SkillSummary,
  TelemetrySummaryResponse,
  WorkflowCreateRequest,
  WorkflowDetailResponse,
  WorkflowSummary,
  WorkflowTracesResponse,
} from "./types";

const BASE = "/api/hub";

async function hubRequest<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(`${BASE}${path}`, {
    ...init,
    cache: "no-store",
    headers: {
      "Content-Type": "application/json",
      ...(init?.headers ?? {}),
    },
  });

  if (!res.ok) {
    let detail = `Hub request failed (${res.status})`;
    try {
      const data = (await res.json()) as { detail?: string; error?: string };
      detail = data.detail || data.error || detail;
    } catch {
      // keep HTTP fallback message
    }
    throw new Error(detail);
  }

  return (await res.json()) as T;
}

export function fetchReadyz(): Promise<ReadyzResponse> {
  return hubRequest<ReadyzResponse>("/readyz");
}

export function fetchAgents(): Promise<AgentSpec[]> {
  return hubRequest<AgentSpec[]>("/api/v1/agents");
}

export function fetchSkills(): Promise<SkillSummary[]> {
  return hubRequest<SkillSummary[]>("/api/v1/skills");
}

export function fetchMcpServers(): Promise<McpServerSummary[]> {
  return hubRequest<McpServerSummary[]>("/api/v1/mcp-servers");
}

export function fetchWorkflows(): Promise<WorkflowSummary[]> {
  return hubRequest<WorkflowSummary[]>("/api/v1/workflows");
}

export function fetchWorkflowDetail(workflowId: string): Promise<WorkflowDetailResponse> {
  return hubRequest<WorkflowDetailResponse>(`/api/v1/workflows/${encodeURIComponent(workflowId)}`);
}

export function createWorkflow(payload: WorkflowCreateRequest): Promise<WorkflowSummary> {
  return hubRequest<WorkflowSummary>("/api/v1/workflows", {
    method: "POST",
    body: JSON.stringify(payload),
  });
}

export function startWorkflow(workflowId: string): Promise<WorkflowDetailResponse> {
  return hubRequest<WorkflowDetailResponse>(`/api/v1/workflows/${encodeURIComponent(workflowId)}/start`, {
    method: "POST",
  });
}

export function resumeWorkflow(workflowId: string): Promise<WorkflowDetailResponse> {
  return hubRequest<WorkflowDetailResponse>(`/api/v1/workflows/${encodeURIComponent(workflowId)}/resume`, {
    method: "POST",
  });
}

export function cancelWorkflow(workflowId: string): Promise<WorkflowDetailResponse> {
  return hubRequest<WorkflowDetailResponse>(`/api/v1/workflows/${encodeURIComponent(workflowId)}/cancel`, {
    method: "POST",
  });
}

export function fetchApprovals(params?: { workflowId?: string; status?: string }): Promise<ApprovalRequestView[]> {
  const qs = new URLSearchParams();
  if (params?.workflowId) qs.set("workflow_id", params.workflowId);
  if (params?.status && params.status !== "ALL") qs.set("status", params.status);
  const suffix = qs.toString() ? `?${qs.toString()}` : "";
  return hubRequest<ApprovalRequestView[]>(`/api/v1/approvals${suffix}`);
}

export function decideApproval(
  approvalId: string,
  payload: { decision: ApprovalDecision; actor: string; comment: string },
): Promise<WorkflowDetailResponse> {
  return hubRequest<WorkflowDetailResponse>(`/api/v1/approvals/${encodeURIComponent(approvalId)}/decide`, {
    method: "POST",
    body: JSON.stringify(payload),
  });
}

export function fetchArtifact(artifactId: string): Promise<ArtifactContentResponse> {
  return hubRequest<ArtifactContentResponse>(`/api/v1/artifacts/${encodeURIComponent(artifactId)}`);
}

export function fetchTelemetrySummary(): Promise<TelemetrySummaryResponse> {
  return hubRequest<TelemetrySummaryResponse>("/api/v1/telemetry/summary");
}

export function fetchWorkflowTraces(workflowId: string): Promise<WorkflowTracesResponse> {
  return hubRequest<WorkflowTracesResponse>(`/api/v1/workflows/${encodeURIComponent(workflowId)}/traces`);
}
