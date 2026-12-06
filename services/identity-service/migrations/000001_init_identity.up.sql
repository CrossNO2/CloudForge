CREATE TABLE accounts (
    id UUID PRIMARY KEY,
    email VARCHAR(255) NOT NULL,
    password_hash TEXT NOT NULL,
    full_name VARCHAR(150) NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'ACTIVE',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_accounts_status CHECK (status IN ('ACTIVE', 'LOCKED', 'DISABLED'))
);

CREATE UNIQUE INDEX uq_accounts_email_lower ON accounts (LOWER(email));

CREATE TABLE refresh_tokens (
    id UUID PRIMARY KEY,
    account_id UUID NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    token_family_id UUID NOT NULL,
    token_hash CHAR(64) NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ,
    replaced_by_id UUID REFERENCES refresh_tokens(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_refresh_tokens_token_hash UNIQUE (token_hash)
);

CREATE INDEX idx_refresh_tokens_account_revoked ON refresh_tokens (account_id, revoked_at);
CREATE INDEX idx_refresh_tokens_family ON refresh_tokens (token_family_id);

CREATE TABLE roles (
    id UUID PRIMARY KEY,
    code VARCHAR(50) NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    CONSTRAINT uq_roles_code UNIQUE (code)
);

CREATE TABLE permissions (
    id UUID PRIMARY KEY,
    code VARCHAR(100) NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    CONSTRAINT uq_permissions_code UNIQUE (code)
);

CREATE TABLE role_permissions (
    role_id UUID NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
    permission_id UUID NOT NULL REFERENCES permissions(id) ON DELETE CASCADE,
    PRIMARY KEY (role_id, permission_id)
);

CREATE TABLE account_club_roles (
    id UUID PRIMARY KEY,
    account_id UUID NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    role_id UUID NOT NULL REFERENCES roles(id) ON DELETE RESTRICT,
    club_id UUID,
    department_id UUID,
    granted_by UUID REFERENCES accounts(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    revoked_at TIMESTAMPTZ
);

CREATE UNIQUE INDEX uq_account_club_roles_active
    ON account_club_roles (
        account_id,
        role_id,
        COALESCE(club_id, '00000000-0000-0000-0000-000000000000'::uuid),
        COALESCE(department_id, '00000000-0000-0000-0000-000000000000'::uuid)
    )
    WHERE revoked_at IS NULL;

CREATE INDEX idx_account_club_roles_account_club ON account_club_roles (account_id, club_id);

INSERT INTO roles (id, code, description) VALUES
    (gen_random_uuid(), 'SUPER_ADMIN', 'Platform-wide administrator'),
    (gen_random_uuid(), 'CLUB_ADMIN', 'Full administrator within an assigned club'),
    (gen_random_uuid(), 'BOARD_MEMBER', 'Club executive board member'),
    (gen_random_uuid(), 'DEPARTMENT_LEADER', 'Leader scoped to an assigned club department'),
    (gen_random_uuid(), 'MEMBER', 'Standard verified club member'),
    (gen_random_uuid(), 'APPLICANT', 'Registered user applying or browsing public info')
ON CONFLICT (code) DO NOTHING;
