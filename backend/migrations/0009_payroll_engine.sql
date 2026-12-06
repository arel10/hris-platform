-- Fase 4: Payroll Engine (Immutable Ledger), Komponen & Struktur Gaji, Slip Gaji, & Rapel/Adjustment.

CREATE TABLE payroll_components (
    id               UUID          PRIMARY KEY DEFAULT gen_random_uuid(),
    code             VARCHAR(40)   NOT NULL UNIQUE,
    name             VARCHAR(120)  NOT NULL,
    category         VARCHAR(30)   NOT NULL
        CHECK (category IN ('EARNING', 'DEDUCTION', 'COMPANY_CONTRIBUTION')),
    calculation_type VARCHAR(30)   NOT NULL
        CHECK (calculation_type IN (
            'FIXED', 'PERCENTAGE_BASE', 'PERCENTAGE_GROSS',
            'ATTENDANCE_BASED', 'OVERTIME_PP35', 'PRORATA',
            'STATUTORY_BPJS', 'STATUTORY_PPH21'
        )),
    is_fixed_wage    BOOLEAN       NOT NULL DEFAULT false,
    is_taxable       BOOLEAN       NOT NULL DEFAULT true,
    -- Untuk tipe persentase/BPJS, nilai disimpan dalam persen (mis. 1.0000 = 1%, 3.7000 = 3.7%).
    default_value    NUMERIC(15,4) NOT NULL DEFAULT 0 CHECK (default_value >= 0),
    cap_amount       NUMERIC(15,2) CHECK (cap_amount IS NULL OR cap_amount > 0),
    is_system        BOOLEAN       NOT NULL DEFAULT false,
    sort_order       SMALLINT      NOT NULL DEFAULT 100,
    is_active        BOOLEAN       NOT NULL DEFAULT true,
    created_at       TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ   NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_payroll_components_active ON payroll_components (is_active, sort_order, code);

-- Seed master komponen standar PT Swasta Indonesia (UU Ketenagakerjaan, PP 35/2021, BPJS, PP 58/2023 TER).
INSERT INTO payroll_components
    (code, name, category, calculation_type, is_fixed_wage, is_taxable, default_value, cap_amount, is_system, sort_order)
VALUES
    ('BASIC_SALARY',     'Gaji Pokok',                     'EARNING',              'FIXED',            true,  true,  0,       NULL,         true,  10),
    ('ALLOW_POSITION',   'Tunjangan Jabatan',              'EARNING',              'FIXED',            true,  true,  0,       NULL,         false, 20),
    ('ALLOW_MEAL',       'Tunjangan Makan',                'EARNING',              'ATTENDANCE_BASED', false, true,  0,       NULL,         false, 30),
    ('ALLOW_TRANSPORT',  'Tunjangan Transportasi',         'EARNING',              'ATTENDANCE_BASED', false, true,  0,       NULL,         false, 40),
    ('OVERTIME_PP35',    'Upah Lembur (PP 35/2021)',       'EARNING',              'OVERTIME_PP35',    false, true,  0,       NULL,         true,  50),
    ('UNPAID_LEAVE_DED', 'Potongan Unpaid Leave & Alpa',   'DEDUCTION',            'PRORATA',          false, true,  0,       NULL,         true,  110),
    ('BPJS_KES_EMP',     'BPJS Kesehatan (Karyawan 1%)',   'DEDUCTION',            'STATUTORY_BPJS',   false, false, 1.0000,  12000000.00,  true,  120),
    ('BPJS_JHT_EMP',     'BPJS TK - JHT (Karyawan 2%)',    'DEDUCTION',            'STATUTORY_BPJS',   false, false, 2.0000,  NULL,         true,  130),
    ('BPJS_JP_EMP',      'BPJS TK - JP (Karyawan 1%)',     'DEDUCTION',            'STATUTORY_BPJS',   false, false, 1.0000,  10547400.00,  true,  140),
    ('PPH21',            'PPh 21 (TER PP 58/2023)',        'DEDUCTION',            'STATUTORY_PPH21',  false, false, 0,       NULL,         true,  150),
    ('BPJS_KES_COMP',    'BPJS Kesehatan (Perusahaan 4%)', 'COMPANY_CONTRIBUTION', 'STATUTORY_BPJS',   false, true,  4.0000,  12000000.00,  true,  210),
    ('BPJS_JHT_COMP',    'BPJS TK - JHT (Perusahaan 3.7%)','COMPANY_CONTRIBUTION', 'STATUTORY_BPJS',   false, false, 3.7000,  NULL,         true,  220),
    ('BPJS_JP_COMP',     'BPJS TK - JP (Perusahaan 2%)',   'COMPANY_CONTRIBUTION', 'STATUTORY_BPJS',   false, false, 2.0000,  10547400.00,  true,  230),
    ('BPJS_JKK_COMP',    'BPJS TK - JKK (Perusahaan 0.24%)','COMPANY_CONTRIBUTION','STATUTORY_BPJS',   false, true,  0.2400,  NULL,         true,  240),
    ('BPJS_JKM_COMP',    'BPJS TK - JKM (Perusahaan 0.30%)','COMPANY_CONTRIBUTION','STATUTORY_BPJS',   false, true,  0.3000,  NULL,         true,  250)
ON CONFLICT (code) DO NOTHING;

CREATE TABLE employee_salary_components (
    id                   UUID          PRIMARY KEY DEFAULT gen_random_uuid(),
    employee_id          UUID          NOT NULL REFERENCES employees(id),
    component_id         UUID          NOT NULL REFERENCES payroll_components(id),
    amount_or_rate       NUMERIC(15,4) NOT NULL CHECK (amount_or_rate >= 0),
    effective_start_date DATE          NOT NULL,
    effective_end_date   DATE,
    notes                TEXT          NOT NULL DEFAULT '',
    created_by           UUID          REFERENCES users(id),
    created_at           TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    CONSTRAINT emp_sal_valid_dates CHECK (effective_end_date IS NULL OR effective_end_date >= effective_start_date)
);

CREATE UNIQUE INDEX uq_emp_salary_comp_current
    ON employee_salary_components (employee_id, component_id)
    WHERE effective_end_date IS NULL;
CREATE INDEX idx_emp_salary_comp_emp_dates
    ON employee_salary_components (employee_id, effective_start_date DESC);

CREATE TABLE payroll_periods (
    id                    UUID          PRIMARY KEY DEFAULT gen_random_uuid(),
    period_code           VARCHAR(20)   NOT NULL UNIQUE,
    name                  VARCHAR(100)  NOT NULL,
    attendance_start_date DATE          NOT NULL,
    attendance_end_date   DATE          NOT NULL,
    payment_date          DATE          NOT NULL,
    status                VARCHAR(20)   NOT NULL DEFAULT 'DRAFT'
        CHECK (status IN ('DRAFT', 'CALCULATING', 'CALCULATED', 'VERIFIED', 'APPROVED', 'LOCKED')),
    calculation_error     TEXT          NOT NULL DEFAULT '',
    total_employees       INTEGER       NOT NULL DEFAULT 0,
    total_gross           NUMERIC(15,2) NOT NULL DEFAULT 0,
    total_deductions      NUMERIC(15,2) NOT NULL DEFAULT 0,
    total_net             NUMERIC(15,2) NOT NULL DEFAULT 0,
    total_company_cost    NUMERIC(15,2) NOT NULL DEFAULT 0,
    notes                 TEXT          NOT NULL DEFAULT '',
    created_by            UUID          REFERENCES users(id),
    verified_by           UUID          REFERENCES users(id),
    verified_at           TIMESTAMPTZ,
    approved_by           UUID          REFERENCES users(id),
    approved_at           TIMESTAMPTZ,
    locked_by             UUID          REFERENCES users(id),
    locked_at             TIMESTAMPTZ,
    created_at            TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    updated_at            TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    CONSTRAINT payroll_periods_valid_dates CHECK (attendance_end_date >= attendance_start_date)
);

CREATE INDEX idx_payroll_periods_code_desc ON payroll_periods (period_code DESC);
CREATE INDEX idx_payroll_periods_status ON payroll_periods (status, period_code DESC);

CREATE TABLE payroll_records (
    id                          UUID          PRIMARY KEY DEFAULT gen_random_uuid(),
    payroll_period_id           UUID          NOT NULL REFERENCES payroll_periods(id) ON DELETE CASCADE,
    employee_id                 UUID          NOT NULL REFERENCES employees(id),
    employee_snapshot           JSONB         NOT NULL DEFAULT '{}'::jsonb,
    working_days                INTEGER       NOT NULL DEFAULT 0,
    present_days                INTEGER       NOT NULL DEFAULT 0,
    paid_leave_days             NUMERIC(5,2)  NOT NULL DEFAULT 0,
    unpaid_leave_days           NUMERIC(5,2)  NOT NULL DEFAULT 0,
    absent_days                 INTEGER       NOT NULL DEFAULT 0,
    late_minutes                INTEGER       NOT NULL DEFAULT 0,
    overtime_multiplier_hours   NUMERIC(6,2)  NOT NULL DEFAULT 0,
    prorata_factor              NUMERIC(6,4)  NOT NULL DEFAULT 1.0000,
    gross_earnings              NUMERIC(15,2) NOT NULL DEFAULT 0,
    taxable_gross               NUMERIC(15,2) NOT NULL DEFAULT 0,
    total_deductions            NUMERIC(15,2) NOT NULL DEFAULT 0,
    total_company_contributions NUMERIC(15,2) NOT NULL DEFAULT 0,
    pph21_amount                NUMERIC(15,2) NOT NULL DEFAULT 0,
    tax_allowance               NUMERIC(15,2) NOT NULL DEFAULT 0,
    tax_method                  VARCHAR(20)   NOT NULL DEFAULT 'GROSS'
        CHECK (tax_method IN ('GROSS', 'GROSS_UP', 'NET')),
    net_take_home_pay           NUMERIC(15,2) NOT NULL DEFAULT 0,
    is_locked                   BOOLEAN       NOT NULL DEFAULT false,
    created_at                  TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    updated_at                  TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_payroll_records_period_emp UNIQUE (payroll_period_id, employee_id)
);

CREATE INDEX idx_payroll_records_period ON payroll_records (payroll_period_id);
CREATE INDEX idx_payroll_records_emp ON payroll_records (employee_id, created_at DESC);

CREATE TABLE payroll_record_items (
    id                UUID          PRIMARY KEY DEFAULT gen_random_uuid(),
    payroll_record_id UUID          NOT NULL REFERENCES payroll_records(id) ON DELETE CASCADE,
    component_id      UUID          REFERENCES payroll_components(id),
    component_code    VARCHAR(40)   NOT NULL,
    component_name    VARCHAR(120)  NOT NULL,
    category          VARCHAR(30)   NOT NULL
        CHECK (category IN ('EARNING', 'DEDUCTION', 'COMPANY_CONTRIBUTION', 'ADJUSTMENT')),
    amount            NUMERIC(15,2) NOT NULL,
    formula_note      TEXT          NOT NULL DEFAULT '',
    sort_order        SMALLINT      NOT NULL DEFAULT 0
);

CREATE INDEX idx_payroll_record_items_rec ON payroll_record_items (payroll_record_id, sort_order);

CREATE TABLE payslips (
    id                UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    payroll_record_id UUID        NOT NULL UNIQUE REFERENCES payroll_records(id),
    payroll_period_id UUID        NOT NULL REFERENCES payroll_periods(id),
    employee_id       UUID        NOT NULL REFERENCES employees(id),
    payslip_number    VARCHAR(60) NOT NULL UNIQUE,
    pdf_storage_key   TEXT        NOT NULL DEFAULT '',
    checksum_sha256   VARCHAR(64) NOT NULL DEFAULT '',
    published_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_payslips_emp ON payslips (employee_id, published_at DESC);
CREATE INDEX idx_payslips_period ON payslips (payroll_period_id);

CREATE TABLE payroll_adjustments (
    id                  UUID          PRIMARY KEY DEFAULT gen_random_uuid(),
    employee_id         UUID          NOT NULL REFERENCES employees(id),
    reference_period_id UUID          REFERENCES payroll_periods(id),
    applied_period_id   UUID          REFERENCES payroll_periods(id),
    adjustment_type     VARCHAR(20)   NOT NULL CHECK (adjustment_type IN ('ADDITION', 'DEDUCTION')),
    is_taxable          BOOLEAN       NOT NULL DEFAULT true,
    amount              NUMERIC(15,2) NOT NULL CHECK (amount > 0),
    reason              TEXT          NOT NULL,
    status              VARCHAR(20)   NOT NULL DEFAULT 'PENDING'
        CHECK (status IN ('PENDING', 'APPLIED', 'CANCELLED')),
    created_by          UUID          REFERENCES users(id),
    approved_by         UUID          REFERENCES users(id),
    created_at          TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ   NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_payroll_adjustments_status ON payroll_adjustments (status, applied_period_id);
CREATE INDEX idx_payroll_adjustments_emp ON payroll_adjustments (employee_id, created_at DESC);

-- ============================================================================
-- Proteksi Immutability Payroll di Level Database (ERD §3.1 — Defense in Depth)
-- ============================================================================

CREATE OR REPLACE FUNCTION prevent_locked_payroll_period_mutation()
RETURNS TRIGGER AS $$
BEGIN
    IF OLD.status = 'LOCKED' THEN
        RAISE EXCEPTION 'payroll_periods yang sudah dikunci (LOCKED) bersifat immutable'
            USING ERRCODE = '55000';
    END IF;
    IF TG_OP = 'DELETE' THEN
        RETURN OLD;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_payroll_periods_immutable
    BEFORE UPDATE OR DELETE ON payroll_periods
    FOR EACH ROW EXECUTE FUNCTION prevent_locked_payroll_period_mutation();

CREATE OR REPLACE FUNCTION prevent_locked_payroll_record_mutation()
RETURNS TRIGGER AS $$
BEGIN
    IF OLD.is_locked THEN
        RAISE EXCEPTION 'payroll_records yang sudah dikunci bersifat immutable'
            USING ERRCODE = '55000';
    END IF;
    IF TG_OP = 'DELETE' THEN
        RETURN OLD;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_payroll_records_immutable
    BEFORE UPDATE OR DELETE ON payroll_records
    FOR EACH ROW EXECUTE FUNCTION prevent_locked_payroll_record_mutation();

CREATE OR REPLACE FUNCTION prevent_locked_payroll_item_mutation()
RETURNS TRIGGER AS $$
DECLARE
    locked_old BOOLEAN := false;
    locked_new BOOLEAN := false;
BEGIN
    IF TG_OP IN ('UPDATE', 'DELETE') THEN
        SELECT is_locked INTO locked_old FROM payroll_records WHERE id = OLD.payroll_record_id;
        IF COALESCE(locked_old, false) THEN
            RAISE EXCEPTION 'payroll_record_items pada periode terkunci bersifat immutable'
                USING ERRCODE = '55000';
        END IF;
    END IF;
    IF TG_OP IN ('INSERT', 'UPDATE') THEN
        SELECT is_locked INTO locked_new FROM payroll_records WHERE id = NEW.payroll_record_id;
        IF COALESCE(locked_new, false) THEN
            RAISE EXCEPTION 'payroll_record_items pada periode terkunci bersifat immutable'
                USING ERRCODE = '55000';
        END IF;
    END IF;
    IF TG_OP = 'DELETE' THEN
        RETURN OLD;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_payroll_record_items_immutable
    BEFORE INSERT OR UPDATE OR DELETE ON payroll_record_items
    FOR EACH ROW EXECUTE FUNCTION prevent_locked_payroll_item_mutation();
