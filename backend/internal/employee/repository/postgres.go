package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"hris/internal/audit"
	"hris/internal/employee/domain"
)

type dbtx interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	SendBatch(ctx context.Context, b *pgx.Batch) pgx.BatchResults
}

type Postgres struct {
	pool  *pgxpool.Pool
	q     dbtx
	audit *audit.Logger
}

var _ domain.Repository = (*Postgres)(nil)

func NewPostgres(pool *pgxpool.Pool, a *audit.Logger) *Postgres {
	return &Postgres{pool: pool, q: pool, audit: a}
}

func (r *Postgres) WithTx(ctx context.Context, fn func(tx domain.Repository) error) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		return fn(&Postgres{pool: r.pool, q: tx, audit: r.audit})
	})
}

func (r *Postgres) LogAudit(ctx context.Context, e audit.Entry) error {
	return r.audit.Log(ctx, r.q, e)
}

var uniqueFields = map[string]string{
	"idx_users_email":                "email",
	"employees_employee_code_key":    "employee_code",
	"idx_employees_national_id_hash": "national_id",
	"idx_emp_employments_current":    "employment",
}

func mapErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrNotFound
	}
	if pg, ok := errors.AsType[*pgconn.PgError](err); ok {
		switch pg.Code {
		case "23505":
			f, ok := uniqueFields[pg.ConstraintName]
			if !ok {
				f = "data"
			}
			return &domain.DuplicateError{Field: f}
		case "23503", "23514":
			return domain.ErrReference
		}
	}
	return err
}
