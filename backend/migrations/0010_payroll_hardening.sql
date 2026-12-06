-- Fase 4 Hardening: Penautan Adjustment ke Item Payroll, Immutability DB Lengkap, & Cap BPJS JP 2026.

-- 1. Tautkan item adjustment di payroll_record_items ke payroll_adjustments agar lock bersifat eksak & anti-double-pay.
ALTER TABLE payroll_record_items
    ADD COLUMN IF NOT EXISTS adjustment_id UUID REFERENCES payroll_adjustments(id);

CREATE INDEX IF NOT EXISTS idx_payroll_record_items_adj
    ON payroll_record_items (adjustment_id)
    WHERE adjustment_id IS NOT NULL;

-- 2. Perketat immutability payroll_records: blokir INSERT ke periode LOCKED selain UPDATE/DELETE baris terkunci.
CREATE OR REPLACE FUNCTION prevent_locked_payroll_record_mutation()
RETURNS TRIGGER AS $$
DECLARE
    parent_status VARCHAR(20);
BEGIN
    IF TG_OP = 'INSERT' THEN
        SELECT status INTO parent_status FROM payroll_periods WHERE id = NEW.payroll_period_id;
        IF parent_status = 'LOCKED' THEN
            RAISE EXCEPTION 'tidak dapat menambahkan payroll_records ke periode yang sudah terkunci (LOCKED)'
                USING ERRCODE = '55000';
        END IF;
        RETURN NEW;
    END IF;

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

DROP TRIGGER IF EXISTS trg_payroll_records_immutable ON payroll_records;
CREATE TRIGGER trg_payroll_records_immutable
    BEFORE INSERT OR UPDATE OR DELETE ON payroll_records
    FOR EACH ROW EXECUTE FUNCTION prevent_locked_payroll_record_mutation();

-- 3. Proteksi immutability tabel payslips (slip gaji terbit tidak boleh diubah atau dihapus).
CREATE OR REPLACE FUNCTION prevent_payslips_mutation()
RETURNS TRIGGER AS $$
BEGIN
    RAISE EXCEPTION 'payslips yang sudah diterbitkan bersifat immutable'
        USING ERRCODE = '55000';
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_payslips_immutable ON payslips;
CREATE TRIGGER trg_payslips_immutable
    BEFORE UPDATE OR DELETE ON payslips
    FOR EACH ROW EXECUTE FUNCTION prevent_payslips_mutation();

-- 4. Proteksi immutability payroll_adjustments yang sudah berstatus APPLIED.
CREATE OR REPLACE FUNCTION prevent_applied_adjustment_mutation()
RETURNS TRIGGER AS $$
BEGIN
    IF OLD.status = 'APPLIED' THEN
        RAISE EXCEPTION 'payroll_adjustments yang sudah diterapkan (APPLIED) bersifat immutable'
            USING ERRCODE = '55000';
    END IF;
    IF TG_OP = 'DELETE' THEN
        RETURN OLD;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_payroll_adjustments_immutable ON payroll_adjustments;
CREATE TRIGGER trg_payroll_adjustments_immutable
    BEFORE UPDATE OR DELETE ON payroll_adjustments
    FOR EACH ROW EXECUTE FUNCTION prevent_applied_adjustment_mutation();

-- 5. Perbarui batas atas upah BPJS TK Jaminan Pensiun (JP) 2026 (Rp 11.086.300) hanya jika masih memakai nilai default awal.
UPDATE payroll_components
   SET cap_amount = 11086300.00,
       updated_at = NOW()
 WHERE code IN ('BPJS_JP_EMP', 'BPJS_JP_COMP')
   AND cap_amount = 10547400.00;
