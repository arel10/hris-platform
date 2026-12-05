package store

import (
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const startupLockID int64 = 727274001

func Connect(ctx context.Context, url string) (*pgxpool.Pool, error) {
	return ConnectWithPool(ctx, url, 0, 0)
}

// ConnectWithPool membuka koneksi pool dengan menghormati parameter URL sekaligus mendukung override eksplisit
// DB_MIN_CONNS/DB_MAX_CONNS serta memasang ConnectTimeout & statement_timeout agar query tidak menggantung.
func ConnectWithPool(ctx context.Context, url string, minConns, maxConns int32) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, err
	}
	if minConns > 0 {
		cfg.MinConns = minConns
	} else if !strings.Contains(url, "pool_min_conns") {
		cfg.MinConns = 2
	}
	if maxConns > 0 {
		cfg.MaxConns = maxConns
	} else if !strings.Contains(url, "pool_max_conns") {
		cfg.MaxConns = 20
	}
	if cfg.ConnConfig.ConnectTimeout == 0 {
		cfg.ConnConfig.ConnectTimeout = 5 * time.Second
	}
	if cfg.ConnConfig.RuntimeParams == nil {
		cfg.ConnConfig.RuntimeParams = map[string]string{}
	}
	if _, ok := cfg.ConnConfig.RuntimeParams["statement_timeout"]; !ok {
		cfg.ConnConfig.RuntimeParams["statement_timeout"] = "30000"
	}
	if _, ok := cfg.ConnConfig.RuntimeParams["idle_in_transaction_session_timeout"]; !ok {
		cfg.ConnConfig.RuntimeParams["idle_in_transaction_session_timeout"] = "60000"
	}
	cfg.MaxConnLifetime = 30 * time.Minute
	cfg.MaxConnIdleTime = 5 * time.Minute
	cfg.HealthCheckPeriod = time.Minute

	connectCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	pool, err := pgxpool.NewWithConfig(connectCtx, cfg)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(connectCtx); err != nil {
		pool.Close()
		return nil, err
	}
	return pool, nil
}

// WithStartupLock menjalankan inisialisasi (migrasi, seed RBAC, bootstrap super admin) secara eksklusif
// lintas replika menggunakan pg_advisory_lock.
func WithStartupLock(ctx context.Context, pool *pgxpool.Pool, fn func() error) error {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()

	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock($1)`, startupLockID); err != nil {
		return err
	}
	defer conn.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, startupLockID)
	return fn()
}

// Migrate menjalankan file *.sql berurutan yang belum tercatat di schema_migrations.
// File dengan header baris pertama "-- no-transaction" dijalankan di luar transaksi (untuk CREATE INDEX CONCURRENTLY).
func Migrate(ctx context.Context, pool *pgxpool.Pool, migrations fs.FS) error {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()

	const migrateLockID int64 = 727274002
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock($1)`, migrateLockID); err != nil {
		return err
	}
	defer conn.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, migrateLockID)

	if _, err := conn.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version TEXT PRIMARY KEY, applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW())`); err != nil {
		return err
	}

	entries, err := fs.Glob(migrations, "*.sql")
	if err != nil {
		return err
	}
	sort.Strings(entries)
	for _, name := range entries {
		var exists bool
		if err := conn.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE version=$1)`, name).Scan(&exists); err != nil {
			return err
		}
		if exists {
			continue
		}
		body, err := fs.ReadFile(migrations, name)
		if err != nil {
			return err
		}
		sqlText := string(body)
		if strings.HasPrefix(strings.TrimSpace(sqlText), "-- no-transaction") {
			if _, err := conn.Exec(ctx, sqlText); err != nil {
				return fmt.Errorf("migrasi %s gagal: %w", name, err)
			}
			if _, err := conn.Exec(ctx, `INSERT INTO schema_migrations(version) VALUES ($1)`, name); err != nil {
				return err
			}
		} else {
			tx, err := conn.Begin(ctx)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, sqlText); err != nil {
				_ = tx.Rollback(ctx)
				return fmt.Errorf("migrasi %s gagal: %w", name, err)
			}
			if _, err := tx.Exec(ctx, `INSERT INTO schema_migrations(version) VALUES ($1)`, name); err != nil {
				_ = tx.Rollback(ctx)
				return err
			}
			if err := tx.Commit(ctx); err != nil {
				return err
			}
		}
		slog.Info("migrasi diterapkan", "version", strings.TrimSuffix(name, ".sql"))
	}
	return nil
}
