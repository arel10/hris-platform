-- Fase 3: Leave Management & Approval Engine
-- Tabel: leave_types, leave_balances, leave_requests, leave_balance_ledger, approval_steps, approval_delegations

CREATE TABLE leave_types (
    id                     UUID         PRIMARY KEY DEFAULT gen_random_uuid(),
    code                   VARCHAR(30)  NOT NULL UNIQUE,
    name                   VARCHAR(100) NOT NULL,
    description            TEXT         NOT NULL DEFAULT '',
    default_annual_quota   NUMERIC(5,2) NOT NULL DEFAULT 0 CHECK (default_annual_quota >= 0),
    deducts_annual_balance BOOLEAN      NOT NULL DEFAULT FALSE,
    is_paid                BOOLEAN      NOT NULL DEFAULT TRUE,
    requires_attachment    BOOLEAN      NOT NULL DEFAULT FALSE,
    attachment_after_days  SMALLINT     NOT NULL DEFAULT 0 CHECK (attachment_after_days >= 0),
    allow_half_day         BOOLEAN      NOT NULL DEFAULT FALSE,
    count_calendar_days    BOOLEAN      NOT NULL DEFAULT FALSE,
    min_tenure_months      SMALLINT     NOT NULL DEFAULT 0 CHECK (min_tenure_months >= 0),
    prorata_enabled        BOOLEAN      NOT NULL DEFAULT FALSE,
    attendance_status      VARCHAR(20)  NOT NULL DEFAULT 'LEAVE' CHECK (attendance_status IN ('LEAVE', 'SICK', 'PERMIT')),
    is_active              BOOLEAN      NOT NULL DEFAULT TRUE,
    created_at             TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at             TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

-- Seed jenis cuti standar PT Swasta Indonesia (UU No. 13/2003 Pasal 93 & PP No. 35/2021)
INSERT INTO leave_types (
    code, name, description, default_annual_quota, deducts_annual_balance, is_paid,
    requires_attachment, attachment_after_days, allow_half_day, count_calendar_days,
    min_tenure_months, prorata_enabled, attendance_status, is_active
) VALUES
    ('ANNUAL', 'Cuti Tahunan', 'Hak cuti tahunan 12 hari kerja per tahun (hangus akhir tahun / no carry-over).', 12.00, TRUE, TRUE, FALSE, 0, TRUE, FALSE, 12, FALSE, 'LEAVE', TRUE),
    ('SICK', 'Cuti Sakit', 'Cuti sakit dengan surat keterangan dokter bila lebih dari 1 hari.', 0.00, FALSE, TRUE, TRUE, 1, TRUE, FALSE, 0, FALSE, 'SICK', TRUE),
    ('MATERNITY', 'Cuti Melahirkan', 'Cuti melahirkan 3 bulan kalender (90 hari) bagi karyawati.', 90.00, FALSE, TRUE, TRUE, 0, FALSE, TRUE, 0, FALSE, 'LEAVE', TRUE),
    ('MARRIAGE', 'Cuti Menikah', 'Cuti khusus berbayar karyawan menikah (3 hari kerja — Pasal 93 UU 13/2003).', 3.00, FALSE, TRUE, FALSE, 0, FALSE, FALSE, 0, FALSE, 'PERMIT', TRUE),
    ('CHILD_EVENT', 'Menikahkan / Khitan / Baptis Anak', 'Cuti khusus berbayar menikahkan, mengkhitankan, atau membaptiskan anak (2 hari).', 2.00, FALSE, TRUE, FALSE, 0, FALSE, FALSE, 0, FALSE, 'PERMIT', TRUE),
    ('PATERNITY', 'Istri Melahirkan / Keguguran', 'Cuti khusus berbayar istri melahirkan atau mengalami keguguran (2 hari).', 2.00, FALSE, TRUE, FALSE, 0, FALSE, FALSE, 0, FALSE, 'PERMIT', TRUE),
    ('BEREAVEMENT_CORE', 'Keluarga Inti Meninggal', 'Cuti khusus berbayar pasangan, orang tua, mertua, atau anak meninggal dunia (2 hari).', 2.00, FALSE, TRUE, FALSE, 0, FALSE, FALSE, 0, FALSE, 'PERMIT', TRUE),
    ('BEREAVEMENT_HOUSEHOLD', 'Anggota Serumah Meninggal', 'Cuti khusus berbayar anggota keluarga dalam satu rumah meninggal dunia (1 hari).', 1.00, FALSE, TRUE, FALSE, 0, FALSE, FALSE, 0, FALSE, 'PERMIT', TRUE),
    ('UNPAID', 'Izin Tidak Dibayar (Unpaid Leave)', 'Izin di luar kuota cuti tanpa pemotongan cuti tahunan (memotong gaji prorata di payroll).', 0.00, FALSE, FALSE, FALSE, 0, TRUE, FALSE, 0, FALSE, 'PERMIT', TRUE);

CREATE TABLE leave_balances (
    id            UUID         PRIMARY KEY DEFAULT gen_random_uuid(),
    employee_id   UUID         NOT NULL REFERENCES employees(id) ON DELETE RESTRICT,
    leave_type_id UUID         NOT NULL REFERENCES leave_types(id) ON DELETE RESTRICT,
    year          SMALLINT     NOT NULL CHECK (year >= 2000 AND year <= 2100),
    entitled_days NUMERIC(5,2) NOT NULL DEFAULT 0 CHECK (entitled_days >= 0),
    used_days     NUMERIC(5,2) NOT NULL DEFAULT 0 CHECK (used_days >= 0),
    pending_days  NUMERIC(5,2) NOT NULL DEFAULT 0 CHECK (pending_days >= 0),
    expired_days  NUMERIC(5,2) NOT NULL DEFAULT 0 CHECK (expired_days >= 0),
    updated_at    TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_leave_balance_emp_type_year UNIQUE (employee_id, leave_type_id, year)
);

CREATE INDEX idx_leave_balances_year_emp ON leave_balances (year DESC, employee_id);

CREATE TABLE leave_requests (
    id                  UUID         PRIMARY KEY DEFAULT gen_random_uuid(),
    employee_id         UUID         NOT NULL REFERENCES employees(id) ON DELETE RESTRICT,
    leave_type_id       UUID         NOT NULL REFERENCES leave_types(id) ON DELETE RESTRICT,
    start_date          DATE         NOT NULL,
    end_date            DATE         NOT NULL,
    day_portion         VARCHAR(15)  NOT NULL DEFAULT 'FULL' CHECK (day_portion IN ('FULL', 'HALF_AM', 'HALF_PM')),
    total_working_days  NUMERIC(5,2) NOT NULL CHECK (total_working_days > 0),
    reason              TEXT         NOT NULL,
    attachment_key      TEXT,
    attachment_name     VARCHAR(255) NOT NULL DEFAULT '',
    status              VARCHAR(30)  NOT NULL DEFAULT 'PENDING_MANAGER' CHECK (status IN ('PENDING_MANAGER', 'PENDING_HR', 'APPROVED', 'REJECTED', 'CANCEL_REQUESTED', 'CANCELLED')),
    parent_request_id   UUID         REFERENCES leave_requests(id) ON DELETE SET NULL,
    cancellation_reason TEXT         NOT NULL DEFAULT '',
    created_at          TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_leave_req_dates CHECK (end_date >= start_date),
    CONSTRAINT chk_leave_req_half_day CHECK (day_portion = 'FULL' OR start_date = end_date)
);

CREATE INDEX idx_leave_req_emp_dates ON leave_requests (employee_id, start_date DESC, end_date DESC);
CREATE INDEX idx_leave_req_status    ON leave_requests (status, created_at DESC, id DESC);
CREATE INDEX idx_leave_req_dates     ON leave_requests (start_date, end_date) WHERE status IN ('APPROVED', 'PENDING_MANAGER', 'PENDING_HR', 'CANCEL_REQUESTED');

CREATE TABLE leave_balance_ledger (
    id               UUID         PRIMARY KEY DEFAULT gen_random_uuid(),
    leave_balance_id UUID         NOT NULL REFERENCES leave_balances(id) ON DELETE RESTRICT,
    leave_request_id UUID         REFERENCES leave_requests(id) ON DELETE SET NULL,
    holiday_id       UUID         REFERENCES holidays(id) ON DELETE SET NULL,
    entry_type       VARCHAR(30)  NOT NULL CHECK (entry_type IN ('ACCRUAL', 'DEDUCTION', 'REFUND', 'JOINT_LEAVE', 'EXPIRED', 'MANUAL_ADJUSTMENT')),
    delta_days       NUMERIC(5,2) NOT NULL,
    notes            TEXT         NOT NULL DEFAULT '',
    created_by       UUID         REFERENCES users(id) ON DELETE SET NULL,
    created_at       TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_ledger_balance_created ON leave_balance_ledger (leave_balance_id, created_at DESC, id DESC);
CREATE UNIQUE INDEX uq_ledger_joint_leave
    ON leave_balance_ledger (leave_balance_id, holiday_id)
    WHERE entry_type = 'JOINT_LEAVE' AND holiday_id IS NOT NULL;

CREATE TABLE approval_steps (
    id                   UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    request_type         VARCHAR(30) NOT NULL CHECK (request_type IN ('LEAVE', 'LEAVE_CANCEL', 'ATTENDANCE_CORRECTION', 'OVERTIME', 'PAYROLL')),
    request_id           UUID        NOT NULL,
    step_order           SMALLINT    NOT NULL CHECK (step_order >= 1),
    approver_role        VARCHAR(30) NOT NULL CHECK (approver_role IN ('MANAGER', 'HR', 'FINANCE', 'DIRECTOR')),
    assigned_approver_id UUID        REFERENCES users(id) ON DELETE SET NULL,
    original_approver_id UUID        REFERENCES users(id) ON DELETE SET NULL,
    acted_by_user_id     UUID        REFERENCES users(id) ON DELETE SET NULL,
    is_delegated         BOOLEAN     NOT NULL DEFAULT FALSE,
    is_escalated         BOOLEAN     NOT NULL DEFAULT FALSE,
    decision             VARCHAR(20) NOT NULL DEFAULT 'PENDING' CHECK (decision IN ('PENDING', 'APPROVED', 'REJECTED', 'SKIPPED')),
    notes                TEXT        NOT NULL DEFAULT '',
    sla_due_at           TIMESTAMPTZ,
    acted_at             TIMESTAMPTZ,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_approval_step_req_order UNIQUE (request_type, request_id, step_order)
);

CREATE INDEX idx_approval_steps_req      ON approval_steps (request_type, request_id, step_order);
CREATE INDEX idx_approval_steps_assignee ON approval_steps (assigned_approver_id, decision) WHERE decision = 'PENDING';
CREATE INDEX idx_approval_steps_sla      ON approval_steps (sla_due_at) WHERE decision = 'PENDING' AND sla_due_at IS NOT NULL;

CREATE TABLE approval_delegations (
    id                    UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    delegator_employee_id UUID        NOT NULL REFERENCES employees(id) ON DELETE RESTRICT,
    delegatee_employee_id UUID        NOT NULL REFERENCES employees(id) ON DELETE RESTRICT,
    start_date            DATE        NOT NULL,
    end_date              DATE        NOT NULL,
    reason                TEXT        NOT NULL DEFAULT '',
    is_active             BOOLEAN     NOT NULL DEFAULT TRUE,
    created_by            UUID        REFERENCES users(id) ON DELETE SET NULL,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at            TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_delegation_not_self CHECK (delegator_employee_id <> delegatee_employee_id),
    CONSTRAINT chk_delegation_dates CHECK (end_date >= start_date)
);

CREATE INDEX idx_delegations_delegator ON approval_delegations (delegator_employee_id, is_active, start_date, end_date);
CREATE INDEX idx_delegations_delegatee ON approval_delegations (delegatee_employee_id, is_active, start_date, end_date);
