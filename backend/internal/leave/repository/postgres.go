package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"hris/internal/audit"
	"hris/internal/leave/domain"
	"hris/internal/rbac"
)

type dbtx interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type Postgres struct {
	pool  *pgxpool.Pool
	q     dbtx
	audit *audit.Logger
}

func NewPostgres(pool *pgxpool.Pool, auditLog *audit.Logger) *Postgres {
	return &Postgres{pool: pool, q: pool, audit: auditLog}
}

func (r *Postgres) WithTx(ctx context.Context, fn func(domain.Repository) error) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := fn(&Postgres{pool: r.pool, q: tx, audit: r.audit}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *Postgres) LogAudit(ctx context.Context, e audit.Entry) error {
	return r.audit.Log(ctx, r.q, e)
}

func (r *Postgres) WithAdvisoryLock(ctx context.Context, lockID int64, fn func(context.Context) error) (bool, error) {
	conn, err := r.pool.Acquire(ctx)
	if err != nil {
		return false, err
	}
	defer conn.Release()

	var ok bool
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock($1)`, lockID).Scan(&ok); err != nil {
		return false, err
	}
	if !ok {
		return false, nil
	}
	defer func() {
		_, _ = conn.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, lockID)
	}()
	return true, fn(ctx)
}

// LockEmployeeTx mengunci operasi pengajuan/revisi per karyawan di dalam transaksi aktif untuk mencegah race condition overlap.
func (r *Postgres) LockEmployeeTx(ctx context.Context, employeeID uuid.UUID) error {
	_, err := r.q.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('leave_emp:' || $1))`, employeeID.String())
	return err
}

// scopeReadSQL memperluas DIRECT_REPORTS saat READ agar Manager juga melihat cuti & saldo miliknya sendiri.
func scopeReadSQL(scope rbac.ResolvedScope, col string, startArg int) (string, []any) {
	if scope.Type == rbac.ScopeDirectReports && scope.EmployeeID != nil {
		return fmt.Sprintf(`(%s = $%d OR %s IN (SELECT ee.employee_id FROM employee_employments ee WHERE ee.manager_id = $%d AND ee.is_current))`,
			col, startArg, col, startArg), []any{*scope.EmployeeID}
	}
	return scope.SQLCondition(col, startArg)
}

func escapeLike(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `%`, `\%`)
	s = strings.ReplaceAll(s, `_`, `\_`)
	return s
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

const empContextSelect = `
	SELECT e.id, e.user_id, COALESCE(u.email, ''), e.employee_code, e.full_name, e.join_date, e.employment_status,
	       ee.department_id, COALESCE(d.name, ''), COALESCE(o.timezone, 'Asia/Jakarta'),
	       mgr.id, mgr.user_id, COALESCE(mgr.full_name, ''), COALESCE(mu.email, ''), COALESCE(mgr.employment_status, '')
	FROM employees e
	LEFT JOIN users u ON u.id = e.user_id
	LEFT JOIN employee_employments ee ON ee.employee_id = e.id AND ee.is_current = TRUE
	LEFT JOIN departments d ON d.id = ee.department_id
	LEFT JOIN office_locations o ON o.id = ee.office_location_id
	LEFT JOIN employees mgr ON mgr.id = ee.manager_id
	LEFT JOIN users mu ON mu.id = mgr.user_id AND mu.status = 'ACTIVE'
`

func scanEmployeeContext(row pgx.Row) (*domain.EmployeeContext, error) {
	var out domain.EmployeeContext
	err := row.Scan(
		&out.EmployeeID, &out.UserID, &out.Email, &out.EmployeeCode, &out.FullName, &out.JoinDate, &out.Status,
		&out.DepartmentID, &out.DepartmentName, &out.OfficeTimezone,
		&out.ManagerEmployeeID, &out.ManagerUserID, &out.ManagerName, &out.ManagerEmail, &out.ManagerStatus,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrEmployeeNotFound
	}
	if err != nil {
		return nil, err
	}
	return &out, nil
}

func (r *Postgres) GetEmployeeContextByUser(ctx context.Context, userID uuid.UUID) (*domain.EmployeeContext, error) {
	return scanEmployeeContext(r.q.QueryRow(ctx, empContextSelect+` WHERE e.user_id = $1`, userID))
}

func (r *Postgres) GetEmployeeContextByID(ctx context.Context, employeeID uuid.UUID) (*domain.EmployeeContext, error) {
	return scanEmployeeContext(r.q.QueryRow(ctx, empContextSelect+` WHERE e.id = $1`, employeeID))
}

func (r *Postgres) ListActiveEmployeesForBalance(ctx context.Context) ([]domain.EmployeeContext, error) {
	rows, err := r.q.Query(ctx, empContextSelect+` WHERE e.employment_status IN ('ACTIVE', 'PROBATION', 'ON_LEAVE') ORDER BY e.employee_code ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.EmployeeContext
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

func (r *Postgres) GetDefaultWorkDays(ctx context.Context) ([]int16, error) {
	var days []int16
	err := r.q.QueryRow(ctx, `SELECT work_days FROM work_schedules WHERE is_default = TRUE AND is_active = TRUE LIMIT 1`).Scan(&days)
	if errors.Is(err, pgx.ErrNoRows) {
		return []int16{1, 2, 3, 4, 5}, nil
	}
	if err != nil {
		return nil, err
	}
	if len(days) == 0 {
		return []int16{1, 2, 3, 4, 5}, nil
	}
	return days, nil
}

func (r *Postgres) ListHolidayDatesBetween(ctx context.Context, from, to string) (map[string]bool, error) {
	rows, err := r.q.Query(ctx, `SELECT to_char(holiday_date, 'YYYY-MM-DD') FROM holidays WHERE holiday_date BETWEEN $1::date AND $2::date`, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			return nil, err
		}
		out[d] = true
	}
	return out, rows.Err()
}

func (r *Postgres) ListHolidaysBetween(ctx context.Context, from, to string) ([]domain.CalendarHoliday, error) {
	rows, err := r.q.Query(ctx, `
		SELECT id, to_char(holiday_date, 'YYYY-MM-DD'), name, holiday_type, deducts_annual_leave
		FROM holidays
		WHERE holiday_date BETWEEN $1::date AND $2::date
		ORDER BY holiday_date ASC`, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.CalendarHoliday, 0)
	for rows.Next() {
		var h domain.CalendarHoliday
		if err := rows.Scan(&h.ID, &h.HolidayDate, &h.Name, &h.HolidayType, &h.DeductsAnnualLeave); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

func (r *Postgres) GetHolidayByID(ctx context.Context, id uuid.UUID) (*domain.HolidaySummary, error) {
	var h domain.HolidaySummary
	err := r.q.QueryRow(ctx, `
		SELECT id, to_char(holiday_date, 'YYYY-MM-DD'), name, holiday_type, deducts_annual_leave
		FROM holidays WHERE id = $1`, id).
		Scan(&h.ID, &h.HolidayDate, &h.Name, &h.HolidayType, &h.DeductsAnnualLeave)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &h, nil
}

func (r *Postgres) ListHRRecipients(ctx context.Context) ([]domain.HRRecipient, error) {
	rows, err := r.q.Query(ctx, `
		SELECT u.id, u.email, u.full_name
		FROM users u
		JOIN roles r ON r.id = u.role_id
		WHERE u.status = 'ACTIVE' AND r.code = 'HR'
		ORDER BY u.created_at ASC
		LIMIT 20`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.HRRecipient
	for rows.Next() {
		var h domain.HRRecipient
		if err := rows.Scan(&h.UserID, &h.Email, &h.FullName); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}
