package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"hris/internal/httpx"
	"hris/internal/leave/domain"
	"hris/internal/rbac"
)

const leaveReqSelect = `
	SELECT lr.id, lr.employee_id, e.employee_code, e.full_name, COALESCE(d.name, ''),
	       lr.leave_type_id, lt.code, lt.name, lt.attendance_status, lt.deducts_annual_balance, lt.is_paid,
	       to_char(lr.start_date, 'YYYY-MM-DD'), to_char(lr.end_date, 'YYYY-MM-DD'),
	       lr.day_portion, lr.total_working_days::float8, lr.reason,
	       (lr.attachment_key IS NOT NULL AND lr.attachment_key <> '') AS has_attachment,
	       lr.attachment_key, lr.attachment_name, lr.status, lr.parent_request_id, lr.cancellation_reason,
	       lr.created_at, lr.updated_at
	FROM leave_requests lr
	JOIN employees e ON e.id = lr.employee_id
	JOIN leave_types lt ON lt.id = lr.leave_type_id
	LEFT JOIN employee_employments ee ON ee.employee_id = e.id AND ee.is_current = TRUE
	LEFT JOIN departments d ON d.id = ee.department_id
`

func scanLeaveRequest(row pgx.Row) (*domain.LeaveRequest, error) {
	var lr domain.LeaveRequest
	err := row.Scan(
		&lr.ID, &lr.EmployeeID, &lr.EmployeeCode, &lr.EmployeeName, &lr.DepartmentName,
		&lr.LeaveTypeID, &lr.LeaveTypeCode, &lr.LeaveTypeName, &lr.AttendanceStatus, &lr.DeductsAnnual, &lr.IsPaid,
		&lr.StartDate, &lr.EndDate,
		&lr.DayPortion, &lr.TotalWorkingDays, &lr.Reason,
		&lr.HasAttachment, &lr.AttachmentKey, &lr.AttachmentName, &lr.Status, &lr.ParentRequestID, &lr.CancellationReason,
		&lr.CreatedAt, &lr.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &lr, nil
}

func (r *Postgres) HasOverlappingLeave(ctx context.Context, employeeID uuid.UUID, startDate, endDate string, excludeID *uuid.UUID) (bool, error) {
	q := `
		SELECT EXISTS (
			SELECT 1 FROM leave_requests
			WHERE employee_id = $1
			  AND status IN ('PENDING_MANAGER', 'PENDING_HR', 'APPROVED', 'CANCEL_REQUESTED')
			  AND start_date <= $3::date
			  AND end_date >= $2::date`
	args := []any{employeeID, startDate, endDate}
	if excludeID != nil {
		q += ` AND id <> $4`
		args = append(args, *excludeID)
	}
	q += `)`
	var exists bool
	err := r.q.QueryRow(ctx, q, args...).Scan(&exists)
	return exists, err
}

func (r *Postgres) IsEmployeeOnApprovedLeave(ctx context.Context, employeeID uuid.UUID, date string) (bool, error) {
	var exists bool
	err := r.q.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM leave_requests
			WHERE employee_id = $1
			  AND status = 'APPROVED'
			  AND start_date <= $2::date
			  AND end_date >= $2::date
		)`, employeeID, date).Scan(&exists)
	return exists, err
}

func (r *Postgres) CreateLeaveRequest(ctx context.Context, req *domain.LeaveRequest) (*domain.LeaveRequest, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return nil, err
	}
	_, err = r.q.Exec(ctx, `
		INSERT INTO leave_requests (
			id, employee_id, leave_type_id, start_date, end_date, day_portion,
			total_working_days, reason, attachment_key, attachment_name, status, parent_request_id
		) VALUES ($1,$2,$3,$4::date,$5::date,$6,$7,$8,$9,$10,$11,$12)`,
		id, req.EmployeeID, req.LeaveTypeID, req.StartDate, req.EndDate, req.DayPortion,
		domain.Round2(req.TotalWorkingDays), req.Reason, req.AttachmentKey, req.AttachmentName, req.Status, req.ParentRequestID,
	)
	if err != nil {
		return nil, err
	}
	return scanLeaveRequest(r.q.QueryRow(ctx, leaveReqSelect+` WHERE lr.id = $1`, id))
}

func (r *Postgres) GetLeaveRequestByID(ctx context.Context, id uuid.UUID) (*domain.LeaveRequest, error) {
	lr, err := scanLeaveRequest(r.q.QueryRow(ctx, leaveReqSelect+` WHERE lr.id = $1`, id))
	if err != nil {
		return nil, err
	}
	steps, err := r.ListApprovalSteps(ctx, domain.ReqTypeLeave, lr.ID)
	if err != nil {
		return nil, err
	}
	lr.Steps = steps
	return lr, nil
}

func (r *Postgres) GetLeaveRequestByIDForUpdate(ctx context.Context, id uuid.UUID) (*domain.LeaveRequest, error) {
	var lockedID uuid.UUID
	if err := r.q.QueryRow(ctx, `SELECT id FROM leave_requests WHERE id = $1 FOR UPDATE`, id).Scan(&lockedID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return r.GetLeaveRequestByID(ctx, lockedID)
}

func (r *Postgres) GetLeaveRequestByIDScoped(ctx context.Context, scope rbac.ResolvedScope, actorUserID uuid.UUID, id uuid.UUID) (*domain.LeaveRequest, error) {
	sCond, sArgs := scopeReadSQL(scope, "lr.employee_id", 3)
	args := append([]any{id, actorUserID}, sArgs...)
	// Izinkan juga approver/delegatee yang ditugaskan pada approval_steps untuk membaca detail & lampiran pengajuan.
	q := leaveReqSelect + fmt.Sprintf(`
		WHERE lr.id = $1 AND (
			(%s)
			OR EXISTS (
				SELECT 1 FROM approval_steps s
				WHERE s.request_type IN ('LEAVE', 'LEAVE_CANCEL')
				  AND s.request_id = lr.id
				  AND (s.assigned_approver_id = $2 OR s.acted_by_user_id = $2)
			)
		)`, sCond)
	lr, err := scanLeaveRequest(r.q.QueryRow(ctx, q, args...))
	if err != nil {
		return nil, err
	}
	steps, err := r.ListApprovalSteps(ctx, domain.ReqTypeLeave, lr.ID)
	if err != nil {
		return nil, err
	}
	lr.Steps = steps
	return lr, nil
}

func (r *Postgres) ListLeaveRequests(ctx context.Context, scope rbac.ResolvedScope, actorUserID uuid.UUID, f domain.LeaveRequestFilter, p httpx.PageRequest) ([]domain.LeaveRequest, int, error) {
	sCond, sArgs := scopeReadSQL(scope, "lr.employee_id", 2)
	args := append([]any{actorUserID}, sArgs...)
	where := []string{fmt.Sprintf(`(
		(%s)
		OR EXISTS (
			SELECT 1 FROM approval_steps s
			WHERE s.request_type IN ('LEAVE', 'LEAVE_CANCEL')
			  AND s.request_id = lr.id
			  AND (s.assigned_approver_id = $1 OR s.acted_by_user_id = $1)
		)
	)`, sCond)}

	if f.Year > 0 {
		args = append(args, f.Year)
		where = append(where, fmt.Sprintf("EXTRACT(YEAR FROM lr.start_date) = $%d", len(args)))
	}
	if f.Status != "" {
		args = append(args, f.Status)
		where = append(where, fmt.Sprintf("lr.status = $%d", len(args)))
	}
	if f.LeaveTypeID != nil {
		args = append(args, *f.LeaveTypeID)
		where = append(where, fmt.Sprintf("lr.leave_type_id = $%d", len(args)))
	}
	if f.EmployeeID != nil {
		args = append(args, *f.EmployeeID)
		where = append(where, fmt.Sprintf("lr.employee_id = $%d", len(args)))
	}
	if q := strings.TrimSpace(f.Search); q != "" {
		args = append(args, "%"+escapeLike(q)+"%")
		n := len(args)
		where = append(where, fmt.Sprintf(`(e.full_name ILIKE $%d ESCAPE '\' OR e.employee_code ILIKE $%d ESCAPE '\' OR lt.name ILIKE $%d ESCAPE '\')`, n, n, n))
	}

	whereSQL := ` WHERE ` + strings.Join(where, " AND ")
	var total int
	if err := r.q.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM leave_requests lr
		JOIN employees e ON e.id = lr.employee_id
		JOIN leave_types lt ON lt.id = lr.leave_type_id`+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	args = append(args, p.PerPage, p.Offset())
	limN, offN := len(args)-1, len(args)
	rows, err := r.q.Query(ctx, leaveReqSelect+whereSQL+fmt.Sprintf(` ORDER BY lr.created_at DESC, lr.id DESC LIMIT $%d OFFSET $%d`, limN, offN), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := make([]domain.LeaveRequest, 0)
	ids := make([]uuid.UUID, 0)
	for rows.Next() {
		lr, err := scanLeaveRequest(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *lr)
		ids = append(ids, lr.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if len(ids) > 0 {
		stepMap, err := r.listApprovalStepsBatch(ctx, domain.ReqTypeLeave, ids)
		if err != nil {
			return nil, 0, err
		}
		for i := range out {
			out[i].Steps = stepMap[out[i].ID]
		}
	}
	return out, total, nil
}

func (r *Postgres) UpdateLeaveRequestStatus(ctx context.Context, id uuid.UUID, status, cancelReason string) (*domain.LeaveRequest, error) {
	_, err := r.q.Exec(ctx, `
		UPDATE leave_requests SET
			status = $2,
			cancellation_reason = CASE WHEN $3 <> '' THEN $3 ELSE cancellation_reason END,
			updated_at = NOW()
		WHERE id = $1`, id, status, cancelReason)
	if err != nil {
		return nil, err
	}
	return r.GetLeaveRequestByID(ctx, id)
}

func (r *Postgres) UpdateLeaveRequestStatusIf(ctx context.Context, id uuid.UUID, expectedStatus, newStatus, cancelReason string) (*domain.LeaveRequest, error) {
	tag, err := r.q.Exec(ctx, `
		UPDATE leave_requests SET
			status = $3,
			cancellation_reason = CASE WHEN $4 <> '' THEN $4 ELSE cancellation_reason END,
			updated_at = NOW()
		WHERE id = $1 AND status = $2`, id, expectedStatus, newStatus, cancelReason)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, domain.ErrAlreadyDecided
	}
	return r.GetLeaveRequestByID(ctx, id)
}

// --- Approval Steps ---

const stepSelect = `
	SELECT s.id, s.request_type, s.request_id, s.step_order, s.approver_role,
	       s.assigned_approver_id, COALESCE(au.full_name, ''),
	       s.original_approver_id, COALESCE(ou.full_name, ''),
	       s.acted_by_user_id, COALESCE(act.full_name, ''),
	       s.is_delegated, s.is_escalated, s.decision, s.notes, s.sla_due_at, s.acted_at, s.created_at
	FROM approval_steps s
	LEFT JOIN users au ON au.id = s.assigned_approver_id
	LEFT JOIN users ou ON ou.id = s.original_approver_id
	LEFT JOIN users act ON act.id = s.acted_by_user_id
`

func scanStep(row pgx.Row) (*domain.ApprovalStep, error) {
	var st domain.ApprovalStep
	err := row.Scan(
		&st.ID, &st.RequestType, &st.RequestID, &st.StepOrder, &st.ApproverRole,
		&st.AssignedApproverID, &st.AssignedApproverName,
		&st.OriginalApproverID, &st.OriginalApproverName,
		&st.ActedByUserID, &st.ActedByName,
		&st.IsDelegated, &st.IsEscalated, &st.Decision, &st.Notes, &st.SLADueAt, &st.ActedAt, &st.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &st, nil
}

func (r *Postgres) CreateApprovalStep(ctx context.Context, step *domain.ApprovalStep) (*domain.ApprovalStep, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return nil, err
	}
	_, err = r.q.Exec(ctx, `
		INSERT INTO approval_steps (
			id, request_type, request_id, step_order, approver_role,
			assigned_approver_id, original_approver_id, acted_by_user_id,
			is_delegated, is_escalated, decision, notes, sla_due_at, acted_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`,
		id, step.RequestType, step.RequestID, step.StepOrder, step.ApproverRole,
		step.AssignedApproverID, step.OriginalApproverID, step.ActedByUserID,
		step.IsDelegated, step.IsEscalated, step.Decision, step.Notes, step.SLADueAt, step.ActedAt,
	)
	if err != nil {
		return nil, err
	}
	return scanStep(r.q.QueryRow(ctx, stepSelect+` WHERE s.id = $1`, id))
}

func (r *Postgres) ListApprovalSteps(ctx context.Context, requestType string, requestID uuid.UUID) ([]domain.ApprovalStep, error) {
	rows, err := r.q.Query(ctx, stepSelect+` WHERE s.request_type = $1 AND s.request_id = $2 ORDER BY s.step_order ASC`, requestType, requestID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.ApprovalStep, 0)
	for rows.Next() {
		st, err := scanStep(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *st)
	}
	return out, rows.Err()
}

func (r *Postgres) listApprovalStepsBatch(ctx context.Context, requestType string, requestIDs []uuid.UUID) (map[uuid.UUID][]domain.ApprovalStep, error) {
	rows, err := r.q.Query(ctx, stepSelect+` WHERE s.request_type = $1 AND s.request_id = ANY($2) ORDER BY s.request_id, s.step_order ASC`, requestType, requestIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[uuid.UUID][]domain.ApprovalStep, len(requestIDs))
	for rows.Next() {
		st, err := scanStep(rows)
		if err != nil {
			return nil, err
		}
		out[st.RequestID] = append(out[st.RequestID], *st)
	}
	return out, rows.Err()
}

func (r *Postgres) GetPendingStep(ctx context.Context, requestType string, requestID uuid.UUID) (*domain.ApprovalStep, error) {
	return scanStep(r.q.QueryRow(ctx, stepSelect+`
		WHERE s.request_type = $1 AND s.request_id = $2 AND s.decision = 'PENDING'
		ORDER BY s.step_order ASC LIMIT 1`, requestType, requestID))
}

func (r *Postgres) UpdateApprovalStepDecision(ctx context.Context, stepID uuid.UUID, decision string, actedBy *uuid.UUID, notes string, escalated bool) error {
	tag, err := r.q.Exec(ctx, `
		UPDATE approval_steps SET
			decision = $2,
			acted_by_user_id = $3,
			notes = CASE WHEN $4 <> '' THEN $4 ELSE notes END,
			is_escalated = is_escalated OR $5,
			acted_at = NOW()
		WHERE id = $1 AND decision = 'PENDING'`, stepID, decision, actedBy, notes, escalated)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrAlreadyDecided
	}
	return nil
}

// MarkAndListSLAReminders menandai & mengembalikan step MANAGER yang tersisa <= threshold sebelum SLA (untuk pengingat 24 jam).
func (r *Postgres) MarkAndListSLAReminders(ctx context.Context, now time.Time, threshold time.Duration) ([]domain.ReminderStepNotice, error) {
	cutoff := now.Add(threshold)
	rows, err := r.q.Query(ctx, `
		WITH marked AS (
			UPDATE approval_steps s
			SET reminder_sent_at = $1
			FROM leave_requests lr
			WHERE s.request_type = 'LEAVE'
			  AND s.request_id = lr.id
			  AND s.approver_role = 'MANAGER'
			  AND s.decision = 'PENDING'
			  AND s.reminder_sent_at IS NULL
			  AND s.sla_due_at IS NOT NULL
			  AND s.sla_due_at > $1
			  AND s.sla_due_at <= $2
			  AND lr.status = 'PENDING_MANAGER'
			RETURNING s.request_id, s.assigned_approver_id, s.sla_due_at
		)
		SELECT m.request_id, e.full_name, lt.name,
		       to_char(lr.start_date, 'YYYY-MM-DD'), to_char(lr.end_date, 'YYYY-MM-DD'),
		       COALESCE(au.email, ''), COALESCE(au.full_name, ''), m.sla_due_at
		FROM marked m
		JOIN leave_requests lr ON lr.id = m.request_id
		JOIN employees e ON e.id = lr.employee_id
		JOIN leave_types lt ON lt.id = lr.leave_type_id
		LEFT JOIN users au ON au.id = m.assigned_approver_id`, now, cutoff)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.ReminderStepNotice, 0)
	for rows.Next() {
		var n domain.ReminderStepNotice
		if err := rows.Scan(&n.RequestID, &n.EmployeeName, &n.LeaveTypeName, &n.StartDate, &n.EndDate, &n.ApproverEmail, &n.ApproverName, &n.SLADueAt); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// EscalateOverdueManagerSteps mengeskalasi step Level 1 (MANAGER) yang melewati SLA 48 jam kerja ke HR.
func (r *Postgres) EscalateOverdueManagerSteps(ctx context.Context, now time.Time) ([]domain.EscalatedStepNotice, error) {
	rows, err := r.q.Query(ctx, `
		WITH escalated AS (
			UPDATE approval_steps s
			SET decision = 'SKIPPED',
			    is_escalated = TRUE,
			    notes = 'Eskalasi otomatis ke HR karena melewati batas SLA 48 jam kerja',
			    acted_at = $1
			FROM leave_requests lr
			WHERE s.request_type = 'LEAVE'
			  AND s.request_id = lr.id
			  AND s.approver_role = 'MANAGER'
			  AND s.decision = 'PENDING'
			  AND s.sla_due_at IS NOT NULL
			  AND s.sla_due_at <= $1
			  AND lr.status = 'PENDING_MANAGER'
			RETURNING s.request_id, COALESCE(s.original_approver_id, s.assigned_approver_id) AS mgr_user_id
		),
		upd_hr_step AS (
			UPDATE approval_steps s2
			SET is_escalated = TRUE
			FROM escalated es
			WHERE s2.request_type = 'LEAVE'
			  AND s2.request_id = es.request_id
			  AND s2.approver_role = 'HR'
			  AND s2.decision = 'PENDING'
		),
		upd_req AS (
			UPDATE leave_requests lr
			SET status = 'PENDING_HR', updated_at = NOW()
			FROM escalated es
			WHERE lr.id = es.request_id
			RETURNING lr.id, lr.employee_id, lr.leave_type_id,
			          to_char(lr.start_date, 'YYYY-MM-DD') AS start_date,
			          to_char(lr.end_date, 'YYYY-MM-DD') AS end_date
		)
		SELECT u.id, e.full_name, lt.name, u.start_date, u.end_date,
		       COALESCE(mu.email, ''), COALESCE(mu.full_name, '')
		FROM upd_req u
		JOIN escalated es ON es.request_id = u.id
		JOIN employees e ON e.id = u.employee_id
		JOIN leave_types lt ON lt.id = u.leave_type_id
		LEFT JOIN users mu ON mu.id = es.mgr_user_id`, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.EscalatedStepNotice, 0)
	for rows.Next() {
		var n domain.EscalatedStepNotice
		if err := rows.Scan(&n.RequestID, &n.EmployeeName, &n.LeaveTypeName, &n.StartDate, &n.EndDate, &n.ManagerEmail, &n.ManagerName); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// --- Sinkronisasi ke attendance_records ---

func (r *Postgres) SyncApprovedLeaveAttendance(ctx context.Context, employeeID uuid.UUID, dates []string, status, note string) error {
	for _, d := range dates {
		id, err := uuid.NewV7()
		if err != nil {
			return err
		}
		// Jangan timpa record yang sudah memiliki check-in aktual; bila belum ada atau belum check-in, sinkronkan status cuti.
		_, err = r.q.Exec(ctx, `
			INSERT INTO attendance_records (
				id, employee_id, attendance_date, work_mode, status, requires_review, review_notes
			) VALUES ($1, $2, $3::date, 'OFFICE', $4, FALSE, $5)
			ON CONFLICT (employee_id, attendance_date) DO UPDATE SET
				status = CASE WHEN attendance_records.check_in_at IS NULL THEN EXCLUDED.status ELSE attendance_records.status END,
				review_notes = CASE WHEN attendance_records.check_in_at IS NULL THEN EXCLUDED.review_notes ELSE attendance_records.review_notes END,
				requires_review = CASE WHEN attendance_records.check_in_at IS NULL THEN FALSE ELSE attendance_records.requires_review END,
				updated_at = NOW()`,
			id, employeeID, d, status, note)
		if err != nil {
			return err
		}
	}
	return nil
}

func (r *Postgres) ClearSyncedLeaveAttendance(ctx context.Context, employeeID uuid.UUID, dates []string) error {
	if len(dates) == 0 {
		return nil
	}
	_, err := r.q.Exec(ctx, `
		DELETE FROM attendance_records
		WHERE employee_id = $1
		  AND to_char(attendance_date, 'YYYY-MM-DD') = ANY($2)
		  AND check_in_at IS NULL
		  AND check_out_at IS NULL
		  AND status IN ('LEAVE', 'SICK', 'PERMIT')`, employeeID, dates)
	return err
}
