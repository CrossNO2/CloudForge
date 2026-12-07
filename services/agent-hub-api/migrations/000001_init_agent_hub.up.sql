-- Isolated Agent Hub control-plane & workflow runtime schema (agent_hub_db)
-- Zero foreign-key or cross-DB coupling to ClubHub databases.

CREATE TABLE IF NOT EXISTS workflows (
    id UUID PRIMARY KEY,
    title TEXT NOT NULL,
    task_description TEXT NOT NULL,
    mode TEXT NOT NULL CHECK (mode IN ('multi_agent', 'single_agent')),
    state TEXT NOT NULL,
    selected_skills JSONB NOT NULL DEFAULT '[]'::jsonb,
    file_ownership JSONB NOT NULL DEFAULT '{}'::jsonb,
    budget_usd NUMERIC(10, 6) NOT NULL,
    spent_usd NUMERIC(10, 6) NOT NULL DEFAULT 0,
    step_count INTEGER NOT NULL DEFAULT 0,
    revision_count INTEGER NOT NULL DEFAULT 0,
    last_error TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS workflow_checkpoints (
    id UUID PRIMARY KEY,
    workflow_id UUID NOT NULL REFERENCES workflows(id) ON DELETE CASCADE,
    idempotency_key TEXT NOT NULL UNIQUE,
    from_state TEXT,
    to_state TEXT NOT NULL,
    step_name TEXT NOT NULL,
    payload JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_workflow_checkpoints_wf_created
    ON workflow_checkpoints (workflow_id, created_at ASC);

CREATE TABLE IF NOT EXISTS artifacts (
    id UUID PRIMARY KEY,
    workflow_id UUID NOT NULL REFERENCES workflows(id) ON DELETE CASCADE,
    artifact_type TEXT NOT NULL,
    title TEXT NOT NULL,
    sha256 TEXT NOT NULL,
    byte_size INTEGER NOT NULL,
    summary TEXT NOT NULL,
    storage_path TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_artifacts_wf_created
    ON artifacts (workflow_id, created_at ASC);

CREATE TABLE IF NOT EXISTS agent_executions (
    execution_id UUID PRIMARY KEY,
    workflow_id UUID NOT NULL REFERENCES workflows(id) ON DELETE CASCADE,
    step_id TEXT NOT NULL,
    agent_id TEXT NOT NULL,
    agent_version TEXT NOT NULL,
    task_description TEXT NOT NULL,
    input_context_refs JSONB NOT NULL DEFAULT '[]'::jsonb,
    selected_skills JSONB NOT NULL DEFAULT '[]'::jsonb,
    allowed_tools JSONB NOT NULL DEFAULT '[]'::jsonb,
    model_config JSONB NOT NULL DEFAULT '{}'::jsonb,
    status TEXT NOT NULL,
    output_artifact_refs JSONB NOT NULL DEFAULT '[]'::jsonb,
    token_usage JSONB NOT NULL DEFAULT '{}'::jsonb,
    estimated_cost_usd NUMERIC(10, 6) NOT NULL DEFAULT 0,
    duration_ms INTEGER NOT NULL DEFAULT 0,
    error_info JSONB,
    approval_id UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_agent_executions_wf_created
    ON agent_executions (workflow_id, created_at ASC);

CREATE TABLE IF NOT EXISTS approval_requests (
    id UUID PRIMARY KEY,
    workflow_id UUID NOT NULL REFERENCES workflows(id) ON DELETE CASCADE,
    gate TEXT NOT NULL CHECK (gate IN ('PLAN_APPROVAL', 'FINAL_ACCEPTANCE')),
    status TEXT NOT NULL CHECK (status IN ('PENDING', 'APPROVED', 'REJECTED', 'REVISION_REQUESTED')),
    requested_by_agent TEXT NOT NULL,
    artifact_id UUID REFERENCES artifacts(id) ON DELETE SET NULL,
    summary TEXT NOT NULL,
    decided_by TEXT,
    decision_comment TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    decided_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_approval_requests_wf_status
    ON approval_requests (workflow_id, status);

CREATE TABLE IF NOT EXISTS approval_audit_logs (
    id UUID PRIMARY KEY,
    approval_id UUID NOT NULL REFERENCES approval_requests(id) ON DELETE CASCADE,
    workflow_id UUID NOT NULL REFERENCES workflows(id) ON DELETE CASCADE,
    gate TEXT NOT NULL,
    decision TEXT NOT NULL,
    actor TEXT NOT NULL,
    comment TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS tool_audit_logs (
    id UUID PRIMARY KEY,
    workflow_id UUID,
    execution_id UUID,
    agent_id TEXT NOT NULL,
    tool_name TEXT NOT NULL,
    status TEXT NOT NULL,
    latency_ms NUMERIC(10, 2) NOT NULL DEFAULT 0,
    sanitized_args JSONB NOT NULL DEFAULT '{}'::jsonb,
    error_message TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_tool_audit_logs_wf_created
    ON tool_audit_logs (workflow_id, created_at ASC);
