package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"hris/internal/httpx"
	"hris/internal/payroll/domain"
)

const periodSelect = `
	SELECT p.id, p.period_code, p.name,
	       to_char(p.attendance_start_date, 'YYYY-MM-DD'),
	       to_char(p.attendance_end_date, 'YYYY-MM-DD'),
	       to_char(p.payment_date, 'YYYY-MM-DD'),
	       p.status, p.calculation_error,
	       p.total_employees,
	       ROUND(p.total_gross)::bigint, ROUND(p.total_deductions)::bigint,
	       ROUND(p.total_net)::bigint, ROUND(p.total_company_cost)::bigint,
	       p.notes,
	       p.verified_by, uv.full_name, p.verified_at,
	       p.approved_by, ua.full_name, p.approved_at,
	       p.locked_by, ul.full_name, p.locked_at,
	       p.created_at, p.updated_at
	FROM payroll_periods p
	LEFT JOIN users uv ON uv.id = p.verified_by
	LEFT JOIN users ua ON ua.id = p.approved_by
	LEFT JOIN users ul ON ul.id = p.locked_by`

func scanPeriod(row pgx.Row) (*domain.PayrollPeriod, error) {
	var p domain.PayrollPeriod
	err := row.Scan(
		&p.ID, &p.PeriodCode, &p.Name,
		&p.AttendanceStartDate, &p.AttendanceEndDate, &p.PaymentDate,
		&p.Status, &p.CalculationError,
		&p.TotalEmployees,
		&p.TotalGross, &p.TotalDeductions, &p.TotalNet, &p.TotalCompanyCost,
		&p.Notes,
		&p.VerifiedBy, &p.VerifiedByName, &p.VerifiedAt,
		&p.ApprovedBy, &p.ApprovedByName, &p.ApprovedAt,
		&p.LockedBy, &p.LockedByName, &p.LockedAt,
		&p.CreatedAt, &p.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	return &p, err
}

func (r *Postgres) ListPeriods(ctx context.Context, year int) ([]domain.PayrollPeriod, error) {
	q := periodSelect
	args := []any{}
	if year > 0 {
		q += ` WHERE p.period_code LIKE $1`
		args = append(args, fmt.Sprintf("%04d-%%", year))
	}
	q += ` ORDER BY p.period_code DESC`
	rows, err := r.q.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.PayrollPeriod, 0)
	for rows.Next() {
		p, err := scanPeriod(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *p)
	}
	return out, rows.Err()
}

func (r *Postgres) GetPeriodByID(ctx context.Context, id uuid.UUID) (*domain.PayrollPeriod, error) {
	return scanPeriod(r.q.QueryRow(ctx, periodSelect+` WHERE p.id = $1`, id))
}

func (r *Postgres) GetPeriodByIDForUpdate(ctx context.Context, id uuid.UUID) (*domain.PayrollPeriod, error) {
	// Kunci baris utama payroll_periods terlebih dahulu untuk mencegah race condition transisi status.
	var dummy uuid.UUID
	err := r.q.QueryRow(ctx, `SELECT id FROM payroll_periods WHERE id = $1 FOR UPDATE`, id).Scan(&dummy)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return r.GetPeriodByID(ctx, id)
}

func (r *Postgres) GetPreviousPeriod(ctx context.Context, beforeCode string) (*domain.PayrollPeriod, error) {
	p, err := scanPeriod(r.q.QueryRow(ctx,
		periodSelect+` WHERE p.period_code < $1 AND p.status IN ('CALCULATED','VERIFIED','APPROVED','LOCKED') ORDER BY p.period_code DESC LIMIT 1`,
		beforeCode))
	if errors.Is(err, domain.ErrNotFound) {
		return nil, nil
	}
	return p, err
}

func (r *Postgres) CreatePeriod(ctx context.Context, actor uuid.UUID, in domain.CreatePeriodInput) (*domain.PayrollPeriod, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return nil, err
	}
	_, err = r.q.Exec(ctx, `
		INSERT INTO payroll_periods
			(id, period_code, name, attendance_start_date, attendance_end_date, payment_date, notes, created_by)
		VALUES ($1, $2, $3, $4::date, $5::date, $6::date, $7, $8)`,
		id, in.PeriodCode, in.Name, in.AttendanceStartDate, in.AttendanceEndDate, in.PaymentDate, in.Notes, actor)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, domain.ErrDuplicate
		}
		return nil, err
	}
	return r.GetPeriodByID(ctx, id)
}

func (r *Postgres) SetPeriodCalculating(ctx context.Context, id uuid.UUID, staleBefore time.Time) error {
	tag, err := r.q.Exec(ctx, `
		UPDATE payroll_periods
		SET status = 'CALCULATING', calculation_error = '',
		    verified_by = NULL, verified_at = NULL, approved_by = NULL, approved_at = NULL, updated_at = NOW()
		WHERE id = $1
		  AND (status IN ('DRAFT','CALCULATED','VERIFIED') OR (status = 'CALCULATING' AND updated_at < $2))`,
		id, staleBefore)
	if isImmutableViolation(err) {
		return domain.ErrPeriodLocked
	}
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrInvalidTransition
	}
	return nil
}

func (r *Postgres) RecoverStaleCalculatingPeriods(ctx context.Context, staleBefore time.Time) (int64, error) {
	tag, err := r.q.Exec(ctx, `
		UPDATE payroll_periods
		SET status = 'DRAFT',
		    calculation_error = 'Kalkulasi sebelumnya terhenti karena restart server. Silakan jalankan hitung ulang.',
		    updated_at = NOW()
		WHERE status = 'CALCULATING' AND updated_at < $1`, staleBefore)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

func (r *Postgres) SetPeriodCalculationFailed(ctx context.Context, id uuid.UUID, errMsg string) error {
	_, err := r.q.Exec(ctx, `
		UPDATE payroll_periods
		SET status = 'DRAFT', calculation_error = $2, updated_at = NOW()
		WHERE id = $1 AND status = 'CALCULATING'`, id, errMsg)
	return err
}

func (r *Postgres) FinalizePeriodCalculation(ctx context.Context, periodID uuid.UUID, records []domain.PayrollRecord) (*domain.PayrollPeriod, error) {
	// Kunci baris periode & pastikan masih berstatus CALCULATING sebelum menimpa hasil kalkulasi.
	var curStatus string
	err := r.q.QueryRow(ctx, `SELECT status FROM payroll_periods WHERE id = $1 FOR UPDATE`, periodID).Scan(&curStatus)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if curStatus == domain.PeriodLocked {
		return nil, domain.ErrPeriodLocked
	}
	if curStatus != domain.PeriodCalculating {
		return nil, domain.ErrInvalidTransition
	}

	// Hapus hasil kalkulasi lama pada periode belum terkunci lalu tulis hasil baru secara atomik via pgx.Batch.
	if _, err := r.q.Exec(ctx, `DELETE FROM payroll_records WHERE payroll_period_id = $1`, periodID); err != nil {
		if isImmutableViolation(err) {
			return nil, domain.ErrPeriodLocked
		}
		return nil, err
	}

	var totGross, totDed, totNet, totCompany int64
	recBatch := &pgx.Batch{}
	itemBatch := &pgx.Batch{}

	for i := range records {
		rec := &records[i]
		if rec.ID == uuid.Nil {
			id, err := uuid.NewV7()
			if err != nil {
				return nil, err
			}
			rec.ID = id
		}
		snapBytes, err := json.Marshal(rec.EmployeeSnapshot)
		if err != nil {
			return nil, err
		}
		recBatch.Queue(`
			INSERT INTO payroll_records (
				id, payroll_period_id, employee_id, employee_snapshot,
				working_days, present_days, paid_leave_days, unpaid_leave_days, absent_days, late_minutes,
				overtime_multiplier_hours, prorata_factor,
				gross_earnings, taxable_gross, total_deductions, total_company_contributions,
				pph21_amount, tax_allowance, tax_method, net_take_home_pay, is_locked
			) VALUES (
				$1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,false
			)`,
			rec.ID, periodID, rec.EmployeeID, snapBytes,
			rec.WorkingDays, rec.PresentDays, rec.PaidLeaveDays, rec.UnpaidLeaveDays, rec.AbsentDays, rec.LateMinutes,
			rec.OvertimeMultiplierHours, rec.ProrataFactor,
			rec.GrossEarnings, rec.TaxableGross, rec.TotalDeductions, rec.TotalCompanyContributions,
			rec.PPh21Amount, rec.TaxAllowance, rec.TaxMethod, rec.NetTakeHomePay,
		)

		for j := range rec.Items {
			it := &rec.Items[j]
			itemID, err := uuid.NewV7()
			if err != nil {
				return nil, err
			}
			itemBatch.Queue(`
				INSERT INTO payroll_record_items
					(id, payroll_record_id, component_id, adjustment_id, component_code, component_name, category, amount, formula_note, sort_order)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
				itemID, rec.ID, it.ComponentID, it.AdjustmentID, it.ComponentCode, it.ComponentName, it.Category, it.Amount, it.FormulaNote, it.SortOrder)
		}

		totGross += rec.GrossEarnings
		totDed += rec.TotalDeductions
		totNet += rec.NetTakeHomePay
		totCompany += rec.GrossEarnings + rec.TotalCompanyContributions
	}

	if recBatch.Len() > 0 {
		br := r.q.SendBatch(ctx, recBatch)
		for range recBatch.Len() {
			if _, err := br.Exec(); err != nil {
				_ = br.Close()
				return nil, err
			}
		}
		if err := br.Close(); err != nil {
			return nil, err
		}
	}
	if itemBatch.Len() > 0 {
		br := r.q.SendBatch(ctx, itemBatch)
		for range itemBatch.Len() {
			if _, err := br.Exec(); err != nil {
				_ = br.Close()
				return nil, err
			}
		}
		if err := br.Close(); err != nil {
			return nil, err
		}
	}

	tag, err := r.q.Exec(ctx, `
		UPDATE payroll_periods
		SET status = 'CALCULATED', calculation_error = '',
		    total_employees = $2, total_gross = $3, total_deductions = $4,
		    total_net = $5, total_company_cost = $6, updated_at = NOW()
		WHERE id = $1 AND status = 'CALCULATING'`,
		periodID, len(records), totGross, totDed, totNet, totCompany)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, domain.ErrInvalidTransition
	}
	return r.GetPeriodByID(ctx, periodID)
}

func (r *Postgres) ListShortfallEmployeeCodes(ctx context.Context, periodID uuid.UUID) ([]string, error) {
	rows, err := r.q.Query(ctx, `
		SELECT COALESCE(NULLIF(employee_snapshot->>'employee_code', ''), employee_id::text)
		FROM payroll_records
		WHERE payroll_period_id = $1 AND total_deductions > gross_earnings
		ORDER BY 1 ASC`, periodID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]string, 0)
	for rows.Next() {
		var code string
		if err := rows.Scan(&code); err != nil {
			return nil, err
		}
		out = append(out, code)
	}
	return out, rows.Err()
}

func (r *Postgres) UpdatePeriodVerified(ctx context.Context, id, verifier uuid.UUID, notes string) (*domain.PayrollPeriod, error) {
	tag, err := r.q.Exec(ctx, `
		UPDATE payroll_periods
		SET status = 'VERIFIED', verified_by = $2, verified_at = NOW(),
		    notes = CASE WHEN $3 <> '' THEN $3 ELSE notes END, updated_at = NOW()
		WHERE id = $1 AND status = 'CALCULATED'`, id, verifier, notes)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, domain.ErrInvalidTransition
	}
	return r.GetPeriodByID(ctx, id)
}

func (r *Postgres) UpdatePeriodApproved(ctx context.Context, id, approver uuid.UUID, notes string) (*domain.PayrollPeriod, error) {
	tag, err := r.q.Exec(ctx, `
		UPDATE payroll_periods
		SET status = 'APPROVED', approved_by = $2, approved_at = NOW(),
		    notes = CASE WHEN $3 <> '' THEN $3 ELSE notes END, updated_at = NOW()
		WHERE id = $1 AND status = 'VERIFIED'`, id, approver, notes)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, domain.ErrInvalidTransition
	}
	return r.GetPeriodByID(ctx, id)
}

func (r *Postgres) UpdatePeriodRejectedToCalculated(ctx context.Context, id uuid.UUID, notes string) (*domain.PayrollPeriod, error) {
	tag, err := r.q.Exec(ctx, `
		UPDATE payroll_periods
		SET status = 'CALCULATED', verified_by = NULL, verified_at = NULL,
		    approved_by = NULL, approved_at = NULL,
		    notes = $2, updated_at = NOW()
		WHERE id = $1 AND status = 'VERIFIED'`, id, notes)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, domain.ErrInvalidTransition
	}
	return r.GetPeriodByID(ctx, id)
}

func (r *Postgres) LockPeriodAndInsertPayslips(ctx context.Context, id, locker uuid.UUID, approver *uuid.UUID, slips []domain.Payslip) (*domain.PayrollPeriod, int, error) {
	// 1. Kunci seluruh payroll_records dalam periode ini terlebih dahulu (sebelum periode menjadi LOCKED).
	if _, err := r.q.Exec(ctx, `
		UPDATE payroll_records SET is_locked = true, updated_at = NOW()
		WHERE payroll_period_id = $1 AND is_locked = false`, id); err != nil {
		return nil, 0, err
	}

	// 2. Sisipkan seluruh dokumen payslips via pgx.Batch.
	slipBatch := &pgx.Batch{}
	for _, sl := range slips {
		slipID := sl.ID
		if slipID == uuid.Nil {
			var err error
			slipID, err = uuid.NewV7()
			if err != nil {
				return nil, 0, err
			}
		}
		slipBatch.Queue(`
			INSERT INTO payslips
				(id, payroll_record_id, payroll_period_id, employee_id, payslip_number, pdf_storage_key, checksum_sha256, published_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
			slipID, sl.PayrollRecordID, id, sl.EmployeeID, sl.PayslipNumber, sl.PDFStorageKey, sl.ChecksumSHA256, sl.PublishedAt)
	}
	if slipBatch.Len() > 0 {
		br := r.q.SendBatch(ctx, slipBatch)
		for range slipBatch.Len() {
			if _, err := br.Exec(); err != nil {
				_ = br.Close()
				return nil, 0, err
			}
		}
		if err := br.Close(); err != nil {
			return nil, 0, err
		}
	}

	// 3. Ambil HANYA ID adjustment yang benar-benar terhitung di payroll_record_items periode ini,
	//    kunci FOR UPDATE, verifikasi seluruhnya masih PENDING (anti double-pay / cancel race), lalu tandai APPLIED.
	adjRows, err := r.q.Query(ctx, `
		SELECT DISTINCT pri.adjustment_id
		FROM payroll_record_items pri
		JOIN payroll_records pr ON pr.id = pri.payroll_record_id
		WHERE pr.payroll_period_id = $1 AND pri.adjustment_id IS NOT NULL`, id)
	if err != nil {
		return nil, 0, err
	}
	var linkedAdjIDs []uuid.UUID
	for adjRows.Next() {
		var aid uuid.UUID
		if err := adjRows.Scan(&aid); err != nil {
			adjRows.Close()
			return nil, 0, err
		}
		linkedAdjIDs = append(linkedAdjIDs, aid)
	}
	adjRows.Close()
	if err := adjRows.Err(); err != nil {
		return nil, 0, err
	}

	closedAdj := 0
	if len(linkedAdjIDs) > 0 {
		lrows, err := r.q.Query(ctx, `
			SELECT id, status
			FROM payroll_adjustments
			WHERE id = ANY($1)
			FOR UPDATE`, linkedAdjIDs)
		if err != nil {
			return nil, 0, err
		}
		lockedCount := 0
		for lrows.Next() {
			var aid uuid.UUID
			var st string
			if err := lrows.Scan(&aid, &st); err != nil {
				lrows.Close()
				return nil, 0, err
			}
			lockedCount++
			if st != domain.AdjPending {
				lrows.Close()
				return nil, 0, domain.ErrAdjustmentChanged
			}
		}
		lrows.Close()
		if err := lrows.Err(); err != nil {
			return nil, 0, err
		}
		if lockedCount != len(linkedAdjIDs) {
			return nil, 0, domain.ErrAdjustmentChanged
		}

		approvedBy := locker
		if approver != nil && *approver != uuid.Nil {
			approvedBy = *approver
		}
		tagAdj, err := r.q.Exec(ctx, `
			UPDATE payroll_adjustments
			SET status = 'APPLIED', applied_period_id = $1, approved_by = $2, updated_at = NOW()
			WHERE id = ANY($3) AND status = 'PENDING'`, id, approvedBy, linkedAdjIDs)
		if err != nil {
			return nil, 0, err
		}
		if int(tagAdj.RowsAffected()) != len(linkedAdjIDs) {
			return nil, 0, domain.ErrAdjustmentChanged
		}
		closedAdj = int(tagAdj.RowsAffected())
	}

	// 4. Kunci periode secara permanen (trigger DB akan memblokir seluruh mutasi setelah ini).
	tag, err := r.q.Exec(ctx, `
		UPDATE payroll_periods
		SET status = 'LOCKED', locked_by = $2, locked_at = NOW(), updated_at = NOW()
		WHERE id = $1 AND status = 'APPROVED'`, id, locker)
	if err != nil {
		return nil, 0, err
	}
	if tag.RowsAffected() == 0 {
		return nil, 0, domain.ErrInvalidTransition
	}
	lockedPeriod, err := r.GetPeriodByID(ctx, id)
	return lockedPeriod, closedAdj, err
}

// --- Batch Data Queries (Bebas N+1) ---

func (r *Postgres) GetDefaultWorkDays(ctx context.Context) ([]int16, error) {
	var wd []int16
	err := r.q.QueryRow(ctx, `SELECT work_days FROM work_schedules WHERE is_active = true ORDER BY is_default DESC, created_at ASC LIMIT 1`).Scan(&wd)
	if errors.Is(err, pgx.ErrNoRows) {
		return []int16{1, 2, 3, 4, 5}, nil
	}
	return wd, err
}

func (r *Postgres) ListHolidayDatesBetween(ctx context.Context, from, to string) (map[string]bool, error) {
	rows, err := r.q.Query(ctx, `SELECT to_char(holiday_date, 'YYYY-MM-DD') FROM holidays WHERE holiday_date BETWEEN $1::date AND $2::date`, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]bool)
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			return nil, err
		}
		out[d] = true
	}
	return out, rows.Err()
}

func (r *Postgres) ListEligibleEmployeesForPeriod(ctx context.Context, attStart, attEnd string) ([]domain.EmployeeSnapshot, error) {
	rows, err := r.q.Query(ctx, `
		SELECT e.id, e.employee_code, e.full_name, COALESCE(u.email, ''),
		       COALESCE(ee.department_id, '00000000-0000-0000-0000-000000000000'::uuid),
		       COALESCE(d.name, ''), COALESCE(pos.title, ''), COALESCE(ee.employment_type, 'PERMANENT'),
		       to_char(e.join_date, 'YYYY-MM-DD'),
		       to_char(e.resign_date, 'YYYY-MM-DD'),
		       COALESCE(ba.bank_name, ''), COALESCE(ba.bank_code, ''),
		       COALESCE(ba.account_holder_name, ''), COALESCE(ba.account_number_last4, ''),
		       COALESCE(tp.ptkp_status, 'TK/0'), COALESCE(tp.tax_method, 'GROSS'),
		       (tp.npwp_enc IS NOT NULL)
		FROM employees e
		LEFT JOIN users u ON u.id = e.user_id
		LEFT JOIN employee_employments ee ON ee.employee_id = e.id AND ee.is_current
		LEFT JOIN departments d ON d.id = ee.department_id
		LEFT JOIN positions pos ON pos.id = ee.position_id
		LEFT JOIN employee_bank_accounts ba ON ba.employee_id = e.id
		LEFT JOIN employee_tax_profiles tp ON tp.employee_id = e.id
		WHERE e.join_date <= $2::date
		  AND (
		    e.employment_status IN ('ACTIVE','PROBATION','ON_LEAVE')
		    OR (e.resign_date IS NOT NULL AND e.resign_date >= $1::date)
		  )
		ORDER BY e.employee_code ASC`, attStart, attEnd)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.EmployeeSnapshot, 0)
	for rows.Next() {
		var s domain.EmployeeSnapshot
		if err := rows.Scan(
			&s.EmployeeID, &s.EmployeeCode, &s.FullName, &s.Email,
			&s.DepartmentID, &s.DepartmentName, &s.PositionTitle, &s.EmploymentType,
			&s.JoinDate, &s.ResignDate,
			&s.BankName, &s.BankCode, &s.AccountHolderName, &s.AccountNumberLast4,
			&s.PTKPStatus, &s.TaxMethod, &s.HasNPWP,
		); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *Postgres) ListActiveSalaryComponentsAsOf(ctx context.Context, asOfDate string) (map[uuid.UUID][]domain.ActiveSalaryComponent, error) {
	rows, err := r.q.Query(ctx, `
		SELECT DISTINCT ON (esc.employee_id, esc.component_id)
		       esc.employee_id, esc.component_id, pc.code, esc.amount_or_rate::float8
		FROM employee_salary_components esc
		JOIN payroll_components pc ON pc.id = esc.component_id
		WHERE pc.is_active = true
		  AND esc.effective_start_date <= $1::date
		  AND (esc.effective_end_date IS NULL OR esc.effective_end_date >= $1::date)
		ORDER BY esc.employee_id, esc.component_id, esc.effective_start_date DESC`, asOfDate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[uuid.UUID][]domain.ActiveSalaryComponent)
	for rows.Next() {
		var empID uuid.UUID
		var sc domain.ActiveSalaryComponent
		if err := rows.Scan(&empID, &sc.ComponentID, &sc.ComponentCode, &sc.AmountOrRate); err != nil {
			return nil, err
		}
		out[empID] = append(out[empID], sc)
	}
	return out, rows.Err()
}

func (r *Postgres) AggregatePeriodMetrics(ctx context.Context, attStart, attEnd string, _ int) (map[uuid.UUID]domain.EmployeePeriodMetrics, error) {
	out := make(map[uuid.UUID]domain.EmployeePeriodMetrics)

	// 1. Rekap absensi cut-off
	rows, err := r.q.Query(ctx, `
		SELECT employee_id,
		       COUNT(*) FILTER (WHERE status IN ('PRESENT','LATE'))::int,
		       COUNT(*) FILTER (WHERE status = 'ABSENT')::int,
		       COALESCE(SUM(late_minutes), 0)::int
		FROM attendance_records
		WHERE attendance_date BETWEEN $1::date AND $2::date
		GROUP BY employee_id`, attStart, attEnd)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var empID uuid.UUID
		var pres, abs, late int
		if err := rows.Scan(&empID, &pres, &abs, &late); err != nil {
			rows.Close()
			return nil, err
		}
		m := out[empID]
		m.PresentDays = pres
		m.AbsentDays = abs
		m.LateMinutes = late
		out[empID] = m
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// 2. Cuti disetujui (berbayar vs unpaid) — hitung proporsi tanggal cuti yang jatuh di dalam rentang cut-off.
	stDate, _ := time.Parse("2006-01-02", attStart)
	enDate, _ := time.Parse("2006-01-02", attEnd)
	workDays, _ := r.GetDefaultWorkDays(ctx)
	holidays, _ := r.ListHolidayDatesBetween(ctx, attStart, attEnd)

	lrows, err := r.q.Query(ctx, `
		SELECT lr.employee_id, lt.is_paid, lr.day_portion,
		       to_char(lr.start_date, 'YYYY-MM-DD'),
		       to_char(lr.end_date, 'YYYY-MM-DD')
		FROM leave_requests lr
		JOIN leave_types lt ON lt.id = lr.leave_type_id
		WHERE lr.status IN ('APPROVED', 'CANCEL_REQUESTED')
		  AND lr.start_date <= $2::date
		  AND lr.end_date >= $1::date`, attStart, attEnd)
	if err != nil {
		return nil, err
	}
	for lrows.Next() {
		var empID uuid.UUID
		var isPaid bool
		var portion, lsStr, leStr string
		if err := lrows.Scan(&empID, &isPaid, &portion, &lsStr, &leStr); err != nil {
			lrows.Close()
			return nil, err
		}
		// Selalu hitung hari kerja efektif di dalam irisan cut-off (menghindari over-count cuti kalender seperti MATERNITY).
		ls, _ := time.Parse("2006-01-02", lsStr)
		le, _ := time.Parse("2006-01-02", leStr)
		if ls.Before(stDate) {
			ls = stDate
		}
		if le.After(enDate) {
			le = enDate
		}
		days := float64(countWorkDaysLocal(ls, le, workDays, holidays))
		if portion != "FULL" && days > 0 {
			days = 0.5
		}
		m := out[empID]
		if isPaid {
			m.PaidLeaveDays += days
		} else {
			m.UnpaidLeaveDays += days
		}
		out[empID] = m
	}
	lrows.Close()
	if err := lrows.Err(); err != nil {
		return nil, err
	}

	// 3. Lembur terverifikasi (SPL APPROVED) sesuai jam pengali PP 35/2021
	orows, err := r.q.Query(ctx, `
		SELECT employee_id, COALESCE(SUM(calculated_multiplier_hours), 0)::float8
		FROM overtime_requests
		WHERE status = 'APPROVED'
		  AND overtime_date BETWEEN $1::date AND $2::date
		GROUP BY employee_id`, attStart, attEnd)
	if err != nil {
		return nil, err
	}
	for orows.Next() {
		var empID uuid.UUID
		var hrs float64
		if err := orows.Scan(&empID, &hrs); err != nil {
			orows.Close()
			return nil, err
		}
		m := out[empID]
		m.OvertimeHours = hrs
		out[empID] = m
	}
	orows.Close()
	return out, orows.Err()
}

func (r *Postgres) ListPriorYearTaxSummaries(ctx context.Context, year int, beforePeriodCode string) (map[uuid.UUID]domain.PriorYearTaxSummary, error) {
	rows, err := r.q.Query(ctx, `
		SELECT pr.employee_id,
		       COUNT(*)::int,
		       COALESCE(SUM(ROUND(pr.taxable_gross)), 0)::bigint,
		       COALESCE(SUM(ROUND(pr.pph21_amount)), 0)::bigint,
		       COALESCE(SUM(
		           (SELECT COALESCE(SUM(ROUND(pri.amount)), 0)
		            FROM payroll_record_items pri
		            WHERE pri.payroll_record_id = pr.id
		              AND pri.component_code IN ('BPJS_JHT_EMP','BPJS_JP_EMP'))
		       ), 0)::bigint
		FROM payroll_records pr
		JOIN payroll_periods pp ON pp.id = pr.payroll_period_id
		WHERE pp.status = 'LOCKED'
		  AND pp.period_code LIKE $1
		  AND pp.period_code < $2
		GROUP BY pr.employee_id`, fmt.Sprintf("%04d-%%", year), beforePeriodCode)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[uuid.UUID]domain.PriorYearTaxSummary)
	for rows.Next() {
		var empID uuid.UUID
		var s domain.PriorYearTaxSummary
		if err := rows.Scan(&empID, &s.LockedMonths, &s.TotalTaxable, &s.TotalPPh21Paid, &s.TotalPensionEmp); err != nil {
			return nil, err
		}
		out[empID] = s
	}
	return out, rows.Err()
}

func (r *Postgres) ListPendingAdjustmentsForPeriod(ctx context.Context, periodID uuid.UUID) (map[uuid.UUID][]domain.PayrollAdjustment, []uuid.UUID, error) {
	rows, err := r.q.Query(ctx, `
		SELECT id, employee_id, adjustment_type, is_taxable, ROUND(amount)::bigint, reason
		FROM payroll_adjustments
		WHERE status = 'PENDING' AND (applied_period_id = $1 OR applied_period_id IS NULL)
		ORDER BY created_at ASC`, periodID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	byEmp := make(map[uuid.UUID][]domain.PayrollAdjustment)
	var ids []uuid.UUID
	for rows.Next() {
		var a domain.PayrollAdjustment
		if err := rows.Scan(&a.ID, &a.EmployeeID, &a.AdjustmentType, &a.IsTaxable, &a.Amount, &a.Reason); err != nil {
			return nil, nil, err
		}
		byEmp[a.EmployeeID] = append(byEmp[a.EmployeeID], a)
		ids = append(ids, a.ID)
	}
	return byEmp, ids, rows.Err()
}

// --- Records & Bank Transfer ---

func scanRecordRow(row pgx.Row) (*domain.PayrollRecord, error) {
	var rec domain.PayrollRecord
	var snapRaw []byte
	err := row.Scan(
		&rec.ID, &rec.PayrollPeriodID, &rec.EmployeeID, &snapRaw,
		&rec.WorkingDays, &rec.PresentDays, &rec.PaidLeaveDays, &rec.UnpaidLeaveDays,
		&rec.AbsentDays, &rec.LateMinutes, &rec.OvertimeMultiplierHours, &rec.ProrataFactor,
		&rec.GrossEarnings, &rec.TaxableGross, &rec.TotalDeductions, &rec.TotalCompanyContributions,
		&rec.PPh21Amount, &rec.TaxAllowance, &rec.TaxMethod, &rec.NetTakeHomePay,
		&rec.IsLocked, &rec.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if len(snapRaw) > 0 {
		_ = json.Unmarshal(snapRaw, &rec.EmployeeSnapshot)
	}
	return &rec, nil
}

const recCols = `
	pr.id, pr.payroll_period_id, pr.employee_id, pr.employee_snapshot,
	pr.working_days, pr.present_days, pr.paid_leave_days::float8, pr.unpaid_leave_days::float8,
	pr.absent_days, pr.late_minutes, pr.overtime_multiplier_hours::float8, pr.prorata_factor::float8,
	ROUND(pr.gross_earnings)::bigint, ROUND(pr.taxable_gross)::bigint,
	ROUND(pr.total_deductions)::bigint, ROUND(pr.total_company_contributions)::bigint,
	ROUND(pr.pph21_amount)::bigint, ROUND(pr.tax_allowance)::bigint,
	pr.tax_method, ROUND(pr.net_take_home_pay)::bigint, pr.is_locked, pr.created_at`

func (r *Postgres) ListRecords(ctx context.Context, periodID uuid.UUID, f domain.RecordFilter, p httpx.PageRequest) ([]domain.PayrollRecord, int, error) {
	where := []string{`pr.payroll_period_id = $1`}
	args := []any{periodID}
	idx := 2
	if f.DepartmentID != nil {
		where = append(where, fmt.Sprintf(`(pr.employee_snapshot->>'department_id') = $%d`, idx))
		args = append(args, f.DepartmentID.String())
		idx++
	}
	if s := strings.TrimSpace(f.Search); s != "" {
		where = append(where, fmt.Sprintf(`(lower(pr.employee_snapshot->>'full_name') LIKE lower($%d) ESCAPE '\' OR lower(pr.employee_snapshot->>'employee_code') LIKE lower($%d) ESCAPE '\')`, idx, idx))
		args = append(args, "%"+escapeLike(s)+"%")
		idx++
	}
	whereSQL := strings.Join(where, " AND ")

	var total int
	if err := r.q.QueryRow(ctx, `SELECT COUNT(*) FROM payroll_records pr WHERE `+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []domain.PayrollRecord{}, 0, nil
	}

	args = append(args, p.PerPage, p.Offset())
	rows, err := r.q.Query(ctx, fmt.Sprintf(`
		SELECT %s FROM payroll_records pr
		WHERE %s
		ORDER BY (pr.employee_snapshot->>'employee_code') ASC
		LIMIT $%d OFFSET $%d`, recCols, whereSQL, idx, idx+1), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]domain.PayrollRecord, 0)
	for rows.Next() {
		rec, err := scanRecordRow(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *rec)
	}
	return out, total, rows.Err()
}

func (r *Postgres) ListAllRecordsWithItems(ctx context.Context, periodID uuid.UUID) ([]domain.PayrollRecord, error) {
	rows, err := r.q.Query(ctx, `
		SELECT `+recCols+` FROM payroll_records pr
		WHERE pr.payroll_period_id = $1
		ORDER BY (pr.employee_snapshot->>'employee_code') ASC`, periodID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.PayrollRecord, 0)
	idxByID := make(map[uuid.UUID]int)
	for rows.Next() {
		rec, err := scanRecordRow(rows)
		if err != nil {
			return nil, err
		}
		rec.Items = make([]domain.PayrollRecordItem, 0)
		idxByID[rec.ID] = len(out)
		out = append(out, *rec)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return out, nil
	}

	irows, err := r.q.Query(ctx, `
		SELECT pri.id, pri.payroll_record_id, pri.component_id, pri.adjustment_id, pri.component_code, pri.component_name,
		       pri.category, ROUND(pri.amount)::bigint, pri.formula_note, pri.sort_order
		FROM payroll_record_items pri
		JOIN payroll_records pr ON pr.id = pri.payroll_record_id
		WHERE pr.payroll_period_id = $1
		ORDER BY pri.payroll_record_id, pri.sort_order ASC, pri.component_code ASC`, periodID)
	if err != nil {
		return nil, err
	}
	defer irows.Close()
	for irows.Next() {
		var it domain.PayrollRecordItem
		if err := irows.Scan(
			&it.ID, &it.PayrollRecordID, &it.ComponentID, &it.AdjustmentID, &it.ComponentCode, &it.ComponentName,
			&it.Category, &it.Amount, &it.FormulaNote, &it.SortOrder,
		); err != nil {
			return nil, err
		}
		if pos, ok := idxByID[it.PayrollRecordID]; ok {
			out[pos].Items = append(out[pos].Items, it)
		}
	}
	return out, irows.Err()
}

func (r *Postgres) GetRecordDetail(ctx context.Context, periodID, recordID uuid.UUID) (*domain.PayrollRecord, error) {
	rec, err := scanRecordRow(r.q.QueryRow(ctx, `
		SELECT `+recCols+` FROM payroll_records pr
		WHERE pr.payroll_period_id = $1 AND pr.id = $2`, periodID, recordID))
	if err != nil {
		return nil, err
	}
	items, err := r.listItemsForRecord(ctx, rec.ID)
	if err != nil {
		return nil, err
	}
	rec.Items = items
	return rec, nil
}

func (r *Postgres) listItemsForRecord(ctx context.Context, recordID uuid.UUID) ([]domain.PayrollRecordItem, error) {
	rows, err := r.q.Query(ctx, `
		SELECT id, payroll_record_id, component_id, adjustment_id, component_code, component_name,
		       category, ROUND(amount)::bigint, formula_note, sort_order
		FROM payroll_record_items
		WHERE payroll_record_id = $1
		ORDER BY sort_order ASC, component_code ASC`, recordID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.PayrollRecordItem, 0)
	for rows.Next() {
		var it domain.PayrollRecordItem
		if err := rows.Scan(
			&it.ID, &it.PayrollRecordID, &it.ComponentID, &it.AdjustmentID, &it.ComponentCode, &it.ComponentName,
			&it.Category, &it.Amount, &it.FormulaNote, &it.SortOrder,
		); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func (r *Postgres) ListBankTransferRows(ctx context.Context, periodID uuid.UUID) ([]domain.BankTransferRow, error) {
	rows, err := r.q.Query(ctx, `
		SELECT pr.employee_id,
		       COALESCE(pr.employee_snapshot->>'employee_code', e.employee_code),
		       COALESCE(pr.employee_snapshot->>'full_name', e.full_name),
		       COALESCE(pr.employee_snapshot->>'email', u.email, ''),
		       COALESCE(pr.employee_snapshot->>'department_name', ''),
		       COALESCE(ba.bank_name, ''),
		       COALESCE(ba.bank_code, ''),
		       COALESCE(ba.account_holder_name, ''),
		       ba.account_number_enc,
		       COALESCE(ba.account_number_last4, ''),
		       COALESCE(pr.employee_snapshot->>'bank_name', ''),
		       COALESCE(pr.employee_snapshot->>'bank_code', ''),
		       COALESCE(pr.employee_snapshot->>'account_holder_name', ''),
		       COALESCE(pr.employee_snapshot->>'account_number_last4', ''),
		       ROUND(pr.net_take_home_pay)::bigint
		FROM payroll_records pr
		JOIN employees e ON e.id = pr.employee_id
		LEFT JOIN users u ON u.id = e.user_id
		LEFT JOIN employee_bank_accounts ba ON ba.employee_id = pr.employee_id
		WHERE pr.payroll_period_id = $1 AND pr.net_take_home_pay > 0
		ORDER BY (pr.employee_snapshot->>'employee_code') ASC`, periodID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.BankTransferRow, 0)
	for rows.Next() {
		var b domain.BankTransferRow
		if err := rows.Scan(
			&b.EmployeeID, &b.EmployeeCode, &b.FullName, &b.Email, &b.DepartmentName,
			&b.BankName, &b.BankCode, &b.AccountHolderName, &b.AccountNumberEnc, &b.AccountLast4,
			&b.SnapshotBankName, &b.SnapshotBankCode, &b.SnapshotAccountHolder, &b.SnapshotAccountLast4,
			&b.NetTakeHomePay,
		); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func countWorkDaysLocal(from, to time.Time, workDays []int16, holidays map[string]bool) int {
	if to.Before(from) {
		return 0
	}
	set := make(map[int16]bool, len(workDays))
	for _, d := range workDays {
		set[d] = true
	}
	c := 0
	for cur := from; !cur.After(to); cur = cur.AddDate(0, 0, 1) {
		iso := int16(cur.Weekday())
		if cur.Weekday() == time.Sunday {
			iso = 7
		}
		if !set[iso] || holidays[cur.Format("2006-01-02")] {
			continue
		}
		c++
	}
	return c
}
