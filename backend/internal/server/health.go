package server

import (
	"context"
	"math"
	"net/http"
	"runtime"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"hris/internal/buildinfo"
	"hris/internal/config"
	"hris/internal/httpx"
	"hris/internal/rbac"
	"hris/internal/security"
	"hris/internal/storage"
)

type healthDeps struct {
	cfg          *config.Config
	pool         *pgxpool.Pool
	startedAt    time.Time
	docStore     storage.ObjectStore
	selfieStore  storage.ObjectStore
	payslipStore storage.ObjectStore
}

func registerHealthRoutes(api *http.ServeMux, mw *rbac.Middleware, d healthDeps) {
	// Liveness probe: cepat, tanpa ketergantungan I/O eksternal.
	api.HandleFunc("GET /livez", func(w http.ResponseWriter, r *http.Request) {
		httpx.JSON(w, r, http.StatusOK, map[string]any{"status": "ok"})
	})

	// Kompatibel mundur dengan healthcheck lama (cek koneksi DB).
	api.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		pingCtx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := d.pool.Ping(pingCtx); err != nil {
			httpx.Fail(w, r, httpx.NewError(http.StatusServiceUnavailable, "UNHEALTHY", "database tidak tersedia"))
			return
		}
		httpx.JSON(w, r, http.StatusOK, map[string]any{"status": "ok"})
	})

	// Readiness probe: cek DB + kesiapan object storage bila terkonfigurasi.
	api.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		checkCtx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()

		checks := map[string]string{
			"database": "ok",
			"storage":  "disabled",
		}
		healthy := true
		if err := d.pool.Ping(checkCtx); err != nil {
			checks["database"] = "error"
			healthy = false
		}
		if st := checkStorageReadiness(checkCtx, d.docStore, d.selfieStore, d.payslipStore); st != "" {
			checks["storage"] = st
			if st == "error" {
				healthy = false
			}
		}
		if !healthy {
			httpx.JSON(w, r, http.StatusServiceUnavailable, map[string]any{
				"status": "unhealthy",
				"checks": checks,
			})
			return
		}
		httpx.JSON(w, r, http.StatusOK, map[string]any{
			"status": "ok",
			"checks": checks,
		})
	})

	// Diagnostik operasional terproteksi khusus Super Admin (system.manage).
	api.Handle("GET /system/health", mw.Authenticate(security.StageFull)(mw.RequireAll("system.manage")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		checkCtx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()

		dbStatus := "ok"
		if err := d.pool.Ping(checkCtx); err != nil {
			dbStatus = "error"
		}
		var migrationsApplied int
		var latestMigration string
		_ = d.pool.QueryRow(checkCtx,
			`SELECT COUNT(*), COALESCE(MAX(version), '') FROM schema_migrations`).Scan(&migrationsApplied, &latestMigration)

		st := d.pool.Stat()
		storageStatus := checkStorageReadiness(checkCtx, d.docStore, d.selfieStore, d.payslipStore)
		if storageStatus == "" {
			storageStatus = "disabled"
		}

		var mem runtime.MemStats
		runtime.ReadMemStats(&mem)
		roundMB := func(b uint64) float64 {
			return math.Round((float64(b)/(1024*1024))*100) / 100
		}

		overall := "ok"
		if dbStatus != "ok" || storageStatus == "error" {
			overall = "degraded"
		}

		httpx.JSON(w, r, http.StatusOK, map[string]any{
			"status":         overall,
			"env":            d.cfg.Env,
			"started_at":     d.startedAt.Format(time.RFC3339),
			"uptime_seconds": int64(time.Since(d.startedAt).Seconds()),
			"build":          buildinfo.Get(),
			"database": map[string]any{
				"status":             dbStatus,
				"total_conns":        st.TotalConns(),
				"idle_conns":         st.IdleConns(),
				"acquired_conns":     st.AcquiredConns(),
				"max_conns":          st.MaxConns(),
				"migrations_applied": migrationsApplied,
				"latest_migration":   latestMigration,
			},
			"storage": map[string]any{
				"configured":       storageStatus != "disabled",
				"status":           storageStatus,
				"documents_bucket": d.cfg.S3Bucket,
				"selfies_bucket":   d.cfg.S3BucketSelfies,
				"payslips_bucket":  d.cfg.S3BucketPayslips,
				"sse_enabled":      d.cfg.S3SSE == "AES256",
			},
			"runtime": map[string]any{
				"goroutines": runtime.NumGoroutine(),
				"alloc_mb":   roundMB(mem.Alloc),
				"sys_mb":     roundMB(mem.Sys),
				"num_gc":     mem.NumGC,
			},
			"security": map[string]any{
				"cookie_secure":              d.cfg.CookieSecure,
				"encryption_current_version": int(d.cfg.EncryptionCurrent),
				"encryption_key_count":       len(d.cfg.EncryptionKeys),
				"blind_index_isolated":       len(d.cfg.BlindIndexKey) == 32,
				"smtp_tls_mode":              d.cfg.SMTPTLSMode,
				"trusted_proxies_count":      len(d.cfg.TrustedProxies),
			},
		})
	}))))
}

func checkStorageReadiness(ctx context.Context, stores ...storage.ObjectStore) string {
	checked := false
	seen := make(map[storage.HealthChecker]struct{}, len(stores))
	for _, s := range stores {
		hc, ok := s.(storage.HealthChecker)
		if !ok {
			continue
		}
		if _, dup := seen[hc]; dup {
			continue
		}
		seen[hc] = struct{}{}
		checked = true
		if err := hc.HealthCheck(ctx); err != nil {
			return "error"
		}
	}
	if !checked {
		return "disabled"
	}
	return "ok"
}
