CREATE TABLE data_sources (
    id UUID PRIMARY KEY,
    club_id UUID NOT NULL,
    source_type VARCHAR(30) NOT NULL,
    source_name VARCHAR(150) NOT NULL,
    external_resource_id VARCHAR(255),
    status VARCHAR(20) NOT NULL DEFAULT 'ACTIVE',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_data_sources_type CHECK (source_type IN ('EXCEL', 'CSV', 'GOOGLE_SHEETS')),
    CONSTRAINT chk_data_sources_status CHECK (status IN ('ACTIVE', 'ARCHIVED'))
);

CREATE INDEX idx_data_sources_club_status ON data_sources (club_id, status);

CREATE TABLE field_mappings (
    id UUID PRIMARY KEY,
    club_id UUID NOT NULL,
    data_source_id UUID NOT NULL REFERENCES data_sources(id) ON DELETE CASCADE,
    source_column VARCHAR(150) NOT NULL,
    target_field VARCHAR(100) NOT NULL,
    CONSTRAINT uq_field_mappings_source_column UNIQUE (data_source_id, source_column)
);

CREATE TABLE sync_runs (
    id UUID PRIMARY KEY,
    club_id UUID NOT NULL,
    data_source_id UUID NOT NULL REFERENCES data_sources(id) ON DELETE RESTRICT,
    triggered_by_account_id UUID NOT NULL,
    idempotency_key VARCHAR(128),
    status VARCHAR(30) NOT NULL,
    total_read INT NOT NULL DEFAULT 0,
    created_count INT NOT NULL DEFAULT 0,
    updated_count INT NOT NULL DEFAULT 0,
    unchanged_count INT NOT NULL DEFAULT 0,
    error_count INT NOT NULL DEFAULT 0,
    conflict_count INT NOT NULL DEFAULT 0,
    started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    finished_at TIMESTAMPTZ,
    CONSTRAINT chk_sync_runs_status CHECK (status IN ('PENDING', 'PROCESSING', 'COMPLETED', 'COMPLETED_WITH_ERRORS', 'FAILED', 'CANCELLED'))
);

CREATE UNIQUE INDEX uq_sync_runs_club_idempotency
    ON sync_runs (club_id, idempotency_key)
    WHERE idempotency_key IS NOT NULL;

CREATE INDEX idx_sync_runs_club_started ON sync_runs (club_id, started_at DESC);

CREATE TABLE sync_run_items (
    id UUID PRIMARY KEY,
    sync_run_id UUID NOT NULL REFERENCES sync_runs(id) ON DELETE CASCADE,
    row_number INT NOT NULL,
    member_id UUID REFERENCES members(id) ON DELETE SET NULL,
    classification VARCHAR(20) NOT NULL,
    raw_payload JSONB NOT NULL DEFAULT '{}'::jsonb,
    error_message TEXT,
    CONSTRAINT chk_sync_run_items_class CHECK (classification IN ('NEW', 'UPDATED', 'UNCHANGED', 'DUPLICATE', 'CONFLICT', 'INVALID', 'ARCHIVED'))
);

CREATE INDEX idx_sync_run_items_run_row ON sync_run_items (sync_run_id, row_number);

CREATE TABLE external_record_links (
    id UUID PRIMARY KEY,
    club_id UUID NOT NULL,
    data_source_id UUID NOT NULL REFERENCES data_sources(id) ON DELETE CASCADE,
    external_row_key VARCHAR(255) NOT NULL,
    member_id UUID NOT NULL REFERENCES members(id) ON DELETE RESTRICT,
    last_seen_run_id UUID REFERENCES sync_runs(id) ON DELETE SET NULL,
    missing_from_source BOOLEAN NOT NULL DEFAULT FALSE,
    CONSTRAINT uq_external_record_links_source_key UNIQUE (data_source_id, external_row_key)
);

CREATE INDEX idx_external_record_links_member ON external_record_links (club_id, member_id);

CREATE TABLE sync_conflicts (
    id UUID PRIMARY KEY,
    club_id UUID NOT NULL,
    sync_run_id UUID NOT NULL REFERENCES sync_runs(id) ON DELETE CASCADE,
    member_id UUID NOT NULL REFERENCES members(id) ON DELETE RESTRICT,
    field_name VARCHAR(100) NOT NULL,
    clubhub_value TEXT,
    source_value TEXT,
    resolution_status VARCHAR(20) NOT NULL DEFAULT 'OPEN',
    resolved_by_account_id UUID,
    resolved_at TIMESTAMPTZ,
    CONSTRAINT chk_sync_conflicts_resolution CHECK (resolution_status IN ('OPEN', 'KEEP_CLUBHUB', 'USE_SOURCE', 'IGNORED'))
);

CREATE INDEX idx_sync_conflicts_run_status ON sync_conflicts (sync_run_id, resolution_status);

CREATE TABLE member_import_records (
    id UUID PRIMARY KEY,
    club_id UUID NOT NULL,
    sync_run_id UUID NOT NULL REFERENCES sync_runs(id) ON DELETE CASCADE,
    file_name VARCHAR(255) NOT NULL,
    checksum_sha256 CHAR(64) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_member_import_records_club_created ON member_import_records (club_id, created_at DESC);
