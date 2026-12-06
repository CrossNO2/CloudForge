CREATE TABLE event_categories (
    id UUID PRIMARY KEY,
    club_id UUID NOT NULL,
    code VARCHAR(50) NOT NULL,
    name VARCHAR(100) NOT NULL,
    CONSTRAINT uq_event_categories_club_code UNIQUE (club_id, code),
    CONSTRAINT uq_event_categories_id_club UNIQUE (id, club_id)
);

CREATE TABLE events (
    id UUID PRIMARY KEY,
    club_id UUID NOT NULL,
    department_id UUID,
    category_id UUID,
    title VARCHAR(200) NOT NULL,
    description TEXT,
    location VARCHAR(255),
    starts_at TIMESTAMPTZ NOT NULL,
    ends_at TIMESTAMPTZ NOT NULL,
    capacity INT NOT NULL,
    registered_count INT NOT NULL DEFAULT 0,
    status VARCHAR(20) NOT NULL DEFAULT 'DRAFT',
    created_by_account_id UUID NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT fk_events_category_club
        FOREIGN KEY (category_id, club_id) REFERENCES event_categories(id, club_id) ON DELETE RESTRICT,
    CONSTRAINT chk_events_capacity CHECK (capacity > 0),
    CONSTRAINT chk_events_registered_count CHECK (registered_count >= 0 AND registered_count <= capacity),
    CONSTRAINT chk_events_dates CHECK (ends_at > starts_at),
    CONSTRAINT chk_events_status CHECK (status IN ('DRAFT', 'PUBLISHED', 'CANCELLED', 'COMPLETED'))
);

CREATE INDEX idx_events_club_status_starts ON events (club_id, status, starts_at DESC);
CREATE INDEX idx_events_club_department ON events (club_id, department_id);

CREATE TABLE event_participants (
    id UUID PRIMARY KEY,
    club_id UUID NOT NULL,
    event_id UUID NOT NULL REFERENCES events(id) ON DELETE RESTRICT,
    member_id UUID NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'REGISTERED',
    added_by_account_id UUID NOT NULL,
    registered_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    cancelled_at TIMESTAMPTZ,
    CONSTRAINT chk_event_participants_status CHECK (status IN ('REGISTERED', 'CANCELLED'))
);

CREATE UNIQUE INDEX uq_event_participants_active
    ON event_participants (event_id, member_id)
    WHERE status = 'REGISTERED';

CREATE INDEX idx_event_participants_club_event_status
    ON event_participants (club_id, event_id, status);

CREATE TABLE event_status_history (
    id UUID PRIMARY KEY,
    club_id UUID NOT NULL,
    event_id UUID NOT NULL REFERENCES events(id) ON DELETE RESTRICT,
    from_status VARCHAR(20),
    to_status VARCHAR(20) NOT NULL,
    changed_by_account_id UUID NOT NULL,
    reason TEXT,
    changed_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_event_status_history_club_event
    ON event_status_history (club_id, event_id, changed_at DESC);

CREATE TABLE idempotency_keys (
    id UUID PRIMARY KEY,
    club_id UUID NOT NULL,
    scope VARCHAR(100) NOT NULL,
    idempotency_key VARCHAR(128) NOT NULL,
    request_hash CHAR(64) NOT NULL,
    response_status INT NOT NULL,
    response_body JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at TIMESTAMPTZ NOT NULL,
    CONSTRAINT uq_idempotency_keys_club_scope_key UNIQUE (club_id, scope, idempotency_key)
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
