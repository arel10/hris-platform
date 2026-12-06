package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"hris/internal/audit"
	"hris/internal/org/domain"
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
			return domain.ErrDuplicate
		case "23503", "23514":
			return domain.ErrForeignKey
		}
	}
	return err
}

// filterWhere membangun klausa WHERE terparameter untuk pencarian kode/nama dan flag aktif.
func filterWhere(f domain.ListFilter, alias string, textCols ...string) (string, []any) {
	var conds []string
	var args []any
	if s := strings.TrimSpace(f.Search); s != "" {
		args = append(args, "%"+escapeLike(s)+"%")
		parts := make([]string, len(textCols))
		for i, c := range textCols {
			parts[i] = fmt.Sprintf(`%s.%s ILIKE $%d ESCAPE '\'`, alias, c, len(args))
		}
		conds = append(conds, "("+strings.Join(parts, " OR ")+")")
	}
	if f.Active != nil {
		args = append(args, *f.Active)
		conds = append(conds, fmt.Sprintf("%s.is_active = $%d", alias, len(args)))
	}
	if len(conds) == 0 {
		return "", args
	}
	return " WHERE " + strings.Join(conds, " AND "), args
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}
