CREATE TABLE attendance_sessions (
    id UUID PRIMARY KEY,
    club_id UUID NOT NULL,
    event_id UUID NOT NULL,
    name VARCHAR(150) NOT NULL,
    session_type VARCHAR(30) NOT NULL,
    starts_at TIMESTAMPTZ NOT NULL,
    ends_at TIMESTAMPTZ NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'SCHEDULED',
    created_by_account_id UUID NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_attendance_sessions_id_club_event UNIQUE (id, club_id, event_id),
    CONSTRAINT chk_attendance_sessions_type CHECK (session_type IN ('MORNING', 'AFTERNOON', 'WORKSHOP', 'OUTDOOR', 'GENERAL')),
    CONSTRAINT chk_attendance_sessions_status CHECK (status IN ('SCHEDULED', 'OPEN', 'CLOSED')),
    CONSTRAINT chk_attendance_sessions_dates CHECK (ends_at > starts_at)
);

CREATE INDEX idx_attendance_sessions_club_event_starts ON attendance_sessions (club_id, event_id, starts_at ASC);

CREATE TABLE attendance_records (
    id UUID PRIMARY KEY,
    club_id UUID NOT NULL,
    session_id UUID NOT NULL,
    event_id UUID NOT NULL,
    member_id UUID NOT NULL,
    status VARCHAR(20) NOT NULL,
    recorded_by_account_id UUID NOT NULL,
    recorded_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_by_account_id UUID,
    updated_at TIMESTAMPTZ,
    note TEXT,
    CONSTRAINT fk_attendance_records_session_club_event
        FOREIGN KEY (session_id, club_id, event_id) REFERENCES attendance_sessions(id, club_id, event_id) ON DELETE RESTRICT,
    CONSTRAINT uq_attendance_records_session_member UNIQUE (session_id, member_id),
    CONSTRAINT chk_attendance_records_status CHECK (status IN ('PRESENT', 'ABSENT', 'EXCUSED'))
);

CREATE INDEX idx_attendance_records_club_event_member ON attendance_records (club_id, event_id, member_id);

CREATE TABLE attendance_change_history (
    id UUID PRIMARY KEY,
    club_id UUID NOT NULL,
    attendance_record_id UUID NOT NULL REFERENCES attendance_records(id) ON DELETE RESTRICT,
    from_status VARCHAR(20),
    to_status VARCHAR(20) NOT NULL,
    reason TEXT NOT NULL,
    changed_by_account_id UUID NOT NULL,
    changed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_attendance_change_to_status CHECK (to_status IN ('PRESENT', 'ABSENT', 'EXCUSED'))
);

CREATE INDEX idx_attendance_change_history_club_record ON attendance_change_history (club_id, attendance_record_id, changed_at DESC);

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
