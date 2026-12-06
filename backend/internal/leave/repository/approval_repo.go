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

// --- Approval Delegations ---

const delegationSelect = `
	SELECT ad.id,
	       ad.delegator_employee_id, d1.employee_code, d1.full_name,
	       ad.delegatee_employee_id, d2.employee_code, d2.full_name, d2.user_id, COALESCE(u2.email, ''),
	       to_char(ad.start_date, 'YYYY-MM-DD'), to_char(ad.end_date, 'YYYY-MM-DD'),
	       ad.reason, ad.is_active, ad.created_at
	FROM approval_delegations ad
	JOIN employees d1 ON d1.id = ad.delegator_employee_id
	JOIN employees d2 ON d2.id = ad.delegatee_employee_id
	LEFT JOIN users u2 ON u2.id = d2.user_id
`

func scanDelegation(row pgx.Row) (*domain.ApprovalDelegation, error) {
	var d domain.ApprovalDelegation
	err := row.Scan(
		&d.ID,
		&d.DelegatorEmployeeID, &d.DelegatorCode, &d.DelegatorName,
		&d.DelegateeEmployeeID, &d.DelegateeCode, &d.DelegateeName, &d.DelegateeUserID, &d.DelegateeEmail,
		&d.StartDate, &d.EndDate,
		&d.Reason, &d.IsActive, &d.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &d, nil
}

func (r *Postgres) GetActiveDelegation(ctx context.Context, delegatorEmployeeID uuid.UUID, onDate string) (*domain.ApprovalDelegation, error) {
	return scanDelegation(r.q.QueryRow(ctx, delegationSelect+`
		WHERE ad.delegator_employee_id = $1
		  AND ad.is_active = TRUE
		  AND ad.start_date <= $2::date
		  AND ad.end_date >= $2::date
		  AND u2.status = 'ACTIVE'
		ORDER BY ad.created_at DESC LIMIT 1`, delegatorEmployeeID, onDate))
}

func (r *Postgres) HasOverlappingDelegation(ctx context.Context, delegatorEmployeeID uuid.UUID, startDate, endDate string) (bool, error) {
	var exists bool
	err := r.q.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM approval_delegations
			WHERE delegator_employee_id = $1
			  AND is_active = TRUE
			  AND start_date <= $3::date
			  AND end_date >= $2::date
		)`, delegatorEmployeeID, startDate, endDate).Scan(&exists)
	return exists, err
}

// ReassignPendingStepsToDelegatee mengalihkan pengajuan cuti PENDING_MANAGER yang sudah masuk sebelumnya ke delegatee aktif
// (tetap mengecualikan pengajuan milik delegatee sendiri agar tidak melanggar anti self-approval).
func (r *Postgres) ReassignPendingStepsToDelegatee(ctx context.Context, delegatorUserID, delegateeUserID uuid.UUID, delegatorName, startDate, endDate string) error {
	note := fmt.Sprintf("Atas nama %s (Delegasi aktif %s s.d. %s)", delegatorName, startDate, endDate)
	_, err := r.q.Exec(ctx, `
		UPDATE approval_steps s
		SET assigned_approver_id = $2,
		    original_approver_id = COALESCE(s.original_approver_id, $1),
		    is_delegated = TRUE,
		    notes = $3
		FROM leave_requests lr
		JOIN employees e ON e.id = lr.employee_id
		WHERE s.request_type = 'LEAVE'
		  AND s.request_id = lr.id
		  AND s.approver_role = 'MANAGER'
		  AND s.decision = 'PENDING'
		  AND lr.status = 'PENDING_MANAGER'
		  AND (s.assigned_approver_id = $1 OR s.original_approver_id = $1)
		  AND e.user_id <> $2`, delegatorUserID, delegateeUserID, note)
	return err
}

// ReclaimDelegatedPendingSteps mengembalikan pengajuan PENDING_MANAGER yang terdelegasi kembali ke atasan asal saat delegasi dicabut.
func (r *Postgres) ReclaimDelegatedPendingSteps(ctx context.Context, delegatorUserID, delegateeUserID uuid.UUID) error {
	_, err := r.q.Exec(ctx, `
		UPDATE approval_steps
		SET assigned_approver_id = $1,
		    is_delegated = FALSE,
		    notes = ''
		WHERE request_type = 'LEAVE'
		  AND approver_role = 'MANAGER'
		  AND decision = 'PENDING'
		  AND is_delegated = TRUE
		  AND original_approver_id = $1
		  AND assigned_approver_id = $2`, delegatorUserID, delegateeUserID)
	return err
}

func (r *Postgres) HasActiveDelegationForUser(ctx context.Context, userID uuid.UUID, onDate string) (bool, error) {
	var ok bool
	err := r.q.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM approval_delegations ad
			JOIN employees d2 ON d2.id = ad.delegatee_employee_id
			WHERE d2.user_id = $1
			  AND ad.is_active = TRUE
			  AND ad.start_date <= $2::date
			  AND ad.end_date >= $2::date
		) OR EXISTS (
			SELECT 1
			FROM approval_steps s
			WHERE s.assigned_approver_id = $1
			  AND s.decision = 'PENDING'
		)`, userID, onDate).Scan(&ok)
	return ok, err
}

func (r *Postgres) CreateDelegation(ctx context.Context, delegatorID, delegateeID uuid.UUID, startDate, endDate, reason string, createdBy uuid.UUID) (*domain.ApprovalDelegation, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return nil, err
	}
	_, err = r.q.Exec(ctx, `
		INSERT INTO approval_delegations (id, delegator_employee_id, delegatee_employee_id, start_date, end_date, reason, is_active, created_by)
		VALUES ($1,$2,$3,$4::date,$5::date,$6,TRUE,$7)`,
		id, delegatorID, delegateeID, startDate, endDate, reason, createdBy)
	if err != nil {
		return nil, err
	}
	return scanDelegation(r.q.QueryRow(ctx, delegationSelect+` WHERE ad.id = $1`, id))
}

func (r *Postgres) ListDelegations(ctx context.Context, scope rbac.ResolvedScope) ([]domain.ApprovalDelegation, error) {
	where := "TRUE"
	var args []any
	if scope.Type != rbac.ScopeAll {
		if scope.EmployeeID == nil {
			return []domain.ApprovalDelegation{}, nil
		}
		where = "(ad.delegator_employee_id = $1 OR ad.delegatee_employee_id = $1)"
		args = []any{*scope.EmployeeID}
	}
	rows, err := r.q.Query(ctx, delegationSelect+` WHERE `+where+` ORDER BY ad.is_active DESC, ad.start_date DESC, ad.created_at DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.ApprovalDelegation, 0)
	for rows.Next() {
		d, err := scanDelegation(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *d)
	}
	return out, rows.Err()
}

func (r *Postgres) DeactivateDelegation(ctx context.Context, scope rbac.ResolvedScope, id uuid.UUID) (*domain.ApprovalDelegation, error) {
	q := `UPDATE approval_delegations SET is_active = FALSE, updated_at = NOW() WHERE id = $1`
	args := []any{id}
	if scope.Type != rbac.ScopeAll {
		if scope.EmployeeID == nil {
			return nil, domain.ErrNotFound
		}
		q += ` AND delegator_employee_id = $2`
		args = append(args, *scope.EmployeeID)
	}
	tag, err := r.q.Exec(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, domain.ErrNotFound
	}
	return scanDelegation(r.q.QueryRow(ctx, delegationSelect+` WHERE ad.id = $1`, id))
}

// --- Unified Approval Inbox ---

func (r *Postgres) ListInboxLeave(ctx context.Context, actorUserID uuid.UUID, canAllManager, canHR bool) ([]domain.InboxItem, error) {
	rows, err := r.q.Query(ctx, `
		SELECT
			CASE WHEN lr.status = 'CANCEL_REQUESTED' THEN 'LEAVE_CANCEL' ELSE 'LEAVE' END AS req_type,
			lr.id, lr.employee_id, e.employee_code, e.full_name, COALESCE(d.name, ''),
			lt.name,
			CASE
				WHEN lr.status = 'CANCEL_REQUESTED' THEN 'Permintaan pembatalan ' || lt.name || ' (' || lr.total_working_days::text || ' hari)'
				WHEN lr.day_portion = 'HALF_AM' THEN lt.name || ' · Setengah hari (Pagi)'
				WHEN lr.day_portion = 'HALF_PM' THEN lt.name || ' · Setengah hari (Siang)'
				ELSE lt.name || ' · ' || lr.total_working_days::text || ' hari'
			END AS subtitle,
			CASE
				WHEN lr.start_date = lr.end_date THEN to_char(lr.start_date, 'YYYY-MM-DD')
				ELSE to_char(lr.start_date, 'YYYY-MM-DD') || ' s.d. ' || to_char(lr.end_date, 'YYYY-MM-DD')
			END AS date_summary,
			CASE WHEN lr.status = 'CANCEL_REQUESTED' AND lr.cancellation_reason <> '' THEN lr.cancellation_reason ELSE lr.reason END,
			lr.reason,
			COALESCE(mgr_st.notes, ''),
			lr.day_portion,
			lr.total_working_days::float8,
			lt.is_paid,
			lr.status,
			COALESCE(st.approver_role, 'HR'),
			COALESCE(st.is_delegated, FALSE),
			COALESCE(ou.full_name, ''),
			COALESCE(st.is_escalated, FALSE),
			st.sla_due_at,
			(lr.attachment_key IS NOT NULL AND lr.attachment_key <> ''),
			lr.created_at
		FROM leave_requests lr
		JOIN employees e ON e.id = lr.employee_id
		JOIN leave_types lt ON lt.id = lr.leave_type_id
		LEFT JOIN employee_employments ee ON ee.employee_id = e.id AND ee.is_current = TRUE
		LEFT JOIN departments d ON d.id = ee.department_id
		LEFT JOIN LATERAL (
			SELECT s.approver_role, s.assigned_approver_id, s.original_approver_id,
			       s.is_delegated, s.is_escalated, s.sla_due_at
			FROM approval_steps s
			WHERE s.request_type = 'LEAVE' AND s.request_id = lr.id AND s.decision = 'PENDING'
			ORDER BY s.step_order ASC LIMIT 1
		) st ON TRUE
		LEFT JOIN approval_steps mgr_st ON mgr_st.request_type = 'LEAVE' AND mgr_st.request_id = lr.id AND mgr_st.step_order = 1
		LEFT JOIN users ou ON ou.id = st.original_approver_id
		WHERE e.user_id <> $1
		  AND (
			(lr.status = 'PENDING_MANAGER' AND st.approver_role = 'MANAGER' AND (st.assigned_approver_id = $1 OR $2 = TRUE))
			OR ($3 = TRUE AND lr.status IN ('PENDING_HR', 'CANCEL_REQUESTED'))
		  )
		ORDER BY st.sla_due_at ASC NULLS LAST, lr.created_at ASC`, actorUserID, canAllManager, canHR)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.InboxItem, 0)
	for rows.Next() {
		var it domain.InboxItem
		var isPaid bool
		if err := rows.Scan(
			&it.RequestType, &it.RequestID, &it.EmployeeID, &it.EmployeeCode, &it.EmployeeName, &it.DepartmentName,
			&it.Title, &it.Subtitle, &it.DateSummary, &it.Reason, &it.OriginalReason, &it.ManagerNotes,
			&it.DayPortion, &it.TotalWorkingDays, &isPaid,
			&it.Status, &it.ApproverRole, &it.IsDelegated, &it.DelegatedFromName, &it.IsEscalated,
			&it.SLADueAt, &it.HasAttachment, &it.CreatedAt,
		); err != nil {
			return nil, err
		}
		it.IsPaid = &isPaid
		out = append(out, it)
	}
	return out, rows.Err()
}

func (r *Postgres) ListInboxCorrections(ctx context.Context, scope rbac.ResolvedScope, actorEmployeeID *uuid.UUID) ([]domain.InboxItem, error) {
	if scope.Type == rbac.ScopeNone || scope.Type == rbac.ScopeSelf {
		return nil, nil
	}
	sCond, sArgs := scope.SQLCondition("ac.employee_id", 1)
	where := []string{"ac.status = 'PENDING'", sCond}
	args := append([]any{}, sArgs...)
	if actorEmployeeID != nil {
		args = append(args, *actorEmployeeID)
		where = append(where, fmt.Sprintf("ac.employee_id <> $%d", len(args)))
	}
	rows, err := r.q.Query(ctx, `
		SELECT ac.id, ac.employee_id, e.employee_code, e.full_name, COALESCE(d.name, ''),
		       to_char(ac.attendance_date, 'YYYY-MM-DD'),
		       ac.requested_check_in, ac.requested_check_out,
		       ac.reason, (ac.attachment_key IS NOT NULL AND ac.attachment_key <> ''), ac.created_at
		FROM attendance_corrections ac
		JOIN employees e ON e.id = ac.employee_id
		LEFT JOIN employee_employments ee ON ee.employee_id = e.id AND ee.is_current = TRUE
		LEFT JOIN departments d ON d.id = ee.department_id
		WHERE `+strings.Join(where, " AND ")+`
		ORDER BY ac.created_at ASC
		LIMIT 100`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.InboxItem, 0)
	for rows.Next() {
		var it domain.InboxItem
		var attDate string
		if err := rows.Scan(
			&it.RequestID, &it.EmployeeID, &it.EmployeeCode, &it.EmployeeName, &it.DepartmentName,
			&attDate, &it.RequestedCheckIn, &it.RequestedCheckOut,
			&it.Reason, &it.HasAttachment, &it.CreatedAt,
		); err != nil {
			return nil, err
		}
		it.RequestType = domain.ReqTypeAttCorrection
		it.Title = "Koreksi Absensi"
		it.Subtitle = "Penyesuaian jam kehadiran"
		it.DateSummary = attDate
		it.Status = "PENDING"
		it.ApproverRole = domain.RoleManager
		out = append(out, it)
	}
	return out, rows.Err()
}

func (r *Postgres) ListInboxOvertime(ctx context.Context, scope rbac.ResolvedScope, actorEmployeeID *uuid.UUID) ([]domain.InboxItem, error) {
	if scope.Type == rbac.ScopeNone || scope.Type == rbac.ScopeSelf {
		return nil, nil
	}
	sCond, sArgs := scope.SQLCondition("ot.employee_id", 1)
	where := []string{"ot.status = 'PENDING'", sCond}
	args := append([]any{}, sArgs...)
	if actorEmployeeID != nil {
		args = append(args, *actorEmployeeID)
		where = append(where, fmt.Sprintf("ot.employee_id <> $%d", len(args)))
	}
	rows, err := r.q.Query(ctx, `
		SELECT ot.id, ot.employee_id, e.employee_code, e.full_name, COALESCE(d.name, ''),
		       to_char(ot.overtime_date, 'YYYY-MM-DD'), ot.planned_start_at, ot.planned_end_at,
		       ot.planned_minutes, ot.calculated_multiplier_hours::float8, ot.day_type,
		       ot.exceeds_daily_limit, ot.exceeds_weekly_limit, ot.reason, ot.created_at
		FROM overtime_requests ot
		JOIN employees e ON e.id = ot.employee_id
		LEFT JOIN employee_employments ee ON ee.employee_id = e.id AND ee.is_current = TRUE
		LEFT JOIN departments d ON d.id = ee.department_id
		WHERE `+strings.Join(where, " AND ")+`
		ORDER BY ot.created_at ASC
		LIMIT 100`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.InboxItem, 0)
	for rows.Next() {
		var it domain.InboxItem
		var otDate, dType string
		var exDaily, exWeekly bool
		if err := rows.Scan(
			&it.RequestID, &it.EmployeeID, &it.EmployeeCode, &it.EmployeeName, &it.DepartmentName,
			&otDate, &it.PlannedStartAt, &it.PlannedEndAt,
			&it.PlannedMinutes, &it.MultiplierHours, &dType,
			&exDaily, &exWeekly, &it.Reason, &it.CreatedAt,
		); err != nil {
			return nil, err
		}
		dayLabel := "Hari Kerja"
		if dType == "REST_OR_HOLIDAY" {
			dayLabel = "Hari Libur / Istirahat"
		}
		it.ExceedsLimit = exDaily || exWeekly
		warn := ""
		if it.ExceedsLimit {
			warn = " · Melebihi batas PP 35/2021"
		}
		it.RequestType = domain.ReqTypeOvertime
		it.Title = "Surat Perintah Lembur (SPL)"
		it.Subtitle = fmt.Sprintf("%d menit (%s · %.2fx jam)%s", it.PlannedMinutes, dayLabel, it.MultiplierHours, warn)
		it.DateSummary = otDate
		it.Status = "PENDING"
		it.ApproverRole = domain.RoleManager
		out = append(out, it)
	}
	return out, rows.Err()
}

// --- Kalender Cuti & Laporan Cuti ---

func (r *Postgres) ListCalendarEvents(ctx context.Context, scope rbac.ResolvedScope, from, to string, departmentID *uuid.UUID) ([]domain.CalendarEvent, error) {
	where := []string{
		`lr.status IN ('APPROVED', 'PENDING_MANAGER', 'PENDING_HR')`,
		`lr.start_date <= $2::date`,
		`lr.end_date >= $1::date`,
	}
	args := []any{from, to}
	sCond, sArgs := scopeReadSQL(scope, "lr.employee_id", len(args)+1)
	where = append(where, sCond)
	args = append(args, sArgs...)

	if departmentID != nil {
		args = append(args, *departmentID)
		where = append(where, fmt.Sprintf("ee.department_id = $%d", len(args)))
	}

	rows, err := r.q.Query(ctx, `
		SELECT lr.id, lr.employee_id, e.employee_code, e.full_name, COALESCE(d.name, ''),
		       lt.code, lt.name, lt.attendance_status, lt.count_calendar_days,
		       to_char(lr.start_date, 'YYYY-MM-DD'), to_char(lr.end_date, 'YYYY-MM-DD'),
		       lr.day_portion, lr.total_working_days::float8, lr.status
		FROM leave_requests lr
		JOIN employees e ON e.id = lr.employee_id
		JOIN leave_types lt ON lt.id = lr.leave_type_id
		LEFT JOIN employee_employments ee ON ee.employee_id = e.id AND ee.is_current = TRUE
		LEFT JOIN departments d ON d.id = ee.department_id
		WHERE `+strings.Join(where, " AND ")+`
		ORDER BY lr.start_date ASC, e.full_name ASC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.CalendarEvent, 0)
	for rows.Next() {
		var ev domain.CalendarEvent
		if err := rows.Scan(
			&ev.RequestID, &ev.EmployeeID, &ev.EmployeeCode, &ev.EmployeeName, &ev.DepartmentName,
			&ev.LeaveTypeCode, &ev.LeaveTypeName, &ev.AttendanceStatus, &ev.CountCalendarDays,
			&ev.StartDate, &ev.EndDate, &ev.DayPortion, &ev.TotalWorkingDays, &ev.Status,
		); err != nil {
			return nil, err
		}
		out = append(out, ev)
	}
	return out, rows.Err()
}

func (r *Postgres) LeaveReport(ctx context.Context, scope rbac.ResolvedScope, f domain.LeaveReportFilter, limit int) ([]domain.LeaveReportRow, error) {
	where := []string{`e.employment_status IN ('ACTIVE', 'PROBATION', 'ON_LEAVE')`}
	args := []any{f.Year}

	sCond, sArgs := scopeReadSQL(scope, "e.id", len(args)+1)
	where = append(where, sCond)
	args = append(args, sArgs...)

	if f.DepartmentID != nil {
		args = append(args, *f.DepartmentID)
		where = append(where, fmt.Sprintf("ee.department_id = $%d", len(args)))
	}
	if q := strings.TrimSpace(f.Search); q != "" {
		args = append(args, "%"+escapeLike(q)+"%")
		n := len(args)
		where = append(where, fmt.Sprintf(`(e.full_name ILIKE $%d ESCAPE '\' OR e.employee_code ILIKE $%d ESCAPE '\')`, n, n))
	}
	args = append(args, limit)
	limN := len(args)

	rows, err := r.q.Query(ctx, fmt.Sprintf(`
		WITH bal AS (
			SELECT lb.employee_id,
			       (ARRAY_AGG(lb.id ORDER BY CASE WHEN lt.code = 'ANNUAL' THEN 0 ELSE 1 END, lb.id))[1] AS balance_id,
			       COALESCE(SUM(lb.entitled_days), 0)::float8 AS entitled,
			       COALESCE(SUM(lb.used_days), 0)::float8 AS used,
			       COALESCE(SUM(lb.pending_days), 0)::float8 AS pending,
			       COALESCE(SUM(lb.expired_days), 0)::float8 AS expired
			FROM leave_balances lb
			JOIN leave_types lt ON lt.id = lb.leave_type_id
			WHERE lb.year = $1 AND lt.deducts_annual_balance = TRUE
			GROUP BY lb.employee_id
		),
		req AS (
			SELECT lr.employee_id,
			       COALESCE(SUM(lr.total_working_days) FILTER (WHERE lr.status = 'APPROVED' AND lt.code = 'SICK'), 0)::float8 AS sick_days,
			       COALESCE(SUM(lr.total_working_days) FILTER (WHERE lr.status = 'APPROVED' AND lt.deducts_annual_balance = FALSE AND lt.is_paid = TRUE AND lt.code <> 'SICK'), 0)::float8 AS special_days,
			       COALESCE(SUM(lr.total_working_days) FILTER (WHERE lr.status = 'APPROVED' AND lt.is_paid = FALSE), 0)::float8 AS unpaid_days,
			       COUNT(*) FILTER (WHERE lr.status = 'APPROVED') AS total_requests
			FROM leave_requests lr
			JOIN leave_types lt ON lt.id = lr.leave_type_id
			WHERE EXTRACT(YEAR FROM lr.start_date) = $1
			GROUP BY lr.employee_id
		)
		SELECT e.id, bal.balance_id, e.employee_code, e.full_name,
		       COALESCE(d.name, ''), COALESCE(pos.title, ''),
		       COALESCE(bal.entitled, 0), COALESCE(bal.used, 0), COALESCE(bal.pending, 0), COALESCE(bal.expired, 0),
		       GREATEST(0, COALESCE(bal.entitled, 0) - COALESCE(bal.used, 0) - COALESCE(bal.pending, 0) - COALESCE(bal.expired, 0)),
		       COALESCE(req.sick_days, 0), COALESCE(req.special_days, 0), COALESCE(req.unpaid_days, 0), COALESCE(req.total_requests, 0)
		FROM employees e
		LEFT JOIN employee_employments ee ON ee.employee_id = e.id AND ee.is_current = TRUE
		LEFT JOIN departments d ON d.id = ee.department_id
		LEFT JOIN positions pos ON pos.id = ee.position_id
		LEFT JOIN bal ON bal.employee_id = e.id
		LEFT JOIN req ON req.employee_id = e.id
		WHERE %s
		ORDER BY e.employee_code ASC
		LIMIT $%d`, strings.Join(where, " AND "), limN), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.LeaveReportRow, 0)
	for rows.Next() {
		var row domain.LeaveReportRow
		if err := rows.Scan(
			&row.EmployeeID, &row.BalanceID, &row.EmployeeCode, &row.FullName, &row.DepartmentName, &row.PositionTitle,
			&row.AnnualEntitled, &row.AnnualUsed, &row.AnnualPending, &row.AnnualExpired, &row.AnnualRemain,
			&row.SickDays, &row.SpecialDays, &row.UnpaidDays, &row.TotalRequests,
		); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}
