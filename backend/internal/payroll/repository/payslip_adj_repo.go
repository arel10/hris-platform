package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"hris/internal/httpx"
	"hris/internal/payroll/domain"
	"hris/internal/rbac"
)

const payslipSelect = `
	SELECT ps.id, ps.payroll_record_id, ps.payroll_period_id,
	       pp.period_code, pp.name,
	       to_char(pp.payment_date, 'YYYY-MM-DD'),
	       to_char(pp.attendance_start_date, 'YYYY-MM-DD'),
	       to_char(pp.attendance_end_date, 'YYYY-MM-DD'),
	       ps.employee_id,
	       COALESCE(pr.employee_snapshot->>'employee_code', e.employee_code),
	       COALESCE(pr.employee_snapshot->>'full_name', e.full_name),
	       COALESCE(pr.employee_snapshot->>'department_name', ''),
	       COALESCE(pr.employee_snapshot->>'position_title', ''),
	       ps.payslip_number, ps.pdf_storage_key, ps.checksum_sha256,
	       ROUND(pr.gross_earnings)::bigint, ROUND(pr.total_deductions)::bigint,
	       ROUND(pr.net_take_home_pay)::bigint, pr.tax_method, ps.published_at
	FROM payslips ps
	JOIN payroll_records pr ON pr.id = ps.payroll_record_id
	JOIN payroll_periods pp ON pp.id = ps.payroll_period_id
	JOIN employees e ON e.id = ps.employee_id`

func scanPayslip(row pgx.Row) (*domain.Payslip, error) {
	var p domain.Payslip
	err := row.Scan(
		&p.ID, &p.PayrollRecordID, &p.PayrollPeriodID,
		&p.PeriodCode, &p.PeriodName, &p.PaymentDate, &p.AttendanceStart, &p.AttendanceEnd,
		&p.EmployeeID, &p.EmployeeCode, &p.EmployeeName, &p.DepartmentName, &p.PositionTitle,
		&p.PayslipNumber, &p.PDFStorageKey, &p.ChecksumSHA256,
		&p.GrossEarnings, &p.TotalDeductions, &p.NetTakeHomePay, &p.TaxMethod, &p.PublishedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	return &p, err
}

func (r *Postgres) ListPayslips(ctx context.Context, scope rbac.ResolvedScope, f domain.PayslipFilter, page httpx.PageRequest) ([]domain.Payslip, int, error) {
	where := []string{"1=1"}
	args := []any{}
	idx := 1

	switch scope.Type {
	case rbac.ScopeAll:
	case rbac.ScopeSelf:
		if scope.EmployeeID == nil {
			return []domain.Payslip{}, 0, nil
		}
		where = append(where, fmt.Sprintf(`ps.employee_id = $%d`, idx))
		args = append(args, *scope.EmployeeID)
		idx++
	default:
		return []domain.Payslip{}, 0, nil
	}

	if f.Year > 0 {
		where = append(where, fmt.Sprintf(`pp.period_code LIKE $%d`, idx))
		args = append(args, fmt.Sprintf("%04d-%%", f.Year))
		idx++
	}
	if f.PeriodID != nil {
		where = append(where, fmt.Sprintf(`ps.payroll_period_id = $%d`, idx))
		args = append(args, *f.PeriodID)
		idx++
	}
	if f.EmployeeID != nil && scope.Type == rbac.ScopeAll {
		where = append(where, fmt.Sprintf(`ps.employee_id = $%d`, idx))
		args = append(args, *f.EmployeeID)
		idx++
	}
	if s := strings.TrimSpace(f.Search); s != "" {
		where = append(where, fmt.Sprintf(`(
			lower(COALESCE(pr.employee_snapshot->>'full_name', e.full_name)) LIKE lower($%d) ESCAPE '\'
			OR lower(COALESCE(pr.employee_snapshot->>'employee_code', e.employee_code)) LIKE lower($%d) ESCAPE '\'
			OR lower(ps.payslip_number) LIKE lower($%d) ESCAPE '\'
		)`, idx, idx, idx))
		args = append(args, "%"+escapeLike(s)+"%")
		idx++
	}
	whereSQL := strings.Join(where, " AND ")

	var total int
	if err := r.q.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM payslips ps
		JOIN payroll_records pr ON pr.id = ps.payroll_record_id
		JOIN payroll_periods pp ON pp.id = ps.payroll_period_id
		JOIN employees e ON e.id = ps.employee_id
		WHERE `+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []domain.Payslip{}, 0, nil
	}

	args = append(args, page.PerPage, page.Offset())
	rows, err := r.q.Query(ctx, fmt.Sprintf(
		`%s WHERE %s ORDER BY pp.period_code DESC, e.employee_code ASC LIMIT $%d OFFSET $%d`,
		payslipSelect, whereSQL, idx, idx+1), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]domain.Payslip, 0)
	for rows.Next() {
		p, err := scanPayslip(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *p)
	}
	return out, total, rows.Err()
}

func (r *Postgres) GetPayslipByID(ctx context.Context, scope rbac.ResolvedScope, id uuid.UUID) (*domain.Payslip, error) {
	p, err := scanPayslip(r.q.QueryRow(ctx, payslipSelect+` WHERE ps.id = $1`, id))
	if err != nil {
		return nil, err
	}
	// Enforced server-side IDOR guard!
	if scope.Type != rbac.ScopeAll {
		if scope.EmployeeID == nil || p.EmployeeID != *scope.EmployeeID {
			return nil, domain.ErrForbidden
		}
	}
	rec, err := r.GetRecordDetail(ctx, p.PayrollPeriodID, p.PayrollRecordID)
	if err != nil {
		return nil, err
	}
	p.Record = rec
	return p, nil
}

// --- Adjustments / Rapel ---

const adjSelect = `
	SELECT a.id, a.employee_id, e.employee_code, e.full_name, COALESCE(d.name, ''),
	       a.reference_period_id, rp.period_code,
	       a.applied_period_id, ap.period_code,
	       a.adjustment_type, a.is_taxable, ROUND(a.amount)::bigint,
	       a.reason, a.status, a.created_at
	FROM payroll_adjustments a
	JOIN employees e ON e.id = a.employee_id
	LEFT JOIN employee_employments ee ON ee.employee_id = e.id AND ee.is_current
	LEFT JOIN departments d ON d.id = ee.department_id
	LEFT JOIN payroll_periods rp ON rp.id = a.reference_period_id
	LEFT JOIN payroll_periods ap ON ap.id = a.applied_period_id`

func scanAdjustment(row pgx.Row) (*domain.PayrollAdjustment, error) {
	var a domain.PayrollAdjustment
	err := row.Scan(
		&a.ID, &a.EmployeeID, &a.EmployeeCode, &a.EmployeeName, &a.DepartmentName,
		&a.ReferencePeriodID, &a.ReferencePeriodCode,
		&a.AppliedPeriodID, &a.AppliedPeriodCode,
		&a.AdjustmentType, &a.IsTaxable, &a.Amount,
		&a.Reason, &a.Status, &a.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	return &a, err
}

func (r *Postgres) ListAdjustments(ctx context.Context, periodID *uuid.UUID, status string, page httpx.PageRequest) ([]domain.PayrollAdjustment, int, error) {
	where := []string{"1=1"}
	args := []any{}
	idx := 1
	if periodID != nil {
		where = append(where, fmt.Sprintf(`(a.applied_period_id = $%d OR a.reference_period_id = $%d)`, idx, idx))
		args = append(args, *periodID)
		idx++
	}
	if s := strings.ToUpper(strings.TrimSpace(status)); s != "" {
		where = append(where, fmt.Sprintf(`a.status = $%d`, idx))
		args = append(args, s)
		idx++
	}
	whereSQL := strings.Join(where, " AND ")

	var total int
	if err := r.q.QueryRow(ctx, `SELECT COUNT(*) FROM payroll_adjustments a WHERE `+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []domain.PayrollAdjustment{}, 0, nil
	}

	args = append(args, page.PerPage, page.Offset())
	rows, err := r.q.Query(ctx, fmt.Sprintf(
		`%s WHERE %s ORDER BY a.created_at DESC LIMIT $%d OFFSET $%d`,
		adjSelect, whereSQL, idx, idx+1), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]domain.PayrollAdjustment, 0)
	for rows.Next() {
		a, err := scanAdjustment(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *a)
	}
	return out, total, rows.Err()
}

func (r *Postgres) CreateAdjustment(ctx context.Context, actor uuid.UUID, in domain.AdjustmentInput) (*domain.PayrollAdjustment, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return nil, err
	}
	isTaxable := true
	if in.IsTaxable != nil {
		isTaxable = *in.IsTaxable
	}
	_, err = r.q.Exec(ctx, `
		INSERT INTO payroll_adjustments
			(id, employee_id, reference_period_id, applied_period_id, adjustment_type, is_taxable, amount, reason, status, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,'PENDING',$9)`,
		id, in.EmployeeID, in.ReferencePeriodID, in.AppliedPeriodID, in.AdjustmentType, isTaxable, in.Amount, in.Reason, actor)
	if err != nil {
		if isForeignKeyViolation(err) {
			return nil, domain.ErrInvalidReference
		}
		return nil, err
	}
	return scanAdjustment(r.q.QueryRow(ctx, adjSelect+` WHERE a.id = $1`, id))
}

func (r *Postgres) CancelAdjustment(ctx context.Context, id uuid.UUID) (*domain.PayrollAdjustment, error) {
	// Blokir pembatalan jika adjustment ini sudah terhitung dalam periode berstatus VERIFIED, APPROVED, atau LOCKED.
	var inLockedFlow bool
	if err := r.q.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1
			FROM payroll_record_items pri
			JOIN payroll_records pr ON pr.id = pri.payroll_record_id
			JOIN payroll_periods pp ON pp.id = pr.payroll_period_id
			WHERE pri.adjustment_id = $1
			  AND pp.status IN ('VERIFIED','APPROVED','LOCKED')
		)`, id).Scan(&inLockedFlow); err != nil {
		return nil, err
	}
	if inLockedFlow {
		return nil, domain.ErrInvalidTransition
	}

	tag, err := r.q.Exec(ctx, `
		UPDATE payroll_adjustments SET status = 'CANCELLED', updated_at = NOW()
		WHERE id = $1 AND status = 'PENDING'`, id)
	if err != nil {
		if isImmutableViolation(err) {
			return nil, domain.ErrInvalidTransition
		}
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, domain.ErrInvalidTransition
	}
	return scanAdjustment(r.q.QueryRow(ctx, adjSelect+` WHERE a.id = $1`, id))
}
