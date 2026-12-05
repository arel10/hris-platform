package repository

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"hris/internal/attendance/domain"
	"hris/internal/audit"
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

// WithAdvisoryLock mencoba pg_try_advisory_lock pada koneksi tunggal agar background job tidak berjalan ganda di multi-replica.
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

// scopeReadSQL memperluas DIRECT_REPORTS saat READ agar Manager juga melihat absensi/pengajuan miliknya sendiri
// (selain bawahan langsung), sementara endpoint approval tetap memakai scope.SQLCondition murni + larangan self-approval.
func scopeReadSQL(scope rbac.ResolvedScope, col string, startArg int) (string, []any) {
	if scope.Type == rbac.ScopeDirectReports && scope.EmployeeID != nil {
		return fmt.Sprintf(`(%s = $%d OR %s IN (SELECT ee.employee_id FROM employee_employments ee WHERE ee.manager_id = $%d AND ee.is_current))`,
			col, startArg, col, startArg), []any{*scope.EmployeeID}
	}
	return scope.SQLCondition(col, startArg)
}

func (r *Postgres) GetEmployeeContextByUser(ctx context.Context, userID uuid.UUID) (*domain.EmployeeContext, error) {
	return r.getEmployeeContext(ctx, `e.user_id = $1`, userID)
}

func (r *Postgres) GetEmployeeContextByID(ctx context.Context, employeeID uuid.UUID) (*domain.EmployeeContext, error) {
	return r.getEmployeeContext(ctx, `e.id = $1`, employeeID)
}

func (r *Postgres) getEmployeeContext(ctx context.Context, where string, arg any) (*domain.EmployeeContext, error) {
	var out domain.EmployeeContext
	var offID *uuid.UUID
	var offCode, offName, offAddr, offTZ *string
	var offLat, offLng *float64
	var offRadius *int

	err := r.q.QueryRow(ctx, `
		SELECT e.id, e.user_id, e.employee_code, e.full_name, e.employment_status,
		       o.id, o.code, o.name, o.address, o.latitude::float8, o.longitude::float8, o.geofence_radius_meters, o.timezone
		FROM employees e
		LEFT JOIN employee_employments ee ON ee.employee_id = e.id AND ee.is_current = TRUE
		LEFT JOIN office_locations o ON o.id = ee.office_location_id
		WHERE `+where, arg).Scan(
		&out.EmployeeID, &out.UserID, &out.EmployeeCode, &out.FullName, &out.Status,
		&offID, &offCode, &offName, &offAddr, &offLat, &offLng, &offRadius, &offTZ,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrEmployeeNotFound
	}
	if err != nil {
		return nil, err
	}
	if offID != nil && offCode != nil && offName != nil && offLat != nil && offLng != nil && offRadius != nil && offTZ != nil {
		addr := ""
		if offAddr != nil {
			addr = *offAddr
		}
		out.Office = &domain.OfficeSummary{
			ID:                   *offID,
			Code:                 *offCode,
			Name:                 *offName,
			Address:              addr,
			Latitude:             *offLat,
			Longitude:            *offLng,
			GeofenceRadiusMeters: *offRadius,
			Timezone:             *offTZ,
		}
	}
	return &out, nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func nullableIP(ip string) any {
	ip = strings.TrimSpace(ip)
	if ip == "" || net.ParseIP(ip) == nil {
		return nil
	}
	return ip
}

func escapeLike(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `%`, `\%`)
	s = strings.ReplaceAll(s, `_`, `\_`)
	return s
}
