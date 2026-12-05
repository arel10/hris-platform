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

const corrSelect = `
	SELECT c.id, c.employee_id, e.employee_code, e.full_name, d.name,
	       c.attendance_record_id, to_char(c.attendance_date, 'YYYY-MM-DD'),
	       c.requested_check_in, c.requested_check_out,
	       c.reason, c.attachment_key, c.attachment_name, c.status,
	       c.decided_by, u.full_name, c.decision_notes, c.decided_at,
	       c.created_at, c.updated_at
	FROM attendance_corrections c
	JOIN employees e ON e.id = c.employee_id
	LEFT JOIN employee_employments ee ON ee.employee_id = e.id AND ee.is_current = TRUE
	LEFT JOIN departments d ON d.id = ee.department_id
	LEFT JOIN users u ON u.id = c.decided_by`

func scanCorrection(row pgx.Row) (*domain.AttendanceCorrection, error) {
	var c domain.AttendanceCorrection
	err := row.Scan(
		&c.ID, &c.EmployeeID, &c.EmployeeCode, &c.EmployeeName, &c.DepartmentName,
		&c.AttendanceRecordID, &c.AttendanceDate,
		&c.RequestedCheckIn, &c.RequestedCheckOut,
		&c.Reason, &c.AttachmentKey, &c.AttachmentName, &c.Status,
		&c.DecidedBy, &c.DecidedByName, &c.DecisionNotes, &c.DecidedAt,
		&c.CreatedAt, &c.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	c.HasAttachment = c.AttachmentKey != nil && *c.AttachmentKey != ""
	return &c, nil
}

func (r *Postgres) CreateCorrection(ctx context.Context, c *domain.AttendanceCorrection) (*domain.AttendanceCorrection, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return nil, err
	}
	_, err = r.q.Exec(ctx, `
		INSERT INTO attendance_corrections (
			id, employee_id, attendance_record_id, attendance_date,
			requested_check_in, requested_check_out, reason, attachment_key, attachment_name
		) VALUES ($1,$2,$3,$4::date,$5,$6,$7,$8,$9)`,
		id, c.EmployeeID, c.AttendanceRecordID, c.AttendanceDate,
		c.RequestedCheckIn, c.RequestedCheckOut, c.Reason, c.AttachmentKey, c.AttachmentName)
	if err != nil {
		return nil, err
	}
	return scanCorrection(r.q.QueryRow(ctx, corrSelect+` WHERE c.id = $1`, id))
}

func (r *Postgres) ListCorrections(ctx context.Context, scope rbac.ResolvedScope, f domain.CorrectionFilter, p httpx.PageRequest) ([]domain.AttendanceCorrection, int, error) {
	where := []string{"1=1"}
	args := []any{}
	add := func(cond string, val any) {
		args = append(args, val)
		where = append(where, fmt.Sprintf(cond, len(args)))
	}

	sCond, sArgs := scopeReadSQL(scope, "c.employee_id", len(args)+1)
	where = append(where, sCond)
	args = append(args, sArgs...)

	if f.Status != "" {
		add("c.status = $%d", f.Status)
	}
	if f.From != "" {
		add("c.attendance_date >= $%d::date", f.From)
	}
	if f.To != "" {
		add("c.attendance_date <= $%d::date", f.To)
	}
	if f.EmployeeID != nil {
		add("c.employee_id = $%d", *f.EmployeeID)
	}

	wSQL := strings.Join(where, " AND ")
	var total int
	if err := r.q.QueryRow(ctx, `SELECT COUNT(*) FROM attendance_corrections c WHERE `+wSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	args = append(args, p.PerPage, p.Offset())
	limN, offN := len(args)-1, len(args)
	rows, err := r.q.Query(ctx, corrSelect+` WHERE `+wSQL+fmt.Sprintf(` ORDER BY c.created_at DESC, c.id DESC LIMIT $%d OFFSET $%d`, limN, offN), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := make([]domain.AttendanceCorrection, 0)
	for rows.Next() {
		c, err := scanCorrection(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *c)
	}
	return out, total, rows.Err()
}

// GetCorrectionForDecision mengunci baris (FOR UPDATE) dengan scope approval murni (tanpa SELF) untuk mencegah race & self-approval.
func (r *Postgres) GetCorrectionForDecision(ctx context.Context, scope rbac.ResolvedScope, id uuid.UUID) (*domain.AttendanceCorrection, error) {
	cond, sArgs := scope.SQLCondition("c.employee_id", 2)
	args := append([]any{id}, sArgs...)
	// Kunci baris target terlebih dahulu untuk mencegah concurrent decision race.
	var lockedID uuid.UUID
	if err := r.q.QueryRow(ctx, `SELECT c.id FROM attendance_corrections c WHERE c.id = $1 AND `+cond+` FOR UPDATE`, args...).Scan(&lockedID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return scanCorrection(r.q.QueryRow(ctx, corrSelect+` WHERE c.id = $1`, lockedID))
}

func (r *Postgres) GetCorrectionByID(ctx context.Context, id uuid.UUID) (*domain.AttendanceCorrection, error) {
	return scanCorrection(r.q.QueryRow(ctx, corrSelect+` WHERE c.id = $1`, id))
}

func (r *Postgres) UpdateCorrectionDecision(ctx context.Context, id uuid.UUID, status string, deciderID *uuid.UUID, notes string) (*domain.AttendanceCorrection, error) {
	tag, err := r.q.Exec(ctx, `
		UPDATE attendance_corrections
		SET status = $2, decided_by = $3, decision_notes = $4, decided_at = NOW(), updated_at = NOW()
		WHERE id = $1 AND status = 'PENDING'`, id, status, deciderID, notes)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, domain.ErrAlreadyDecided
	}
	return scanCorrection(r.q.QueryRow(ctx, corrSelect+` WHERE c.id = $1`, id))
}
