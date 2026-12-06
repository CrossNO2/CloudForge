ALTER TABLE accounts
    ADD COLUMN failed_login_attempts INT NOT NULL DEFAULT 0,
    ADD COLUMN locked_until TIMESTAMPTZ;

ALTER TABLE accounts
    ADD CONSTRAINT chk_accounts_failed_attempts_nonneg CHECK (failed_login_attempts >= 0);

ALTER TABLE roles
    ADD COLUMN is_login_allowed BOOLEAN NOT NULL DEFAULT TRUE;

UPDATE roles
SET is_login_allowed = FALSE
WHERE code IN ('MEMBER', 'APPLICANT');

CREATE TABLE account_sessions (
    id UUID PRIMARY KEY,
    account_id UUID NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    token_family_id UUID NOT NULL,
    user_agent TEXT NOT NULL DEFAULT '',
    ip_address TEXT NOT NULL DEFAULT '',
    revoked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_seen_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_account_sessions_family UNIQUE (token_family_id)
);

CREATE INDEX idx_account_sessions_account_revoked ON account_sessions (account_id, revoked_at);

CREATE TABLE audit_logs (
    id UUID PRIMARY KEY,
    club_id UUID,
    actor_account_id UUID REFERENCES accounts(id) ON DELETE SET NULL,
    action VARCHAR(100) NOT NULL,
    entity_type VARCHAR(50) NOT NULL,
    entity_id UUID,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_audit_logs_club_created ON audit_logs (club_id, created_at DESC);
CREATE INDEX idx_audit_logs_entity_created ON audit_logs (entity_type, entity_id, created_at DESC);
CREATE INDEX idx_audit_logs_actor_created ON audit_logs (actor_account_id, created_at DESC);
