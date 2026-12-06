CREATE TABLE clubs (
    id UUID PRIMARY KEY,
    code VARCHAR(50) NOT NULL,
    name VARCHAR(150) NOT NULL,
    description TEXT,
    status VARCHAR(20) NOT NULL DEFAULT 'ACTIVE',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_clubs_code UNIQUE (code),
    CONSTRAINT chk_clubs_status CHECK (status IN ('ACTIVE', 'ARCHIVED'))
);

CREATE TABLE departments (
    id UUID PRIMARY KEY,
    club_id UUID NOT NULL REFERENCES clubs(id) ON DELETE RESTRICT,
    code VARCHAR(50) NOT NULL,
    name VARCHAR(150) NOT NULL,
    description TEXT,
    status VARCHAR(20) NOT NULL DEFAULT 'ACTIVE',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_departments_club_code UNIQUE (club_id, code),
    CONSTRAINT uq_departments_id_club UNIQUE (id, club_id),
    CONSTRAINT chk_departments_status CHECK (status IN ('ACTIVE', 'ARCHIVED'))
);

CREATE TABLE positions (
    id UUID PRIMARY KEY,
    club_id UUID NOT NULL REFERENCES clubs(id) ON DELETE RESTRICT,
    code VARCHAR(50) NOT NULL,
    name VARCHAR(150) NOT NULL,
    scope VARCHAR(20) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_positions_club_code UNIQUE (club_id, code),
    CONSTRAINT uq_positions_id_club_scope UNIQUE (id, club_id, scope),
    CONSTRAINT chk_positions_scope CHECK (scope IN ('CLUB', 'DEPARTMENT'))
);

CREATE TABLE member_department_assignments (
    id UUID PRIMARY KEY,
    club_id UUID NOT NULL REFERENCES clubs(id) ON DELETE RESTRICT,
    member_id UUID NOT NULL,
    department_id UUID NOT NULL,
    start_date TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    end_date TIMESTAMPTZ,
    assigned_by_account_id UUID NOT NULL,
    note TEXT,
    CONSTRAINT fk_dept_assignments_dept_club
        FOREIGN KEY (department_id, club_id) REFERENCES departments(id, club_id) ON DELETE RESTRICT,
    CONSTRAINT chk_dept_assignments_dates CHECK (end_date IS NULL OR end_date >= start_date)
);

CREATE UNIQUE INDEX uq_member_active_department
    ON member_department_assignments (club_id, member_id)
    WHERE end_date IS NULL;

CREATE INDEX idx_dept_assignments_club_member
    ON member_department_assignments (club_id, member_id, start_date DESC);

CREATE INDEX idx_dept_assignments_active_dept
    ON member_department_assignments (club_id, department_id)
    WHERE end_date IS NULL;

CREATE TABLE member_position_appointments (
    id UUID PRIMARY KEY,
    club_id UUID NOT NULL REFERENCES clubs(id) ON DELETE RESTRICT,
    member_id UUID NOT NULL,
    position_id UUID NOT NULL,
    scope VARCHAR(20) NOT NULL,
    department_id UUID,
    start_date TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    end_date TIMESTAMPTZ,
    appointed_by_account_id UUID NOT NULL,
    note TEXT,
    CONSTRAINT fk_pos_appointments_pos_club_scope
        FOREIGN KEY (position_id, club_id, scope) REFERENCES positions(id, club_id, scope) ON DELETE RESTRICT,
    CONSTRAINT fk_pos_appointments_dept_club
        FOREIGN KEY (department_id, club_id) REFERENCES departments(id, club_id) ON DELETE RESTRICT,
    CONSTRAINT chk_pos_appointments_scope CHECK (
        (scope = 'CLUB' AND department_id IS NULL) OR
        (scope = 'DEPARTMENT' AND department_id IS NOT NULL)
    ),
    CONSTRAINT chk_pos_appointments_dates CHECK (end_date IS NULL OR end_date >= start_date)
);

CREATE INDEX idx_pos_appointments_club_member
    ON member_position_appointments (club_id, member_id, start_date DESC);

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
