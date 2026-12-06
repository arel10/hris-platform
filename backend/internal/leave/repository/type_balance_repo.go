package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"hris/internal/leave/domain"
	"hris/internal/rbac"
)

const leaveTypeCols = `
	id, code, name, description, default_annual_quota::float8, deducts_annual_balance,
	is_paid, requires_attachment, attachment_after_days, allow_half_day, count_calendar_days,
	min_tenure_months, prorata_enabled, attendance_status, is_active, created_at, updated_at`

func scanLeaveType(row pgx.Row) (*domain.LeaveType, error) {
	var lt domain.LeaveType
	err := row.Scan(
		&lt.ID, &lt.Code, &lt.Name, &lt.Description, &lt.DefaultAnnualQuota, &lt.DeductsAnnualBalance,
		&lt.IsPaid, &lt.RequiresAttachment, &lt.AttachmentAfterDays, &lt.AllowHalfDay, &lt.CountCalendarDays,
		&lt.MinTenureMonths, &lt.ProrataEnabled, &lt.AttendanceStatus, &lt.IsActive, &lt.CreatedAt, &lt.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &lt, nil
}

func (r *Postgres) ListLeaveTypes(ctx context.Context, includeInactive bool) ([]domain.LeaveType, error) {
	q := `SELECT ` + leaveTypeCols + ` FROM leave_types`
	if !includeInactive {
		q += ` WHERE is_active = TRUE`
	}
	q += ` ORDER BY CASE WHEN code = 'ANNUAL' THEN 0 WHEN code = 'SICK' THEN 1 ELSE 2 END, name ASC`
	rows, err := r.q.Query(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.LeaveType, 0)
	for rows.Next() {
		lt, err := scanLeaveType(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *lt)
	}
	return out, rows.Err()
}

func (r *Postgres) GetLeaveTypeByID(ctx context.Context, id uuid.UUID) (*domain.LeaveType, error) {
	return scanLeaveType(r.q.QueryRow(ctx, `SELECT `+leaveTypeCols+` FROM leave_types WHERE id = $1`, id))
}

func (r *Postgres) GetLeaveTypeByCode(ctx context.Context, code string) (*domain.LeaveType, error) {
	return scanLeaveType(r.q.QueryRow(ctx, `SELECT `+leaveTypeCols+` FROM leave_types WHERE code = $1`, code))
}

func (r *Postgres) CreateLeaveType(ctx context.Context, in domain.LeaveTypeInput) (*domain.LeaveType, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return nil, err
	}
	isActive := true
	if in.IsActive != nil {
		isActive = *in.IsActive
	}
	lt, err := scanLeaveType(r.q.QueryRow(ctx, `
		INSERT INTO leave_types (
			id, code, name, description, default_annual_quota, deducts_annual_balance,
			is_paid, requires_attachment, attachment_after_days, allow_half_day, count_calendar_days,
			min_tenure_months, prorata_enabled, attendance_status, is_active
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)
		RETURNING `+leaveTypeCols,
		id, in.Code, in.Name, in.Description, in.DefaultAnnualQuota, in.DeductsAnnualBalance,
		in.IsPaid, in.RequiresAttachment, in.AttachmentAfterDays, in.AllowHalfDay, in.CountCalendarDays,
		in.MinTenureMonths, in.ProrataEnabled, in.AttendanceStatus, isActive,
	))
	if isUniqueViolation(err) {
		return nil, domain.ErrDuplicate
	}
	return lt, err
}

func (r *Postgres) UpdateLeaveType(ctx context.Context, id uuid.UUID, in domain.LeaveTypeInput) (*domain.LeaveType, error) {
	lt, err := scanLeaveType(r.q.QueryRow(ctx, `
		UPDATE leave_types SET
			name = $2,
			description = $3,
			default_annual_quota = $4,
			deducts_annual_balance = $5,
			is_paid = $6,
			requires_attachment = $7,
			attachment_after_days = $8,
			allow_half_day = $9,
			count_calendar_days = $10,
			min_tenure_months = $11,
			prorata_enabled = $12,
			attendance_status = $13,
			is_active = COALESCE($14, is_active),
			updated_at = NOW()
		WHERE id = $1
		RETURNING `+leaveTypeCols,
		id, in.Name, in.Description, in.DefaultAnnualQuota, in.DeductsAnnualBalance,
		in.IsPaid, in.RequiresAttachment, in.AttachmentAfterDays, in.AllowHalfDay, in.CountCalendarDays,
		in.MinTenureMonths, in.ProrataEnabled, in.AttendanceStatus, in.IsActive,
	))
	if isUniqueViolation(err) {
		return nil, domain.ErrDuplicate
	}
	return lt, err
}

const balanceSelect = `
	SELECT lb.id, lb.employee_id, e.employee_code, e.full_name, COALESCE(d.name, ''),
	       lb.leave_type_id, lt.code, lt.name, lb.year,
	       lb.entitled_days::float8, lb.used_days::float8, lb.pending_days::float8, lb.expired_days::float8,
	       GREATEST(0, lb.entitled_days - lb.used_days - lb.pending_days - lb.expired_days)::float8,
	       lb.updated_at
	FROM leave_balances lb
	JOIN employees e ON e.id = lb.employee_id
	JOIN leave_types lt ON lt.id = lb.leave_type_id
	LEFT JOIN employee_employments ee ON ee.employee_id = e.id AND ee.is_current = TRUE
	LEFT JOIN departments d ON d.id = ee.department_id
`

func scanBalance(row pgx.Row) (*domain.LeaveBalance, error) {
	var b domain.LeaveBalance
	err := row.Scan(
		&b.ID, &b.EmployeeID, &b.EmployeeCode, &b.EmployeeName, &b.DepartmentName,
		&b.LeaveTypeID, &b.LeaveTypeCode, &b.LeaveTypeName, &b.Year,
		&b.EntitledDays, &b.UsedDays, &b.PendingDays, &b.ExpiredDays, &b.RemainingDays, &b.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &b, nil
}

// GetOrCreateBalanceForUpdate memastikan baris leave_balances ada, menguncinya dengan FOR UPDATE,
// dan menulis entri ACCRUAL pertama kali ke leave_balance_ledger bila baris baru dibuat.
func (r *Postgres) GetOrCreateBalanceForUpdate(
	ctx context.Context, employeeID, leaveTypeID uuid.UUID, year int, initialEntitled float64, createdBy *uuid.UUID, notes string,
) (*domain.LeaveBalance, error) {
	newID, err := uuid.NewV7()
	if err != nil {
		return nil, err
	}
	var insertedID uuid.UUID
	insErr := r.q.QueryRow(ctx, `
		INSERT INTO leave_balances (id, employee_id, leave_type_id, year, entitled_days)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (employee_id, leave_type_id, year) DO NOTHING
		RETURNING id`,
		newID, employeeID, leaveTypeID, year, domain.Round2(initialEntitled),
	).Scan(&insertedID)
	if insErr != nil && !errors.Is(insErr, pgx.ErrNoRows) {
		return nil, insErr
	}
	if insErr == nil && initialEntitled > 0 {
		if _, err := r.AppendLedger(ctx, insertedID, nil, nil, domain.LedgerAccrual, domain.Round2(initialEntitled), notes, createdBy); err != nil {
			return nil, err
		}
	}

	// Kunci baris leave_balances agar mutasi paralel aman dari race condition.
	var lockID uuid.UUID
	if err := r.q.QueryRow(ctx, `
		SELECT id FROM leave_balances
		WHERE employee_id = $1 AND leave_type_id = $2 AND year = $3
		FOR UPDATE`, employeeID, leaveTypeID, year).Scan(&lockID); err != nil {
		return nil, err
	}
	return scanBalance(r.q.QueryRow(ctx, balanceSelect+` WHERE lb.id = $1`, lockID))
}

func (r *Postgres) GetBalanceByIDScoped(ctx context.Context, scope rbac.ResolvedScope, id uuid.UUID) (*domain.LeaveBalance, error) {
	sCond, sArgs := scopeReadSQL(scope, "lb.employee_id", 2)
	args := append([]any{id}, sArgs...)
	return scanBalance(r.q.QueryRow(ctx, balanceSelect+` WHERE lb.id = $1 AND `+sCond, args...))
}

func (r *Postgres) UpdateBalanceTotals(ctx context.Context, id uuid.UUID, entitled, used, pending, expired float64) (*domain.LeaveBalance, error) {
	_, err := r.q.Exec(ctx, `
		UPDATE leave_balances SET
			entitled_days = $2,
			used_days = $3,
			pending_days = $4,
			expired_days = $5,
			updated_at = NOW()
		WHERE id = $1`,
		id, domain.Round2(entitled), domain.Round2(used), domain.Round2(pending), domain.Round2(expired),
	)
	if err != nil {
		return nil, err
	}
	return scanBalance(r.q.QueryRow(ctx, balanceSelect+` WHERE lb.id = $1`, id))
}

func (r *Postgres) AppendLedger(
	ctx context.Context, balanceID uuid.UUID, requestID, holidayID *uuid.UUID, entryType string, deltaDays float64, notes string, createdBy *uuid.UUID,
) (*domain.LeaveLedgerEntry, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return nil, err
	}
	var out domain.LeaveLedgerEntry
	err = r.q.QueryRow(ctx, `
		INSERT INTO leave_balance_ledger (id, leave_balance_id, leave_request_id, holiday_id, entry_type, delta_days, notes, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
		RETURNING id, leave_balance_id, leave_request_id, holiday_id, entry_type, delta_days::float8, notes, created_by, created_at`,
		id, balanceID, requestID, holidayID, entryType, domain.Round2(deltaDays), notes, createdBy,
	).Scan(&out.ID, &out.LeaveBalanceID, &out.LeaveRequestID, &out.HolidayID, &out.EntryType, &out.DeltaDays, &out.Notes, &out.CreatedBy, &out.CreatedAt)
	if isUniqueViolation(err) {
		return nil, domain.ErrDuplicate
	}
	if err != nil {
		return nil, err
	}
	return &out, nil
}

func (r *Postgres) HasJointLeaveLedger(ctx context.Context, balanceID, holidayID uuid.UUID) (bool, error) {
	var exists bool
	err := r.q.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM leave_balance_ledger
			WHERE leave_balance_id = $1 AND holiday_id = $2 AND entry_type = 'JOINT_LEAVE'
		)`, balanceID, holidayID).Scan(&exists)
	return exists, err
}

func (r *Postgres) HasManualOrAccrualLedger(ctx context.Context, balanceID uuid.UUID) (bool, error) {
	var exists bool
	err := r.q.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM leave_balance_ledger
			WHERE leave_balance_id = $1 AND entry_type IN ('ACCRUAL', 'MANUAL_ADJUSTMENT', 'EXPIRED')
		)`, balanceID).Scan(&exists)
	return exists, err
}

func (r *Postgres) ListMissingBalanceEmployees(
	ctx context.Context, scope rbac.ResolvedScope, employeeID *uuid.UUID, leaveTypeID uuid.UUID, year int,
) ([]domain.EmployeeContext, error) {
	where := []string{`e.employment_status IN ('ACTIVE', 'PROBATION', 'ON_LEAVE')`, `lb.id IS NULL`}
	args := []any{leaveTypeID, year}
	sCond, sArgs := scopeReadSQL(scope, "e.id", len(args)+1)
	where = append(where, sCond)
	args = append(args, sArgs...)
	if employeeID != nil {
		args = append(args, *employeeID)
		where = append(where, fmt.Sprintf("e.id = $%d", len(args)))
	}

	rows, err := r.q.Query(ctx, empContextSelect+`
		LEFT JOIN leave_balances lb ON lb.employee_id = e.id AND lb.leave_type_id = $1 AND lb.year = $2
		WHERE `+strings.Join(where, " AND ")+`
		ORDER BY e.employee_code ASC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.EmployeeContext, 0)
	for rows.Next() {
		var e domain.EmployeeContext
		if err := rows.Scan(
			&e.EmployeeID, &e.UserID, &e.Email, &e.EmployeeCode, &e.FullName, &e.JoinDate, &e.Status,
			&e.DepartmentID, &e.DepartmentName, &e.OfficeTimezone,
			&e.ManagerEmployeeID, &e.ManagerUserID, &e.ManagerName, &e.ManagerEmail, &e.ManagerStatus,
		); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (r *Postgres) HasPendingBalanceInYear(ctx context.Context, year int) (bool, error) {
	var exists bool
	err := r.q.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM leave_balances lb
			JOIN leave_types lt ON lt.id = lb.leave_type_id
			WHERE lb.year = $1 AND lt.deducts_annual_balance = TRUE AND lb.pending_days > 0
		)`, year).Scan(&exists)
	return exists, err
}

func (r *Postgres) ListBalances(ctx context.Context, scope rbac.ResolvedScope, f domain.BalanceFilter) ([]domain.LeaveBalance, error) {
	where := []string{"lb.year = $1"}
	args := []any{f.Year}

	sCond, sArgs := scopeReadSQL(scope, "lb.employee_id", len(args)+1)
	where = append(where, sCond)
	args = append(args, sArgs...)

	if f.EmployeeID != nil {
		args = append(args, *f.EmployeeID)
		where = append(where, fmt.Sprintf("lb.employee_id = $%d", len(args)))
	}
	if f.DepartmentID != nil {
		args = append(args, *f.DepartmentID)
		where = append(where, fmt.Sprintf("ee.department_id = $%d", len(args)))
	}
	if q := strings.TrimSpace(f.Search); q != "" {
		args = append(args, "%"+escapeLike(q)+"%")
		n := len(args)
		where = append(where, fmt.Sprintf(`(e.full_name ILIKE $%d ESCAPE '\' OR e.employee_code ILIKE $%d ESCAPE '\')`, n, n))
	}

	rows, err := r.q.Query(ctx, balanceSelect+` WHERE `+strings.Join(where, " AND ")+` ORDER BY e.employee_code ASC, lt.code ASC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.LeaveBalance, 0)
	for rows.Next() {
		b, err := scanBalance(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *b)
	}
	return out, rows.Err()
}

func (r *Postgres) ListLedgerByBalance(ctx context.Context, balanceID uuid.UUID) ([]domain.LeaveLedgerEntry, error) {
	rows, err := r.q.Query(ctx, `
		SELECT l.id, l.leave_balance_id, l.leave_request_id, l.holiday_id, l.entry_type,
		       l.delta_days::float8, l.notes, l.created_by, COALESCE(u.full_name, 'Sistem'), l.created_at
		FROM leave_balance_ledger l
		LEFT JOIN users u ON u.id = l.created_by
		WHERE l.leave_balance_id = $1
		ORDER BY l.created_at DESC, l.id DESC`, balanceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.LeaveLedgerEntry, 0)
	for rows.Next() {
		var e domain.LeaveLedgerEntry
		if err := rows.Scan(&e.ID, &e.LeaveBalanceID, &e.LeaveRequestID, &e.HolidayID, &e.EntryType,
			&e.DeltaDays, &e.Notes, &e.CreatedBy, &e.CreatedByName, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (r *Postgres) ListBalancesToExpire(ctx context.Context, year int) ([]domain.LeaveBalance, error) {
	rows, err := r.q.Query(ctx, balanceSelect+`
		WHERE lb.year = $1
		  AND lt.deducts_annual_balance = TRUE
		  AND (lb.entitled_days - lb.used_days - lb.pending_days - lb.expired_days) > 0
		ORDER BY lb.id ASC`, year)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.LeaveBalance, 0)
	for rows.Next() {
		b, err := scanBalance(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *b)
	}
	return out, rows.Err()
}
