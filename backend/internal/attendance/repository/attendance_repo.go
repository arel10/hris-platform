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

const recordSelect = `
	SELECT a.id, a.employee_id, e.employee_code, e.full_name, d.name,
	       to_char(a.attendance_date, 'YYYY-MM-DD'),
	       a.work_schedule_id, ws.name, a.work_mode,
	       a.check_in_at, a.check_in_lat::float8, a.check_in_lng::float8, a.check_in_accuracy_m::float8,
	       a.check_in_selfie_key, a.check_in_notes,
	       a.check_out_at, a.check_out_lat::float8, a.check_out_lng::float8, a.check_out_accuracy_m::float8,
	       a.check_out_selfie_key, a.check_out_notes,
	       a.office_location_id, o.name, a.distance_meters::float8,
	       a.is_outside_geofence, a.requires_review, a.reviewed_by, a.reviewed_at, a.review_notes,
	       a.late_minutes, a.work_duration_minutes, a.status,
	       COALESCE(host(a.client_ip), ''), a.user_agent, a.created_at, a.updated_at
	FROM attendance_records a
	JOIN employees e ON e.id = a.employee_id
	LEFT JOIN employee_employments ee ON ee.employee_id = e.id AND ee.is_current = TRUE
	LEFT JOIN departments d ON d.id = ee.department_id
	LEFT JOIN work_schedules ws ON ws.id = a.work_schedule_id
	LEFT JOIN office_locations o ON o.id = a.office_location_id`

func scanRecord(row pgx.Row) (*domain.AttendanceRecord, error) {
	var rec domain.AttendanceRecord
	err := row.Scan(
		&rec.ID, &rec.EmployeeID, &rec.EmployeeCode, &rec.EmployeeName, &rec.DepartmentName,
		&rec.AttendanceDate,
		&rec.WorkScheduleID, &rec.WorkScheduleName, &rec.WorkMode,
		&rec.CheckInAt, &rec.CheckInLat, &rec.CheckInLng, &rec.CheckInAccuracyM,
		&rec.CheckInSelfieKey, &rec.CheckInNotes,
		&rec.CheckOutAt, &rec.CheckOutLat, &rec.CheckOutLng, &rec.CheckOutAccuracyM,
		&rec.CheckOutSelfieKey, &rec.CheckOutNotes,
		&rec.OfficeLocationID, &rec.OfficeLocationName, &rec.DistanceMeters,
		&rec.IsOutsideGeofence, &rec.RequiresReview, &rec.ReviewedBy, &rec.ReviewedAt, &rec.ReviewNotes,
		&rec.LateMinutes, &rec.WorkDurationMinutes, &rec.Status,
		&rec.ClientIP, &rec.UserAgent, &rec.CreatedAt, &rec.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	rec.HasCheckInSelfie = rec.CheckInSelfieKey != nil && *rec.CheckInSelfieKey != ""
	rec.HasCheckOutSelfie = rec.CheckOutSelfieKey != nil && *rec.CheckOutSelfieKey != ""
	return &rec, nil
}

func (r *Postgres) GetRecordByEmployeeDate(ctx context.Context, employeeID uuid.UUID, date string) (*domain.AttendanceRecord, error) {
	return scanRecord(r.q.QueryRow(ctx, recordSelect+` WHERE a.employee_id = $1 AND a.attendance_date = $2::date`, employeeID, date))
}

func (r *Postgres) GetRecordByIDScoped(ctx context.Context, scope rbac.ResolvedScope, id uuid.UUID) (*domain.AttendanceRecord, error) {
	cond, sArgs := scopeReadSQL(scope, "a.employee_id", 2)
	args := append([]any{id}, sArgs...)
	return scanRecord(r.q.QueryRow(ctx, recordSelect+` WHERE a.id = $1 AND `+cond, args...))
}

func (r *Postgres) InsertCheckIn(ctx context.Context, rec *domain.AttendanceRecord) (*domain.AttendanceRecord, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return nil, err
	}
	var outID uuid.UUID
	err = r.q.QueryRow(ctx, `
		INSERT INTO attendance_records (
			id, employee_id, attendance_date, work_schedule_id, work_mode,
			check_in_at, check_in_lat, check_in_lng, check_in_accuracy_m, check_in_selfie_key, check_in_notes,
			office_location_id, distance_meters, is_outside_geofence, requires_review,
			late_minutes, status, client_ip, user_agent
		) VALUES (
			$1,$2,$3::date,$4,$5,
			$6,$7,$8,$9,$10,$11,
			$12,$13,$14,$15,
			$16,$17,$18::inet,$19
		)
		ON CONFLICT (employee_id, attendance_date) DO UPDATE SET
			work_schedule_id = EXCLUDED.work_schedule_id,
			work_mode = EXCLUDED.work_mode,
			check_in_at = EXCLUDED.check_in_at,
			check_in_lat = EXCLUDED.check_in_lat,
			check_in_lng = EXCLUDED.check_in_lng,
			check_in_accuracy_m = EXCLUDED.check_in_accuracy_m,
			check_in_selfie_key = EXCLUDED.check_in_selfie_key,
			check_in_notes = EXCLUDED.check_in_notes,
			office_location_id = EXCLUDED.office_location_id,
			distance_meters = EXCLUDED.distance_meters,
			is_outside_geofence = EXCLUDED.is_outside_geofence,
			requires_review = EXCLUDED.requires_review,
			late_minutes = EXCLUDED.late_minutes,
			status = EXCLUDED.status,
			client_ip = EXCLUDED.client_ip,
			user_agent = EXCLUDED.user_agent,
			updated_at = NOW()
		WHERE attendance_records.check_in_at IS NULL
		RETURNING id`,
		id, rec.EmployeeID, rec.AttendanceDate, rec.WorkScheduleID, rec.WorkMode,
		rec.CheckInAt, rec.CheckInLat, rec.CheckInLng, rec.CheckInAccuracyM, rec.CheckInSelfieKey, rec.CheckInNotes,
		rec.OfficeLocationID, rec.DistanceMeters, rec.IsOutsideGeofence, rec.RequiresReview,
		rec.LateMinutes, rec.Status, nullableIP(rec.ClientIP), rec.UserAgent).Scan(&outID)
	if errors.Is(err, pgx.ErrNoRows) || isUniqueViolation(err) {
		return nil, domain.ErrAlreadyCheckedIn
	}
	if err != nil {
		return nil, err
	}
	return scanRecord(r.q.QueryRow(ctx, recordSelect+` WHERE a.id = $1`, outID))
}

func (r *Postgres) UpdateCheckOut(ctx context.Context, rec *domain.AttendanceRecord) (*domain.AttendanceRecord, error) {
	tag, err := r.q.Exec(ctx, `
		UPDATE attendance_records
		SET check_out_at = $2, check_out_lat = $3, check_out_lng = $4, check_out_accuracy_m = $5,
		    check_out_selfie_key = $6, check_out_notes = $7, work_duration_minutes = $8,
		    status = $9, requires_review = $10, updated_at = NOW()
		WHERE id = $1 AND check_out_at IS NULL`,
		rec.ID, rec.CheckOutAt, rec.CheckOutLat, rec.CheckOutLng, rec.CheckOutAccuracyM,
		rec.CheckOutSelfieKey, rec.CheckOutNotes, rec.WorkDurationMinutes, rec.Status, rec.RequiresReview)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, domain.ErrAlreadyCheckedOut
	}
	return scanRecord(r.q.QueryRow(ctx, recordSelect+` WHERE a.id = $1`, rec.ID))
}

func (r *Postgres) ListRecords(ctx context.Context, scope rbac.ResolvedScope, f domain.RecordFilter, p httpx.PageRequest) ([]domain.AttendanceRecord, int, error) {
	where := []string{"1=1"}
	args := []any{}
	add := func(cond string, val any) {
		args = append(args, val)
		where = append(where, fmt.Sprintf(cond, len(args)))
	}

	sCond, sArgs := scopeReadSQL(scope, "a.employee_id", len(args)+1)
	where = append(where, sCond)
	args = append(args, sArgs...)

	if f.From != "" {
		add("a.attendance_date >= $%d::date", f.From)
	}
	if f.To != "" {
		add("a.attendance_date <= $%d::date", f.To)
	}
	if f.EmployeeID != nil {
		add("a.employee_id = $%d", *f.EmployeeID)
	}
	if f.DepartmentID != nil {
		add("ee.department_id = $%d", *f.DepartmentID)
	}
	if f.Status != "" {
		add("a.status = $%d", f.Status)
	}
	if f.WorkMode != "" {
		add("a.work_mode = $%d", f.WorkMode)
	}
	if f.RequiresReview != nil {
		add("a.requires_review = $%d", *f.RequiresReview)
	}
	if q := strings.TrimSpace(f.Search); q != "" {
		like := "%" + escapeLike(q) + "%"
		args = append(args, like)
		n := len(args)
		where = append(where, fmt.Sprintf(`(e.full_name ILIKE $%d ESCAPE '\' OR e.employee_code ILIKE $%d ESCAPE '\')`, n, n))
	}

	wSQL := strings.Join(where, " AND ")
	var total int
	countSQL := `SELECT COUNT(*) FROM attendance_records a JOIN employees e ON e.id = a.employee_id
		LEFT JOIN employee_employments ee ON ee.employee_id = e.id AND ee.is_current = TRUE WHERE ` + wSQL
	if err := r.q.QueryRow(ctx, countSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	args = append(args, p.PerPage, p.Offset())
	limN, offN := len(args)-1, len(args)
	rows, err := r.q.Query(ctx, recordSelect+` WHERE `+wSQL+fmt.Sprintf(` ORDER BY a.attendance_date DESC, a.check_in_at DESC NULLS LAST, a.id DESC LIMIT $%d OFFSET $%d`, limN, offN), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := make([]domain.AttendanceRecord, 0)
	for rows.Next() {
		rec, err := scanRecord(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *rec)
	}
	return out, total, rows.Err()
}

func (r *Postgres) MarkReviewed(ctx context.Context, id uuid.UUID, reviewerID uuid.UUID, notes string) (*domain.AttendanceRecord, error) {
	tag, err := r.q.Exec(ctx, `
		UPDATE attendance_records
		SET requires_review = FALSE, reviewed_by = $2, reviewed_at = NOW(), review_notes = $3, updated_at = NOW()
		WHERE id = $1`, id, reviewerID, notes)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, domain.ErrNotFound
	}
	return scanRecord(r.q.QueryRow(ctx, recordSelect+` WHERE a.id = $1`, id))
}

func (r *Postgres) MarkIncompleteBefore(ctx context.Context, beforeDate string) ([]domain.IncompleteNotice, error) {
	rows, err := r.q.Query(ctx, `
		WITH updated AS (
			UPDATE attendance_records
			SET status = 'INCOMPLETE', requires_review = TRUE, updated_at = NOW()
			WHERE attendance_date < $1::date
			  AND check_in_at IS NOT NULL
			  AND check_out_at IS NULL
			  AND status IN ('PRESENT', 'LATE')
			RETURNING id, employee_id, attendance_date
		)
		SELECT u.id, e.full_name, COALESCE(us.email, ''), to_char(u.attendance_date, 'YYYY-MM-DD')
		FROM updated u
		JOIN employees e ON e.id = u.employee_id
		LEFT JOIN users us ON us.id = e.user_id`, beforeDate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.IncompleteNotice, 0)
	for rows.Next() {
		var n domain.IncompleteNotice
		if err := rows.Scan(&n.RecordID, &n.EmployeeName, &n.Email, &n.AttendanceDate); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func (r *Postgres) UpsertRecordFromCorrection(ctx context.Context, rec *domain.AttendanceRecord) (*domain.AttendanceRecord, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return nil, err
	}
	var outID uuid.UUID
	err = r.q.QueryRow(ctx, `
		INSERT INTO attendance_records (
			id, employee_id, attendance_date, work_schedule_id, work_mode,
			check_in_at, check_out_at, office_location_id,
			late_minutes, work_duration_minutes, status, requires_review, review_notes
		) VALUES (
			$1, $2, $3::date, $4, $5,
			$6, $7, $8,
			$9, $10, $11, FALSE, $12
		)
		ON CONFLICT (employee_id, attendance_date) DO UPDATE SET
			check_in_at = COALESCE(EXCLUDED.check_in_at, attendance_records.check_in_at),
			check_out_at = COALESCE(EXCLUDED.check_out_at, attendance_records.check_out_at),
			late_minutes = EXCLUDED.late_minutes,
			work_duration_minutes = EXCLUDED.work_duration_minutes,
			status = EXCLUDED.status,
			requires_review = FALSE,
			review_notes = CASE WHEN EXCLUDED.review_notes <> '' THEN EXCLUDED.review_notes ELSE attendance_records.review_notes END,
			updated_at = NOW()
		RETURNING id`,
		id, rec.EmployeeID, rec.AttendanceDate, rec.WorkScheduleID, rec.WorkMode,
		rec.CheckInAt, rec.CheckOutAt, rec.OfficeLocationID,
		rec.LateMinutes, rec.WorkDurationMinutes, rec.Status, rec.ReviewNotes,
	).Scan(&outID)
	if err != nil {
		return nil, err
	}
	return scanRecord(r.q.QueryRow(ctx, recordSelect+` WHERE a.id = $1`, outID))
}

func (r *Postgres) Recap(ctx context.Context, scope rbac.ResolvedScope, f domain.RecapFilter, workingDays, elapsedWorkingDays int, limit int) ([]domain.RecapRow, error) {
	where := []string{`e.employment_status IN ('ACTIVE', 'PROBATION', 'ON_LEAVE')`}
	args := []any{f.From, f.To}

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

	query := fmt.Sprintf(`
		WITH att AS (
			SELECT employee_id,
			       COUNT(*) FILTER (WHERE status IN ('PRESENT', 'LATE')) AS present_days,
			       COUNT(*) FILTER (WHERE status = 'LATE') AS late_days,
			       COALESCE(SUM(late_minutes), 0) AS total_late_minutes,
			       COUNT(*) FILTER (WHERE status = 'INCOMPLETE') AS incomplete_days,
			       COUNT(*) FILTER (WHERE status IN ('LEAVE', 'SICK', 'PERMIT')) AS leave_days,
			       COUNT(*) FILTER (WHERE is_outside_geofence) AS outside_geofence_count,
			       COUNT(*) FILTER (WHERE requires_review) AS pending_review_count,
			       COALESCE(SUM(work_duration_minutes), 0) AS total_work_minutes
			FROM attendance_records
			WHERE attendance_date BETWEEN $1::date AND $2::date
			GROUP BY employee_id
		),
		ot AS (
			SELECT employee_id,
			       COALESCE(SUM(approved_minutes), 0) AS ot_minutes,
			       COALESCE(SUM(calculated_multiplier_hours), 0)::float8 AS ot_mult
			FROM overtime_requests
			WHERE status = 'APPROVED'
			  AND overtime_date BETWEEN $1::date AND $2::date
			GROUP BY employee_id
		)
		SELECT e.id, e.employee_code, e.full_name,
		       COALESCE(d.name, ''), COALESCE(p.title, ''), COALESCE(o.name, ''),
		       COALESCE(att.present_days, 0), COALESCE(att.late_days, 0), COALESCE(att.total_late_minutes, 0),
		       COALESCE(att.incomplete_days, 0), COALESCE(att.leave_days, 0),
		       COALESCE(att.outside_geofence_count, 0), COALESCE(att.pending_review_count, 0),
		       COALESCE(att.total_work_minutes, 0),
		       COALESCE(ot.ot_minutes, 0), COALESCE(ot.ot_mult, 0)
		FROM employees e
		LEFT JOIN employee_employments ee ON ee.employee_id = e.id AND ee.is_current = TRUE
		LEFT JOIN departments d ON d.id = ee.department_id
		LEFT JOIN positions p ON p.id = ee.position_id
		LEFT JOIN office_locations o ON o.id = ee.office_location_id
		LEFT JOIN att ON att.employee_id = e.id
		LEFT JOIN ot ON ot.employee_id = e.id
		WHERE %s
		ORDER BY e.employee_code ASC, e.id ASC
		LIMIT $%d`, strings.Join(where, " AND "), limN)

	rows, err := r.q.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]domain.RecapRow, 0)
	for rows.Next() {
		var row domain.RecapRow
		if err := rows.Scan(
			&row.EmployeeID, &row.EmployeeCode, &row.FullName,
			&row.DepartmentName, &row.PositionTitle, &row.OfficeLocationName,
			&row.PresentDays, &row.LateDays, &row.TotalLateMinutes,
			&row.IncompleteDays, &row.LeaveDays,
			&row.OutsideGeofenceCount, &row.PendingReviewCount,
			&row.TotalWorkMinutes,
			&row.OvertimeApprovedMinutes, &row.OvertimeMultiplierHours,
		); err != nil {
			return nil, err
		}
		row.WorkingDays = workingDays
		attended := row.PresentDays + row.IncompleteDays + row.LeaveDays
		if elapsedWorkingDays > attended {
			row.AbsentDays = elapsedWorkingDays - attended
		}
		out = append(out, row)
	}
	return out, rows.Err()
}
