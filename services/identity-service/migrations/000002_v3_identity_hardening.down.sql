DROP TABLE IF EXISTS audit_logs;
DROP TABLE IF EXISTS account_sessions;

ALTER TABLE roles
    DROP COLUMN IF EXISTS is_login_allowed;

ALTER TABLE accounts
    DROP CONSTRAINT IF EXISTS chk_accounts_failed_attempts_nonneg;

ALTER TABLE accounts
    DROP COLUMN IF EXISTS locked_until,
    DROP COLUMN IF EXISTS failed_login_attempts;
