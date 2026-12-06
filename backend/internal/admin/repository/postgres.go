package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"hris/internal/admin/domain"
	"hris/internal/audit"
)

// dbtx adalah subset method pgxpool.Pool dan pgx.Tx untuk menjalankan query secara seragam.
type dbtx interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Postgres adalah implementasi domain.Repository berbasis PostgreSQL (pgx).
type Postgres struct {
	pool  *pgxpool.Pool
	q     dbtx
	audit *audit.Logger
}

var _ domain.Repository = (*Postgres)(nil)

func NewPostgres(pool *pgxpool.Pool, auditLogger *audit.Logger) *Postgres {
	return &Postgres{pool: pool, q: pool, audit: auditLogger}
}

func (r *Postgres) WithTx(ctx context.Context, fn func(txRepo domain.Repository) error) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		return fn(&Postgres{pool: r.pool, q: tx, audit: r.audit})
	})
}

func (r *Postgres) LogAudit(ctx context.Context, entry audit.Entry) error {
	return r.audit.Log(ctx, r.q, entry)
}

func mapPGError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrNotFound
	}
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok {
		switch pgErr.Code {
		case "23505":
			return domain.ErrDuplicate
		case "23503":
			return domain.ErrForeignKey
		}
	}
	return err
}
