package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"hris/internal/attendance/domain"
)

func scanSchedule(row pgx.Row) (*domain.WorkSchedule, error) {
	var s domain.WorkSchedule
	err := row.Scan(
		&s.ID, &s.Name, &s.WorkDays, &s.StartTime, &s.EndTime,
		&s.BreakMinutes, &s.LateToleranceMinutes, &s.IsDefault, &s.IsActive,
		&s.CreatedAt, &s.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	return &s, err
}

const scheduleCols = `id, name, work_days, to_char(start_time, 'HH24:MI'), to_char(end_time, 'HH24:MI'),
	break_minutes, late_tolerance_minutes, is_default, is_active, created_at, updated_at`

func (r *Postgres) ListSchedules(ctx context.Context, activeOnly bool) ([]domain.WorkSchedule, error) {
	q := `SELECT ` + scheduleCols + ` FROM work_schedules`
	if activeOnly {
		q += ` WHERE is_active = TRUE`
	}
	q += ` ORDER BY is_default DESC, name ASC, id ASC`
	rows, err := r.q.Query(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.WorkSchedule, 0)
	for rows.Next() {
		s, err := scanSchedule(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *s)
	}
	return out, rows.Err()
}

func (r *Postgres) GetDefaultSchedule(ctx context.Context) (*domain.WorkSchedule, error) {
	s, err := scanSchedule(r.q.QueryRow(ctx,
		`SELECT `+scheduleCols+` FROM work_schedules WHERE is_default = TRUE AND is_active = TRUE LIMIT 1`))
	if errors.Is(err, domain.ErrNotFound) {
		s, err = scanSchedule(r.q.QueryRow(ctx,
			`SELECT `+scheduleCols+` FROM work_schedules WHERE is_active = TRUE ORDER BY created_at ASC LIMIT 1`))
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrNoDefaultSchedule
		}
	}
	return s, err
}

func (r *Postgres) GetSchedule(ctx context.Context, id uuid.UUID) (*domain.WorkSchedule, error) {
	return scanSchedule(r.q.QueryRow(ctx, `SELECT `+scheduleCols+` FROM work_schedules WHERE id = $1`, id))
}

func (r *Postgres) CreateSchedule(ctx context.Context, in domain.ScheduleInput) (*domain.WorkSchedule, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return nil, err
	}
	if in.IsDefault {
		if _, err := r.q.Exec(ctx, `UPDATE work_schedules SET is_default = FALSE, updated_at = NOW() WHERE is_default = TRUE`); err != nil {
			return nil, err
		}
	}
	isActive := true
	if in.IsActive != nil {
		isActive = *in.IsActive
	}
	s, err := scanSchedule(r.q.QueryRow(ctx, `
		INSERT INTO work_schedules (id, name, work_days, start_time, end_time, break_minutes, late_tolerance_minutes, is_default, is_active)
		VALUES ($1,$2,$3,$4::time,$5::time,$6,$7,$8,$9)
		RETURNING `+scheduleCols,
		id, in.Name, in.WorkDays, in.StartTime, in.EndTime, in.BreakMinutes, in.LateToleranceMinutes, in.IsDefault, isActive))
	if isUniqueViolation(err) {
		return nil, domain.ErrDuplicate
	}
	return s, err
}

func (r *Postgres) UpdateSchedule(ctx context.Context, id uuid.UUID, in domain.ScheduleInput) (*domain.WorkSchedule, error) {
	if in.IsDefault {
		if _, err := r.q.Exec(ctx, `UPDATE work_schedules SET is_default = FALSE, updated_at = NOW() WHERE is_default = TRUE AND id <> $1`, id); err != nil {
			return nil, err
		}
	}
	isActive := true
	if in.IsActive != nil {
		isActive = *in.IsActive
	}
	s, err := scanSchedule(r.q.QueryRow(ctx, `
		UPDATE work_schedules
		SET name = $2, work_days = $3, start_time = $4::time, end_time = $5::time,
		    break_minutes = $6, late_tolerance_minutes = $7, is_default = $8, is_active = $9, updated_at = NOW()
		WHERE id = $1
		RETURNING `+scheduleCols,
		id, in.Name, in.WorkDays, in.StartTime, in.EndTime, in.BreakMinutes, in.LateToleranceMinutes, in.IsDefault, isActive))
	if isUniqueViolation(err) {
		return nil, domain.ErrDuplicate
	}
	return s, err
}

const holidayCols = `id, to_char(holiday_date, 'YYYY-MM-DD'), name, holiday_type, deducts_annual_leave, created_at, updated_at`

func scanHoliday(row pgx.Row) (*domain.Holiday, error) {
	var h domain.Holiday
	err := row.Scan(&h.ID, &h.HolidayDate, &h.Name, &h.HolidayType, &h.DeductsAnnualLeave, &h.CreatedAt, &h.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	return &h, err
}

func (r *Postgres) ListHolidays(ctx context.Context, year int) ([]domain.Holiday, error) {
	var rows pgx.Rows
	var err error
	if year > 0 {
		rows, err = r.q.Query(ctx,
			`SELECT `+holidayCols+` FROM holidays WHERE EXTRACT(YEAR FROM holiday_date) = $1 ORDER BY holiday_date ASC, id ASC`, year)
	} else {
		rows, err = r.q.Query(ctx,
			`SELECT `+holidayCols+` FROM holidays ORDER BY holiday_date DESC, id DESC LIMIT 200`)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.Holiday, 0)
	for rows.Next() {
		h, err := scanHoliday(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *h)
	}
	return out, rows.Err()
}

func (r *Postgres) GetHolidayByDate(ctx context.Context, date string) (*domain.Holiday, error) {
	return scanHoliday(r.q.QueryRow(ctx, `SELECT `+holidayCols+` FROM holidays WHERE holiday_date = $1::date`, date))
}

func (r *Postgres) ListHolidayDatesBetween(ctx context.Context, from, to string) (map[string]bool, error) {
	rows, err := r.q.Query(ctx,
		`SELECT to_char(holiday_date, 'YYYY-MM-DD') FROM holidays WHERE holiday_date BETWEEN $1::date AND $2::date`, from, to)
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

func (r *Postgres) CreateHoliday(ctx context.Context, in domain.HolidayInput) (*domain.Holiday, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return nil, err
	}
	h, err := scanHoliday(r.q.QueryRow(ctx, `
		INSERT INTO holidays (id, holiday_date, name, holiday_type, deducts_annual_leave)
		VALUES ($1, $2::date, $3, $4, $5)
		RETURNING `+holidayCols,
		id, in.HolidayDate, in.Name, in.HolidayType, in.DeductsAnnualLeave))
	if isUniqueViolation(err) {
		return nil, domain.ErrDuplicate
	}
	return h, err
}

// UpsertSyncedHoliday menyimpan hari libur hasil sinkronisasi kalender publik secara idempoten.
// Hari libur internal perusahaan (COMPANY) tidak pernah ditimpa.
func (r *Postgres) UpsertSyncedHoliday(ctx context.Context, in domain.HolidayInput, overwrite bool) (string, error) {
	var existingID uuid.UUID
	var existingName, existingType string
	var existingDeducts bool
	err := r.q.QueryRow(ctx, `
		SELECT id, name, holiday_type, deducts_annual_leave
		FROM holidays
		WHERE holiday_date = $1::date`, in.HolidayDate).Scan(&existingID, &existingName, &existingType, &existingDeducts)
	if errors.Is(err, pgx.ErrNoRows) {
		id, err := uuid.NewV7()
		if err != nil {
			return "", err
		}
		_, err = r.q.Exec(ctx, `
			INSERT INTO holidays (id, holiday_date, name, holiday_type, deducts_annual_leave)
			VALUES ($1, $2::date, $3, $4, $5)`,
			id, in.HolidayDate, in.Name, in.HolidayType, in.DeductsAnnualLeave)
		if err != nil {
			if isUniqueViolation(err) {
				return "skipped", nil
			}
			return "", err
		}
		return "created", nil
	}
	if err != nil {
		return "", err
	}
	if !overwrite || existingType == domain.HolidayCompany {
		return "skipped", nil
	}
	if existingName == in.Name && existingType == in.HolidayType && existingDeducts == in.DeductsAnnualLeave {
		return "skipped", nil
	}
	_, err = r.q.Exec(ctx, `
		UPDATE holidays
		SET name = $2, holiday_type = $3, deducts_annual_leave = $4, updated_at = NOW()
		WHERE id = $1`,
		existingID, in.Name, in.HolidayType, in.DeductsAnnualLeave)
	if err != nil {
		return "", err
	}
	return "updated", nil
}

func (r *Postgres) DeleteHoliday(ctx context.Context, id uuid.UUID) (*domain.Holiday, error) {
	return scanHoliday(r.q.QueryRow(ctx, `DELETE FROM holidays WHERE id = $1 RETURNING `+holidayCols, id))
}
