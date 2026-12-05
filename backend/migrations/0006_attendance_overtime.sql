-- Fase 2: Attendance Management & Lembur (PP No. 35 Tahun 2021)
-- Tabel: work_schedules, holidays, attendance_records, attendance_corrections, overtime_requests

CREATE TABLE work_schedules (
    id                      UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    name                    VARCHAR(100) NOT NULL UNIQUE,
    work_days               SMALLINT[]  NOT NULL DEFAULT '{1,2,3,4,5}',
    start_time              TIME        NOT NULL DEFAULT '08:00:00',
    end_time                TIME        NOT NULL DEFAULT '17:00:00',
    break_minutes           INTEGER     NOT NULL DEFAULT 60 CHECK (break_minutes >= 0 AND break_minutes <= 240),
    late_tolerance_minutes  INTEGER     NOT NULL DEFAULT 15 CHECK (late_tolerance_minutes >= 0 AND late_tolerance_minutes <= 180),
    is_default              BOOLEAN     NOT NULL DEFAULT FALSE,
    is_active               BOOLEAN     NOT NULL DEFAULT TRUE,
    created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_work_schedules_time CHECK (end_time > start_time),
    CONSTRAINT chk_work_schedules_days CHECK (cardinality(work_days) >= 1 AND cardinality(work_days) <= 7)
);

CREATE UNIQUE INDEX idx_work_schedules_single_default
    ON work_schedules (is_default) WHERE is_default = TRUE;

INSERT INTO work_schedules (name, work_days, start_time, end_time, break_minutes, late_tolerance_minutes, is_default, is_active)
VALUES ('Regular Mon-Fri 08:00-17:00', '{1,2,3,4,5}', '08:00:00', '17:00:00', 60, 15, TRUE, TRUE);

CREATE TABLE holidays (
    id                   UUID         PRIMARY KEY DEFAULT gen_random_uuid(),
    holiday_date         DATE         NOT NULL UNIQUE,
    name                 VARCHAR(150) NOT NULL,
    holiday_type         VARCHAR(30)  NOT NULL CHECK (holiday_type IN ('NATIONAL', 'JOINT_LEAVE', 'COMPANY')),
    deducts_annual_leave BOOLEAN      NOT NULL DEFAULT FALSE,
    created_at           TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at           TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_holidays_date ON holidays (holiday_date DESC);

CREATE TABLE attendance_records (
    id                     UUID           PRIMARY KEY DEFAULT gen_random_uuid(),
    employee_id            UUID           NOT NULL REFERENCES employees(id) ON DELETE RESTRICT,
    attendance_date        DATE           NOT NULL,
    work_schedule_id       UUID           REFERENCES work_schedules(id) ON DELETE SET NULL,
    work_mode              VARCHAR(20)    NOT NULL CHECK (work_mode IN ('OFFICE', 'FIELD', 'WFH')),
    check_in_at            TIMESTAMPTZ,
    check_in_lat           NUMERIC(10,7),
    check_in_lng           NUMERIC(10,7),
    check_in_accuracy_m    NUMERIC(8,2),
    check_in_selfie_key    TEXT,
    check_in_notes         TEXT           NOT NULL DEFAULT '',
    check_out_at           TIMESTAMPTZ,
    check_out_lat          NUMERIC(10,7),
    check_out_lng          NUMERIC(10,7),
    check_out_accuracy_m   NUMERIC(8,2),
    check_out_selfie_key   TEXT,
    check_out_notes        TEXT           NOT NULL DEFAULT '',
    office_location_id     UUID           REFERENCES office_locations(id) ON DELETE SET NULL,
    distance_meters        NUMERIC(10,2),
    is_outside_geofence    BOOLEAN        NOT NULL DEFAULT FALSE,
    requires_review        BOOLEAN        NOT NULL DEFAULT FALSE,
    reviewed_by            UUID           REFERENCES users(id) ON DELETE SET NULL,
    reviewed_at            TIMESTAMPTZ,
    review_notes           TEXT           NOT NULL DEFAULT '',
    late_minutes           INTEGER        NOT NULL DEFAULT 0 CHECK (late_minutes >= 0),
    work_duration_minutes  INTEGER        NOT NULL DEFAULT 0 CHECK (work_duration_minutes >= 0),
    status                 VARCHAR(30)    NOT NULL CHECK (status IN ('PRESENT', 'LATE', 'INCOMPLETE', 'ABSENT', 'LEAVE', 'SICK', 'PERMIT', 'HOLIDAY')),
    client_ip              INET,
    user_agent             TEXT           NOT NULL DEFAULT '',
    created_at             TIMESTAMPTZ    NOT NULL DEFAULT NOW(),
    updated_at             TIMESTAMPTZ    NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_attendance_emp_date UNIQUE (employee_id, attendance_date),
    CONSTRAINT chk_attendance_checkout_after_checkin CHECK (check_out_at IS NULL OR check_in_at IS NULL OR check_out_at >= check_in_at)
);

CREATE INDEX idx_attendance_date_emp ON attendance_records (attendance_date DESC, employee_id);
CREATE INDEX idx_attendance_emp_date ON attendance_records (employee_id, attendance_date DESC);
CREATE INDEX idx_attendance_review   ON attendance_records (attendance_date DESC, employee_id) WHERE requires_review = TRUE;

CREATE TABLE attendance_corrections (
    id                   UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    employee_id          UUID        NOT NULL REFERENCES employees(id) ON DELETE RESTRICT,
    attendance_record_id UUID        REFERENCES attendance_records(id) ON DELETE SET NULL,
    attendance_date      DATE        NOT NULL,
    requested_check_in   TIMESTAMPTZ,
    requested_check_out  TIMESTAMPTZ,
    reason               TEXT        NOT NULL,
    attachment_key       TEXT,
    attachment_name      VARCHAR(255) NOT NULL DEFAULT '',
    status               VARCHAR(30) NOT NULL DEFAULT 'PENDING' CHECK (status IN ('PENDING', 'APPROVED', 'REJECTED', 'CANCELLED')),
    decided_by           UUID        REFERENCES users(id) ON DELETE SET NULL,
    decision_notes       TEXT        NOT NULL DEFAULT '',
    decided_at           TIMESTAMPTZ,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_corr_times CHECK (
        (requested_check_in IS NOT NULL OR requested_check_out IS NOT NULL)
        AND (requested_check_in IS NULL OR requested_check_out IS NULL OR requested_check_out >= requested_check_in)
    )
);

CREATE INDEX idx_att_corr_emp_date ON attendance_corrections (employee_id, attendance_date DESC, id DESC);
CREATE INDEX idx_att_corr_status   ON attendance_corrections (status, created_at DESC, id DESC);

CREATE TABLE overtime_requests (
    id                          UUID         PRIMARY KEY DEFAULT gen_random_uuid(),
    employee_id                 UUID         NOT NULL REFERENCES employees(id) ON DELETE RESTRICT,
    overtime_date               DATE         NOT NULL,
    day_type                    VARCHAR(20)  NOT NULL CHECK (day_type IN ('WORKDAY', 'REST_OR_HOLIDAY')),
    planned_start_at            TIMESTAMPTZ  NOT NULL,
    planned_end_at              TIMESTAMPTZ  NOT NULL,
    planned_minutes             INTEGER      NOT NULL CHECK (planned_minutes > 0),
    approved_minutes            INTEGER      NOT NULL DEFAULT 0 CHECK (approved_minutes >= 0),
    calculated_multiplier_hours NUMERIC(6,2) NOT NULL DEFAULT 0 CHECK (calculated_multiplier_hours >= 0),
    exceeds_daily_limit         BOOLEAN      NOT NULL DEFAULT FALSE,
    exceeds_weekly_limit        BOOLEAN      NOT NULL DEFAULT FALSE,
    reason                      TEXT         NOT NULL,
    status                      VARCHAR(30)  NOT NULL DEFAULT 'PENDING' CHECK (status IN ('PENDING', 'APPROVED', 'REJECTED', 'CANCELLED')),
    decided_by                  UUID         REFERENCES users(id) ON DELETE SET NULL,
    decision_notes              TEXT         NOT NULL DEFAULT '',
    decided_at                  TIMESTAMPTZ,
    created_at                  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at                  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_overtime_time_range CHECK (planned_end_at > planned_start_at)
);

CREATE INDEX idx_overtime_emp_date ON overtime_requests (employee_id, overtime_date DESC, id DESC);
CREATE INDEX idx_overtime_status   ON overtime_requests (status, created_at DESC, id DESC);
