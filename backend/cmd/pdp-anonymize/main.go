package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"

	"hris/internal/audit"
	"hris/internal/config"
	"hris/internal/employee/domain"
	"hris/internal/employee/repository"
	"hris/internal/employee/service"
	"hris/internal/security"
	"hris/internal/storage"
	"hris/internal/store"
)

func main() {
	dryRun := flag.Bool("dry-run", true, "pratinjau kandidat anonimisasi tanpa mengubah data (default true; set --dry-run=false untuk eksekusi)")
	employeeCode := flag.String("employee-code", "", "opsional: targetkan satu employee_code spesifik")
	reason := flag.String("reason", "Anonimisasi otomatis pasca masa retensi pajak 10 tahun (UU PDP & UU KUP)", "alasan tertulis untuk dicatat di audit log")
	overrideRetention := flag.Bool("override-tax-retention", false, "izinkan anonimisasi sebelum 10 tahun (hanya dengan --employee-code & dasar hukum pada --reason)")
	flag.Parse()

	if err := run(*dryRun, strings.TrimSpace(*employeeCode), strings.TrimSpace(*reason), *overrideRetention); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

type candidate struct {
	EmployeeID       uuid.UUID `json:"employee_id"`
	EmployeeCode     string    `json:"employee_code"`
	EmploymentStatus string    `json:"employment_status"`
	ResignDate       *string   `json:"resign_date"`
}

func run(dryRun bool, empCode, reason string, overrideRetention bool) error {
	if overrideRetention && empCode == "" {
		return errors.New("--override-tax-retention hanya diizinkan bila --employee-code ditentukan secara eksplisit")
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	cipher, err := security.NewCipherWithBlindKey(cfg.EncryptionKeys, cfg.EncryptionCurrent, cfg.BlindIndexKey)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()

	pool, err := store.ConnectWithPool(ctx, cfg.DatabaseURL, 1, 4)
	if err != nil {
		return err
	}
	defer pool.Close()

	var docStore storage.ObjectStore = storage.Unavailable{}
	var selfieStore storage.ObjectStore = storage.Unavailable{}
	if m, merr := storage.NewMinIO(storage.Config{
		Endpoint: cfg.S3Endpoint, PublicEndpoint: cfg.S3PublicEndpoint,
		AccessKey: cfg.S3AccessKey, SecretKey: cfg.S3SecretKey,
		UseSSL: cfg.S3UseSSL, PublicUseSSL: cfg.S3PublicUseSSL,
		Bucket: cfg.S3Bucket, ServerSideEncryption: cfg.S3SSE, Region: cfg.S3Region,
	}); merr == nil {
		docStore = m
	}
	if sm, serr := storage.NewMinIO(storage.Config{
		Endpoint: cfg.S3Endpoint, PublicEndpoint: cfg.S3PublicEndpoint,
		AccessKey: cfg.S3AccessKey, SecretKey: cfg.S3SecretKey,
		UseSSL: cfg.S3UseSSL, PublicUseSSL: cfg.S3PublicUseSSL,
		Bucket: cfg.S3BucketSelfies, ServerSideEncryption: cfg.S3SSE, Region: cfg.S3Region,
	}); serr == nil {
		selfieStore = sm
	}

	cutoff := time.Now().UTC().AddDate(-domain.TaxRetentionYears, 0, 0)
	var candidates []candidate
	if empCode != "" {
		var c candidate
		var rdate *time.Time
		err := pool.QueryRow(ctx, `SELECT e.id, e.employee_code, e.employment_status, e.resign_date
			FROM employees e JOIN users u ON u.id = e.user_id
			WHERE upper(e.employee_code) = upper($1) AND u.disabled_reason <> 'PDP_ANONYMIZED'`, empCode).
			Scan(&c.EmployeeID, &c.EmployeeCode, &c.EmploymentStatus, &rdate)
		if err != nil {
			return fmt.Errorf("karyawan %s tidak ditemukan atau sudah dianonimkan: %w", empCode, err)
		}
		if rdate != nil {
			s := rdate.Format(domain.DateLayout)
			c.ResignDate = &s
		}
		candidates = append(candidates, c)
	} else {
		rows, err := pool.Query(ctx, `SELECT e.id, e.employee_code, e.employment_status, e.resign_date
			FROM employees e JOIN users u ON u.id = e.user_id
			WHERE e.employment_status IN ('RESIGNED','TERMINATED','RETIRED')
			  AND u.disabled_reason <> 'PDP_ANONYMIZED'
			  AND COALESCE(e.resign_date, e.updated_at::date) <= $1::date
			ORDER BY e.resign_date ASC NULLS LAST, e.employee_code ASC`, cutoff)
		if err != nil {
			return err
		}
		for rows.Next() {
			var c candidate
			var rdate *time.Time
			if err := rows.Scan(&c.EmployeeID, &c.EmployeeCode, &c.EmploymentStatus, &rdate); err != nil {
				rows.Close()
				return err
			}
			if rdate != nil {
				s := rdate.Format(domain.DateLayout)
				c.ResignDate = &s
			}
			candidates = append(candidates, c)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
	}

	if dryRun {
		out, _ := json.MarshalIndent(map[string]any{
			"dry_run":        true,
			"cutoff_date":    cutoff.Format(domain.DateLayout),
			"candidate_count": len(candidates),
			"candidates":     candidates,
		}, "", "  ")
		fmt.Println(string(out))
		return nil
	}

	svc := service.New(repository.NewPostgres(pool, audit.NewLogger()), cipher, docStore, nil)
	svc.SetSelfieStore(selfieStore)
	defer svc.Close()

	results := make([]*domain.AnonymizeResult, 0, len(candidates))
	for _, c := range candidates {
		res, err := svc.AnonymizePII(ctx, nil, c.EmployeeID, domain.AnonymizeInput{
			Reason:               reason,
			OverrideTaxRetention: overrideRetention,
		})
		if err != nil {
			return fmt.Errorf("gagal menganonimkan %s: %w", c.EmployeeCode, err)
		}
		results = append(results, res)
	}
	out, _ := json.MarshalIndent(map[string]any{
		"dry_run":          false,
		"anonymized_count": len(results),
		"results":          results,
	}, "", "  ")
	fmt.Println(string(out))
	return nil
}
