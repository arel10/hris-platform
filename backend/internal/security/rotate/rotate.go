// Package rotate menjalankan rotasi kunci enkripsi PII secara zero-downtime
// dari versi kunci AES lama ke versi aktif tanpa mengubah blind index.
package rotate

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"hris/internal/audit"
	"hris/internal/security"
)

type Options struct {
	DryRun      bool
	BatchSize   int
	ActorUserID *uuid.UUID
}

type Stats struct {
	TargetVersion      byte `json:"target_version"`
	DryRun             bool `json:"dry_run"`
	EmployeesScanned   int  `json:"employees_scanned"`
	EmployeesRotated   int  `json:"employees_rotated"`
	BankAccountsScan   int  `json:"bank_accounts_scanned"`
	BankAccountsRotate int  `json:"bank_accounts_rotated"`
	TaxProfilesScan    int  `json:"tax_profiles_scanned"`
	TaxProfilesRotate  int  `json:"tax_profiles_rotated"`
	UsersScanned       int  `json:"users_scanned"`
	UsersRotated       int  `json:"users_rotated"`
}

func (s Stats) TotalRotated() int {
	return s.EmployeesRotated + s.BankAccountsRotate + s.TaxProfilesRotate + s.UsersRotated
}

// Run memindai seluruh kolom terenkripsi pada database dan memperbarui baris dengan versi kunci lama.
func Run(ctx context.Context, pool *pgxpool.Pool, cipher *security.Cipher, auditLog *audit.Logger, opts Options) (Stats, error) {
	if opts.BatchSize <= 0 {
		opts.BatchSize = 200
	}
	stats := Stats{
		TargetVersion: cipher.CurrentVersion(),
		DryRun:        opts.DryRun,
	}

	if err := rotateEmployees(ctx, pool, cipher, opts, &stats); err != nil {
		return stats, fmt.Errorf("rotasi employees.national_id_enc: %w", err)
	}
	if err := rotateBankAccounts(ctx, pool, cipher, opts, &stats); err != nil {
		return stats, fmt.Errorf("rotasi employee_bank_accounts.account_number_enc: %w", err)
	}
	if err := rotateTaxProfiles(ctx, pool, cipher, opts, &stats); err != nil {
		return stats, fmt.Errorf("rotasi employee_tax_profiles: %w", err)
	}
	if err := rotateUserTOTP(ctx, pool, cipher, opts, &stats); err != nil {
		return stats, fmt.Errorf("rotasi users.totp_secret_enc: %w", err)
	}

	if !opts.DryRun && auditLog != nil && stats.TotalRotated() > 0 {
		if err := auditLog.Log(ctx, pool, audit.Entry{
			ActorUserID: opts.ActorUserID,
			Action:      "ENCRYPTION_KEYS_ROTATED",
			EntityType:  "SYSTEM",
			Severity:    audit.SeverityHigh,
			NewValues: map[string]any{
				"target_version":        int(stats.TargetVersion),
				"employees_rotated":     stats.EmployeesRotated,
				"bank_accounts_rotated": stats.BankAccountsRotate,
				"tax_profiles_rotated":  stats.TaxProfilesRotate,
				"users_rotated":         stats.UsersRotated,
				"total_rotated":         stats.TotalRotated(),
			},
		}); err != nil {
			return stats, fmt.Errorf("gagal mencatat audit rotasi kunci: %w", err)
		}
	}
	return stats, nil
}

func rotateEmployees(ctx context.Context, pool *pgxpool.Pool, cipher *security.Cipher, opts Options, stats *Stats) error {
	var afterID uuid.UUID
	for {
		rows, err := pool.Query(ctx, `SELECT id, national_id_enc FROM employees
			WHERE national_id_enc IS NOT NULL AND id > $1 ORDER BY id ASC LIMIT $2`, afterID, opts.BatchSize)
		if err != nil {
			return err
		}
		type item struct {
			id  uuid.UUID
			enc []byte
		}
		var batch []item
		for rows.Next() {
			var it item
			if err := rows.Scan(&it.id, &it.enc); err != nil {
				rows.Close()
				return err
			}
			batch = append(batch, it)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		if len(batch) == 0 {
			return nil
		}
		afterID = batch[len(batch)-1].id

		var updates []item
		for _, it := range batch {
			stats.EmployeesScanned++
			reenc, changed, err := cipher.Rotate(it.enc, security.AAD(it.id, "national_id"))
			if err != nil {
				return fmt.Errorf("employee %s: %w", it.id, err)
			}
			if changed {
				updates = append(updates, item{id: it.id, enc: reenc})
			}
		}
		if len(updates) == 0 {
			continue
		}
		if opts.DryRun {
			stats.EmployeesRotated += len(updates)
			continue
		}
		if err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			b := &pgx.Batch{}
			for _, u := range updates {
				b.Queue(`UPDATE employees SET national_id_enc = $2, updated_at = NOW() WHERE id = $1`, u.id, u.enc)
			}
			return execBatch(ctx, tx, b)
		}); err != nil {
			return err
		}
		stats.EmployeesRotated += len(updates)
	}
}

func rotateBankAccounts(ctx context.Context, pool *pgxpool.Pool, cipher *security.Cipher, opts Options, stats *Stats) error {
	var afterID uuid.UUID
	for {
		rows, err := pool.Query(ctx, `SELECT id, employee_id, account_number_enc FROM employee_bank_accounts
			WHERE account_number_enc IS NOT NULL AND id > $1 ORDER BY id ASC LIMIT $2`, afterID, opts.BatchSize)
		if err != nil {
			return err
		}
		type item struct {
			id    uuid.UUID
			empID uuid.UUID
			enc   []byte
		}
		var batch []item
		for rows.Next() {
			var it item
			if err := rows.Scan(&it.id, &it.empID, &it.enc); err != nil {
				rows.Close()
				return err
			}
			batch = append(batch, it)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		if len(batch) == 0 {
			return nil
		}
		afterID = batch[len(batch)-1].id

		var updates []item
		for _, it := range batch {
			stats.BankAccountsScan++
			reenc, changed, err := cipher.Rotate(it.enc, security.AAD(it.empID, "bank_account"))
			if err != nil {
				return fmt.Errorf("employee %s: %w", it.empID, err)
			}
			if changed {
				updates = append(updates, item{id: it.id, empID: it.empID, enc: reenc})
			}
		}
		if len(updates) == 0 {
			continue
		}
		if opts.DryRun {
			stats.BankAccountsRotate += len(updates)
			continue
		}
		if err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			b := &pgx.Batch{}
			for _, u := range updates {
				b.Queue(`UPDATE employee_bank_accounts SET account_number_enc = $2, updated_at = NOW() WHERE id = $1`, u.id, u.enc)
			}
			return execBatch(ctx, tx, b)
		}); err != nil {
			return err
		}
		stats.BankAccountsRotate += len(updates)
	}
}

func rotateTaxProfiles(ctx context.Context, pool *pgxpool.Pool, cipher *security.Cipher, opts Options, stats *Stats) error {
	var afterID uuid.UUID
	for {
		rows, err := pool.Query(ctx, `SELECT id, employee_id, npwp_enc, bpjs_kesehatan_no_enc, bpjs_ketenagakerjaan_no_enc
			FROM employee_tax_profiles
			WHERE (npwp_enc IS NOT NULL OR bpjs_kesehatan_no_enc IS NOT NULL OR bpjs_ketenagakerjaan_no_enc IS NOT NULL)
			  AND id > $1 ORDER BY id ASC LIMIT $2`, afterID, opts.BatchSize)
		if err != nil {
			return err
		}
		type item struct {
			id      uuid.UUID
			empID   uuid.UUID
			npwp    []byte
			bpjsKes []byte
			bpjsKet []byte
		}
		var batch []item
		for rows.Next() {
			var it item
			if err := rows.Scan(&it.id, &it.empID, &it.npwp, &it.bpjsKes, &it.bpjsKet); err != nil {
				rows.Close()
				return err
			}
			batch = append(batch, it)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		if len(batch) == 0 {
			return nil
		}
		afterID = batch[len(batch)-1].id

		var updates []item
		for _, it := range batch {
			stats.TaxProfilesScan++
			npwp, ch1, err := cipher.Rotate(it.npwp, security.AAD(it.empID, "npwp"))
			if err != nil {
				return fmt.Errorf("employee %s npwp: %w", it.empID, err)
			}
			kes, ch2, err := cipher.Rotate(it.bpjsKes, security.AAD(it.empID, "bpjs_kes"))
			if err != nil {
				return fmt.Errorf("employee %s bpjs_kes: %w", it.empID, err)
			}
			ket, ch3, err := cipher.Rotate(it.bpjsKet, security.AAD(it.empID, "bpjs_ket"))
			if err != nil {
				return fmt.Errorf("employee %s bpjs_ket: %w", it.empID, err)
			}
			if ch1 || ch2 || ch3 {
				updates = append(updates, item{id: it.id, empID: it.empID, npwp: npwp, bpjsKes: kes, bpjsKet: ket})
			}
		}
		if len(updates) == 0 {
			continue
		}
		if opts.DryRun {
			stats.TaxProfilesRotate += len(updates)
			continue
		}
		if err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			b := &pgx.Batch{}
			for _, u := range updates {
				b.Queue(`UPDATE employee_tax_profiles
					SET npwp_enc = $2, bpjs_kesehatan_no_enc = $3, bpjs_ketenagakerjaan_no_enc = $4, updated_at = NOW()
					WHERE id = $1`, u.id, u.npwp, u.bpjsKes, u.bpjsKet)
			}
			return execBatch(ctx, tx, b)
		}); err != nil {
			return err
		}
		stats.TaxProfilesRotate += len(updates)
	}
}

func rotateUserTOTP(ctx context.Context, pool *pgxpool.Pool, cipher *security.Cipher, opts Options, stats *Stats) error {
	var afterID uuid.UUID
	for {
		rows, err := pool.Query(ctx, `SELECT id, totp_secret_enc FROM users
			WHERE totp_secret_enc IS NOT NULL AND id > $1 ORDER BY id ASC LIMIT $2`, afterID, opts.BatchSize)
		if err != nil {
			return err
		}
		type item struct {
			id  uuid.UUID
			enc []byte
		}
		var batch []item
		for rows.Next() {
			var it item
			if err := rows.Scan(&it.id, &it.enc); err != nil {
				rows.Close()
				return err
			}
			batch = append(batch, it)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		if len(batch) == 0 {
			return nil
		}
		afterID = batch[len(batch)-1].id

		var updates []item
		for _, it := range batch {
			stats.UsersScanned++
			// AAD untuk TOTP menggunakan raw 16 byte user.ID (sesuai internal/auth/service/totp_service.go).
			reenc, changed, err := cipher.Rotate(it.enc, it.id[:])
			if err != nil {
				return fmt.Errorf("user %s totp: %w", it.id, err)
			}
			if changed {
				updates = append(updates, item{id: it.id, enc: reenc})
			}
		}
		if len(updates) == 0 {
			continue
		}
		if opts.DryRun {
			stats.UsersRotated += len(updates)
			continue
		}
		if err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			b := &pgx.Batch{}
			for _, u := range updates {
				b.Queue(`UPDATE users SET totp_secret_enc = $2, updated_at = NOW() WHERE id = $1`, u.id, u.enc)
			}
			return execBatch(ctx, tx, b)
		}); err != nil {
			return err
		}
		stats.UsersRotated += len(updates)
	}
}

func execBatch(ctx context.Context, tx pgx.Tx, b *pgx.Batch) error {
	br := tx.SendBatch(ctx, b)
	for range b.Len() {
		if _, err := br.Exec(); err != nil {
			_ = br.Close()
			return err
		}
	}
	return br.Close()
}
