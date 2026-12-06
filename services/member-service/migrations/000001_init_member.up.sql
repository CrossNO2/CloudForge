CREATE TABLE university_cohorts (
    id UUID PRIMARY KEY,
    club_id UUID NOT NULL,
    code VARCHAR(32) NOT NULL,
    label VARCHAR(100) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_university_cohorts_club_code UNIQUE (club_id, code)
);

CREATE TABLE club_cohorts (
    id UUID PRIMARY KEY,
    club_id UUID NOT NULL,
    code VARCHAR(32) NOT NULL,
    label VARCHAR(100) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_club_cohorts_club_code UNIQUE (club_id, code)
);

CREATE TABLE members (
    id UUID PRIMARY KEY,
    club_id UUID NOT NULL,
    account_id UUID,
    member_code VARCHAR(50) NOT NULL,
    full_name VARCHAR(150) NOT NULL,
    date_of_birth DATE,
    email VARCHAR(255),
    phone VARCHAR(30),
    gender VARCHAR(20),
    hometown VARCHAR(150),
    university_cohort_id UUID REFERENCES university_cohorts(id) ON DELETE RESTRICT,
    club_cohort_id UUID REFERENCES club_cohorts(id) ON DELETE RESTRICT,
    current_department_id UUID,
    status VARCHAR(20) NOT NULL DEFAULT 'ACTIVE',
    joined_at DATE,
    missing_from_source BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_members_club_code UNIQUE (club_id, member_code),
    CONSTRAINT chk_members_status CHECK (status IN ('ACTIVE', 'SUSPENDED', 'ON_LEAVE', 'ALUMNI', 'INACTIVE', 'REJOINED'))
);

CREATE UNIQUE INDEX uq_members_club_account
    ON members (club_id, account_id)
    WHERE account_id IS NOT NULL;

CREATE INDEX idx_members_club_status_created ON members (club_id, status, created_at DESC);
CREATE INDEX idx_members_club_department ON members (club_id, current_department_id);

CREATE TABLE member_status_history (
    id UUID PRIMARY KEY,
    club_id UUID NOT NULL,
    member_id UUID NOT NULL REFERENCES members(id) ON DELETE RESTRICT,
    from_status VARCHAR(20),
    to_status VARCHAR(20) NOT NULL,
    reason TEXT NOT NULL DEFAULT '',
    changed_by_account_id UUID NOT NULL,
    changed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_member_status_history_to CHECK (to_status IN ('ACTIVE', 'SUSPENDED', 'ON_LEAVE', 'ALUMNI', 'INACTIVE', 'REJOINED'))
);

CREATE INDEX idx_member_status_history_lookup ON member_status_history (club_id, member_id, changed_at DESC);

CREATE TABLE member_external_identifiers (
    id UUID PRIMARY KEY,
    club_id UUID NOT NULL,
    member_id UUID NOT NULL REFERENCES members(id) ON DELETE RESTRICT,
    source_type VARCHAR(30) NOT NULL,
    external_id VARCHAR(255) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_member_ext_id UNIQUE (club_id, source_type, external_id)
);

CREATE TABLE audit_logs (
    id UUID PRIMARY KEY,
    club_id UUID,
    actor_account_id UUID,
    action VARCHAR(100) NOT NULL,
    entity_type VARCHAR(50) NOT NULL,
    entity_id UUID,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_audit_logs_club_created ON audit_logs (club_id, created_at DESC);
CREATE INDEX idx_audit_logs_entity_created ON audit_logs (entity_type, entity_id, created_at DESC);
CREATE INDEX idx_audit_logs_actor_created ON audit_logs (actor_account_id, created_at DESC);
