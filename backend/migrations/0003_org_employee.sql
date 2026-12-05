-- Fase 1: master organisasi, karyawan, riwayat pekerjaan, rekening & pajak, dokumen.
CREATE SEQUENCE employee_code_seq START 1;

CREATE TABLE departments (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code                 VARCHAR(30)  NOT NULL UNIQUE,
    name                 VARCHAR(150) NOT NULL,
    parent_department_id UUID REFERENCES departments(id),
    is_active            BOOLEAN      NOT NULL DEFAULT true,
    created_at           TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at           TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT departments_not_self_parent CHECK (parent_department_id IS DISTINCT FROM id)
);

CREATE TABLE positions (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code        VARCHAR(30)  NOT NULL UNIQUE,
    title       VARCHAR(150) NOT NULL,
    grade_level VARCHAR(30)  NOT NULL DEFAULT '',
    is_active   BOOLEAN      NOT NULL DEFAULT true,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE TABLE office_locations (
    id                     UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code                   VARCHAR(30)  NOT NULL UNIQUE,
    name                   VARCHAR(150) NOT NULL,
    address                TEXT         NOT NULL DEFAULT '',
    latitude               NUMERIC(10,7) NOT NULL CHECK (latitude BETWEEN -90 AND 90),
    longitude              NUMERIC(10,7) NOT NULL CHECK (longitude BETWEEN -180 AND 180),
    geofence_radius_meters INTEGER      NOT NULL DEFAULT 100 CHECK (geofence_radius_meters BETWEEN 10 AND 5000),
    timezone               VARCHAR(50)  NOT NULL DEFAULT 'Asia/Jakarta',
    is_active              BOOLEAN      NOT NULL DEFAULT true,
    created_at             TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at             TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE TABLE employees (
    id                      UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id                 UUID         NOT NULL UNIQUE REFERENCES users(id),
    employee_code           VARCHAR(30)  NOT NULL UNIQUE,
    full_name               VARCHAR(150) NOT NULL,
    national_id_enc         BYTEA,
    national_id_hash        VARCHAR(64),
    personal_email          VARCHAR(255),
    phone_number            VARCHAR(30)  NOT NULL DEFAULT '',
    birth_date              DATE,
    gender                  VARCHAR(20)  CHECK (gender IN ('MALE','FEMALE')),
    marital_status          VARCHAR(20)  CHECK (marital_status IN ('SINGLE','MARRIED','DIVORCED','WIDOWED')),
    address                 TEXT         NOT NULL DEFAULT '',
    emergency_contact_name  VARCHAR(150) NOT NULL DEFAULT '',
    emergency_contact_phone VARCHAR(30)  NOT NULL DEFAULT '',
    join_date               DATE         NOT NULL,
    resign_date             DATE,
    employment_status       VARCHAR(30)  NOT NULL
        CHECK (employment_status IN ('PROBATION','ACTIVE','ON_LEAVE','RESIGNED','TERMINATED','RETIRED')),
    created_at              TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at              TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX idx_employees_national_id_hash ON employees (national_id_hash) WHERE national_id_hash IS NOT NULL;
CREATE INDEX idx_employees_status ON employees (employment_status);
CREATE INDEX idx_employees_name ON employees (lower(full_name));

CREATE TABLE employee_employments (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    employee_id          UUID         NOT NULL REFERENCES employees(id),
    department_id        UUID         NOT NULL REFERENCES departments(id),
    position_id          UUID         NOT NULL REFERENCES positions(id),
    office_location_id   UUID         NOT NULL REFERENCES office_locations(id),
    manager_id           UUID         REFERENCES employees(id),
    employment_type      VARCHAR(20)  NOT NULL CHECK (employment_type IN ('PERMANENT','PKWT')),
    effective_start_date DATE         NOT NULL,
    effective_end_date   DATE,
    is_current           BOOLEAN      NOT NULL DEFAULT true,
    change_reason        VARCHAR(100) NOT NULL DEFAULT 'ONBOARDING'
        CHECK (change_reason IN ('ONBOARDING','PROMOTION','TRANSFER','CONTRACT_RENEWAL','OFFBOARDING')),
    created_at           TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT employments_not_own_manager CHECK (manager_id IS DISTINCT FROM employee_id)
);
CREATE UNIQUE INDEX idx_emp_employments_current ON employee_employments (employee_id) WHERE is_current;
CREATE INDEX idx_emp_employments_manager ON employee_employments (manager_id) WHERE is_current;
CREATE INDEX idx_emp_employments_department ON employee_employments (department_id) WHERE is_current;
CREATE INDEX idx_emp_employments_history ON employee_employments (employee_id, effective_start_date DESC);

CREATE TABLE employee_bank_accounts (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    employee_id          UUID         NOT NULL UNIQUE REFERENCES employees(id),
    bank_name            VARCHAR(100) NOT NULL,
    bank_code            VARCHAR(20)  NOT NULL DEFAULT '',
    account_number_enc   BYTEA        NOT NULL,
    account_number_last4 VARCHAR(4)   NOT NULL,
    account_holder_name  VARCHAR(150) NOT NULL,
    updated_at           TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE TABLE employee_tax_profiles (
    id                          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    employee_id                 UUID        NOT NULL UNIQUE REFERENCES employees(id),
    npwp_enc                    BYTEA,
    ptkp_status                 VARCHAR(10) NOT NULL DEFAULT 'TK/0',
    tax_method                  VARCHAR(20) NOT NULL DEFAULT 'GROSS' CHECK (tax_method IN ('GROSS','GROSS_UP','NET')),
    bpjs_kesehatan_no_enc       BYTEA,
    bpjs_ketenagakerjaan_no_enc BYTEA,
    updated_at                  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE employee_documents (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    employee_id     UUID         NOT NULL REFERENCES employees(id),
    document_type   VARCHAR(50)  NOT NULL CHECK (document_type IN ('KTP','NPWP','CONTRACT','DIPLOMA','MEDICAL_CERT','OTHER')),
    file_name       VARCHAR(255) NOT NULL,
    storage_key     TEXT         NOT NULL,
    mime_type       VARCHAR(100) NOT NULL,
    file_size_bytes BIGINT       NOT NULL,
    expires_at      DATE,
    uploaded_by     UUID         REFERENCES users(id),
    deleted_at      TIMESTAMPTZ,
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_employee_documents_employee ON employee_documents (employee_id) WHERE deleted_at IS NULL;
