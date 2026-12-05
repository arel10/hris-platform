-- Hardening keamanan & performa (audit): token_version, disabled_reason, CHECK constraints, & indeks pencarian/audit.

ALTER TABLE users
    ADD COLUMN IF NOT EXISTS token_version INTEGER NOT NULL DEFAULT 1,
    ADD COLUMN IF NOT EXISTS disabled_reason VARCHAR(30) NOT NULL DEFAULT '';

ALTER TABLE employees
    ADD CONSTRAINT employees_resign_after_join CHECK (resign_date IS NULL OR resign_date >= join_date);

ALTER TABLE employee_employments
    ADD CONSTRAINT employments_end_after_start CHECK (effective_end_date IS NULL OR effective_end_date >= effective_start_date);

ALTER TABLE employee_documents
    ADD CONSTRAINT documents_size_positive CHECK (file_size_bytes > 0);

-- Ganti indeks yang tidak dapat digunakan oleh ILIKE '%...%' / ORDER BY & indeks duplikat.
DROP INDEX IF EXISTS idx_employees_name;
DROP INDEX IF EXISTS idx_refresh_tokens_user;
DROP INDEX IF EXISTS idx_refresh_tokens_family;

CREATE INDEX idx_refresh_tokens_active_family ON refresh_tokens (family_id) WHERE revoked_at IS NULL;
CREATE INDEX idx_employees_name_id ON employees (full_name, id);
CREATE INDEX idx_departments_parent ON departments (parent_department_id) WHERE parent_department_id IS NOT NULL;
CREATE INDEX idx_emp_employments_type ON employee_employments (employment_type) WHERE is_current;
CREATE INDEX idx_emp_documents_emp_created ON employee_documents (employee_id, created_at DESC) WHERE deleted_at IS NULL;

-- Indeks audit log untuk filter entity_id, entity_type + sort stabil (created_at DESC, id DESC).
CREATE INDEX idx_audit_entity_id ON audit_logs (entity_id, created_at DESC) WHERE entity_id IS NOT NULL;
CREATE INDEX idx_audit_entity_type_created ON audit_logs (entity_type, created_at DESC, id DESC);
CREATE INDEX idx_audit_created_id ON audit_logs (created_at DESC, id DESC);

-- Ekstensi trigram untuk mempercepat pencarian substring ILIKE '%...%'.
CREATE EXTENSION IF NOT EXISTS pg_trgm;
CREATE INDEX idx_employees_full_name_trgm ON employees USING gin (full_name gin_trgm_ops);
CREATE INDEX idx_employees_code_trgm ON employees USING gin (employee_code gin_trgm_ops);
CREATE INDEX idx_users_email_trgm ON users USING gin (email gin_trgm_ops);
CREATE INDEX idx_departments_name_trgm ON departments USING gin (name gin_trgm_ops);
CREATE INDEX idx_positions_title_trgm ON positions USING gin (title gin_trgm_ops);
CREATE INDEX idx_offices_name_trgm ON office_locations USING gin (name gin_trgm_ops);
