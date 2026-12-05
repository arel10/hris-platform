-- Indeks tambahan untuk performa query auth, daftar user, dan filter audit log.
CREATE INDEX IF NOT EXISTS idx_refresh_tokens_active_user
    ON refresh_tokens (user_id) WHERE revoked_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_refresh_tokens_expires
    ON refresh_tokens (expires_at);
CREATE INDEX IF NOT EXISTS idx_users_created
    ON users (created_at DESC);
CREATE INDEX IF NOT EXISTS idx_audit_action_created
    ON audit_logs (action, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_audit_high_severity
    ON audit_logs (created_at DESC) WHERE severity = 'HIGH';
