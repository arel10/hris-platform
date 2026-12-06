package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"hris/internal/attendance/domain"
	"hris/internal/httpx"
	"hris/internal/rbac"
)

const otSelect = `
	SELECT o.id, o.employee_id, e.employee_code, e.full_name, d.name,
	       to_char(o.overtime_date, 'YYYY-MM-DD'), o.day_type,
	       o.planned_start_at, o.planned_end_at, o.planned_minutes,
	       o.approved_minutes, o.calculated_multiplier_hours::float8,
	       o.exceeds_daily_limit, o.exceeds_weekly_limit,
	       o.reason, o.status, o.decided_by, u.full_name, o.decision_notes, o.decided_at,
	       o.created_at, o.updated_at
	FROM overtime_requests o
	JOIN employees e ON e.id = o.employee_id
	LEFT JOIN employee_employments ee ON ee.employee_id = e.id AND ee.is_current = TRUE
	LEFT JOIN departments d ON d.id = ee.department_id
	LEFT JOIN users u ON u.id = o.decided_by`

func scanOvertime(row pgx.Row) (*domain.OvertimeRequest, error) {
	var o domain.OvertimeRequest
	err := row.Scan(
		&o.ID, &o.EmployeeID, &o.EmployeeCode, &o.EmployeeName, &o.DepartmentName,
		&o.OvertimeDate, &o.DayType,
		&o.PlannedStartAt, &o.PlannedEndAt, &o.PlannedMinutes,
		&o.ApprovedMinutes, &o.CalculatedMultiplierHours,
		&o.ExceedsDailyLimit, &o.ExceedsWeeklyLimit,
		&o.Reason, &o.Status, &o.DecidedBy, &o.DecidedByName, &o.DecisionNotes, &o.DecidedAt,
		&o.CreatedAt, &o.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	return &o, err
}

func (r *Postgres) CreateOvertime(ctx context.Context, o *domain.OvertimeRequest) (*domain.OvertimeRequest, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return nil, err
	}
	_, err = r.q.Exec(ctx, `
		INSERT INTO overtime_requests (
			id, employee_id, overtime_date, day_type,
			planned_start_at, planned_end_at, planned_minutes,
			approved_minutes, calculated_multiplier_hours,
			exceeds_daily_limit, exceeds_weekly_limit, reason
		) VALUES ($1,$2,$3::date,$4,$5,$6,$7,$8,$9,$10,$11,$12)`,
		id, o.EmployeeID, o.OvertimeDate, o.DayType,
		o.PlannedStartAt, o.PlannedEndAt, o.PlannedMinutes,
		o.ApprovedMinutes, o.CalculatedMultiplierHours,
		o.ExceedsDailyLimit, o.ExceedsWeeklyLimit, o.Reason)
	if err != nil {
		return nil, err
	}
	return scanOvertime(r.q.QueryRow(ctx, otSelect+` WHERE o.id = $1`, id))
}

func (r *Postgres) ListOvertime(ctx context.Context, scope rbac.ResolvedScope, f domain.OvertimeFilter, p httpx.PageRequest) ([]domain.OvertimeRequest, int, error) {
	where := []string{"1=1"}
	args := []any{}
	add := func(cond string, val any) {
		args = append(args, val)
		where = append(where, fmt.Sprintf(cond, len(args)))
	}

	sCond, sArgs := scopeReadSQL(scope, "o.employee_id", len(args)+1)
	where = append(where, sCond)
	args = append(args, sArgs...)

	if f.Status != "" {
		add("o.status = $%d", f.Status)
	}
	if f.From != "" {
		add("o.overtime_date >= $%d::date", f.From)
	}
	if f.To != "" {
		add("o.overtime_date <= $%d::date", f.To)
	}
	if f.EmployeeID != nil {
		add("o.employee_id = $%d", *f.EmployeeID)
	}

	wSQL := strings.Join(where, " AND ")
	var total int
	if err := r.q.QueryRow(ctx, `SELECT COUNT(*) FROM overtime_requests o WHERE `+wSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	args = append(args, p.PerPage, p.Offset())
	limN, offN := len(args)-1, len(args)
	rows, err := r.q.Query(ctx, otSelect+` WHERE `+wSQL+fmt.Sprintf(` ORDER BY o.overtime_date DESC, o.created_at DESC, o.id DESC LIMIT $%d OFFSET $%d`, limN, offN), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := make([]domain.OvertimeRequest, 0)
	for rows.Next() {
		o, err := scanOvertime(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *o)
	}
	return out, total, rows.Err()
}

func (r *Postgres) GetOvertimeForDecision(ctx context.Context, scope rbac.ResolvedScope, id uuid.UUID) (*domain.OvertimeRequest, error) {
	cond, sArgs := scope.SQLCondition("o.employee_id", 2)
	args := append([]any{id}, sArgs...)
	var lockedID uuid.UUID
	if err := r.q.QueryRow(ctx, `SELECT o.id FROM overtime_requests o WHERE o.id = $1 AND `+cond+` FOR UPDATE`, args...).Scan(&lockedID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return scanOvertime(r.q.QueryRow(ctx, otSelect+` WHERE o.id = $1`, lockedID))
}

func (r *Postgres) GetOvertimeByID(ctx context.Context, id uuid.UUID) (*domain.OvertimeRequest, error) {
	return scanOvertime(r.q.QueryRow(ctx, otSelect+` WHERE o.id = $1`, id))
}

func (r *Postgres) UpdateOvertimeDecision(ctx context.Context, id uuid.UUID, status string, deciderID *uuid.UUID, notes string, approvedMinutes int, multiplierHours float64) (*domain.OvertimeRequest, error) {
	tag, err := r.q.Exec(ctx, `
		UPDATE overtime_requests
		SET status = $2, decided_by = $3, decision_notes = $4,
		    approved_minutes = $5, calculated_multiplier_hours = $6,
		    decided_at = NOW(), updated_at = NOW()
		WHERE id = $1 AND status = 'PENDING'`,
		id, status, deciderID, notes, approvedMinutes, multiplierHours)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, domain.ErrAlreadyDecided
	}
	return scanOvertime(r.q.QueryRow(ctx, otSelect+` WHERE o.id = $1`, id))
}

func (r *Postgres) ListApprovedOvertimeByEmployeeDate(ctx context.Context, employeeID uuid.UUID, date string) ([]domain.OvertimeRequest, error) {
	rows, err := r.q.Query(ctx, otSelect+` WHERE o.employee_id = $1 AND o.overtime_date = $2::date AND o.status = 'APPROVED' ORDER BY o.created_at ASC`, employeeID, date)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.OvertimeRequest, 0)
	for rows.Next() {
		o, err := scanOvertime(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *o)
	}
	return out, rows.Err()
}

func (r *Postgres) ReconcileOvertimeMinutes(ctx context.Context, id uuid.UUID, approvedMinutes int, multiplierHours float64) error {
	_, err := r.q.Exec(ctx, `
		UPDATE overtime_requests
		SET approved_minutes = $2, calculated_multiplier_hours = $3, updated_at = NOW()
		WHERE id = $1 AND status = 'APPROVED'`, id, approvedMinutes, multiplierHours)
	return err
}

func (r *Postgres) SumEmployeeOvertimeMinutes(ctx context.Context, employeeID uuid.UUID, fromDate, toDate string, excludeID *uuid.UUID) (int, error) {
	var total int
	q := `SELECT COALESCE(SUM(CASE WHEN status = 'APPROVED' THEN approved_minutes ELSE planned_minutes END), 0)
		FROM overtime_requests
		WHERE employee_id = $1 AND overtime_date BETWEEN $2::date AND $3::date AND status IN ('PENDING', 'APPROVED')`
	args := []any{employeeID, fromDate, toDate}
	if excludeID != nil {
		q += ` AND id <> $4`
		args = append(args, *excludeID)
	}
	err := r.q.QueryRow(ctx, q, args...).Scan(&total)
	return total, err
}
