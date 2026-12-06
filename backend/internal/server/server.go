package server

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"hris/internal/admin"
	"hris/internal/attendance"
	"hris/internal/audit"
	"hris/internal/auth"
	"hris/internal/config"
	"hris/internal/employee"
	"hris/internal/httpx"
	"hris/internal/leave"
	"hris/internal/mailer"
	"hris/internal/org"
	"hris/internal/payroll"
	"hris/internal/rbac"
	"hris/internal/report"
	"hris/internal/security"
	"hris/internal/storage"
)

type App struct {
	Handler http.Handler
	Auth    *auth.Module
	closeFn func()
}

// Close membersihkan seluruh resource latar belakang (rate limiter auth & employee, pruner token, goroutine email import).
func (a *App) Close() {
	if a != nil && a.closeFn != nil {
		a.closeFn()
	}
}

type Options struct {
	ObjectStore storage.ObjectStore
}

func New(cfg *config.Config, pool *pgxpool.Pool) (*App, error) {
	return NewWithOptions(cfg, pool, Options{})
}

func NewWithOptions(cfg *config.Config, pool *pgxpool.Pool, opts Options) (*App, error) {
	cipher, err := security.NewCipherWithBlindKey(cfg.EncryptionKeys, cfg.EncryptionCurrent, cfg.BlindIndexKey)
	if err != nil {
		return nil, err
	}
	jwt := security.NewJWTManager(cfg.JWTSecret)
	auditLog := audit.NewLogger()
	loader := rbac.NewLoader(pool)
	resolver := rbac.NewScopeResolver(rbac.NewPGEmployeeLookup(pool))
	mw := rbac.NewMiddleware(pool, jwt, loader, resolver, auditLog)
	mail := mailer.NewWithOptions(cfg.SMTPAddr, cfg.MailFrom, cfg.SMTPUser, cfg.SMTPPass, cfg.SMTPTLSMode)

	authMod := auth.New(pool, cfg, jwt, cipher, auditLog, mail, loader, mw)
	adminMod := admin.New(pool, auditLog, authMod.Service, mw)
	orgMod := org.New(pool, auditLog, mw)

	objStore := opts.ObjectStore
	selfieStore := opts.ObjectStore
	if objStore == nil {
		objStore = storage.Unavailable{}
		selfieStore = storage.Unavailable{}
		if m, err := storage.NewMinIO(storage.Config{
			Endpoint: cfg.S3Endpoint, PublicEndpoint: cfg.S3PublicEndpoint,
			AccessKey: cfg.S3AccessKey, SecretKey: cfg.S3SecretKey,
			UseSSL: cfg.S3UseSSL, PublicUseSSL: cfg.S3PublicUseSSL,
			Bucket: cfg.S3Bucket, Region: cfg.S3Region,
		}); err == nil {
			objStore = m
		} else if !errors.Is(err, storage.ErrNotConfigured) {
			slog.Error("gagal menginisialisasi MinIO/S3 object storage", "err", err)
			if cfg.Env == "production" {
				authMod.Close()
				return nil, err
			}
		}
		if sm, err := storage.NewMinIO(storage.Config{
			Endpoint: cfg.S3Endpoint, PublicEndpoint: cfg.S3PublicEndpoint,
			AccessKey: cfg.S3AccessKey, SecretKey: cfg.S3SecretKey,
			UseSSL: cfg.S3UseSSL, PublicUseSSL: cfg.S3PublicUseSSL,
			Bucket: cfg.S3BucketSelfies, Region: cfg.S3Region,
		}); err == nil {
			selfieStore = sm
		}
	}
	employeeMod := employee.New(pool, auditLog, cipher, objStore, authMod.Service, mw)
	attendanceMod := attendance.New(pool, auditLog, selfieStore, objStore, mail, cfg.FrontendURL, mw)
	leaveMod := leave.New(pool, auditLog, objStore, mail, cfg.FrontendURL, mw)
	payrollMod := payroll.New(pool, auditLog, cipher, objStore, mail, cfg.FrontendURL, mw)
	reportMod := report.New(pool, auditLog, mw)
	authMod.Handler.SetInboxProbe(leaveMod.Service.InboxProbe)

	// Jadwalkan pembersihan berkala refresh_tokens yang sudah lama kedaluwarsa agar tabel tidak tumbuh tak terbatas.
	pruneStop := make(chan struct{})
	go func() {
		ticker := time.NewTicker(6 * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				if n, err := authMod.Service.PruneExpiredTokens(ctx); err != nil {
					slog.Warn("gagal membersihkan refresh_tokens kedaluwarsa", "err", err)
				} else if n > 0 {
					slog.Info("membersihkan refresh_tokens kedaluwarsa", "deleted", n)
				}
				cancel()
			case <-pruneStop:
				return
			}
		}
	}()

	api := http.NewServeMux()
	authMod.Register(api)
	adminMod.Register(api)
	orgMod.Register(api)
	employeeMod.Register(api)
	attendanceMod.Register(api)
	leaveMod.Register(api)
	payrollMod.Register(api)
	reportMod.Register(api)
	api.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		pingCtx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := pool.Ping(pingCtx); err != nil {
			httpx.Fail(w, r, httpx.NewError(http.StatusServiceUnavailable, "UNHEALTHY", "database tidak tersedia"))
			return
		}
		httpx.JSON(w, r, http.StatusOK, map[string]any{"status": "ok"})
	})

	root := http.NewServeMux()
	root.Handle("/api/v1/", http.StripPrefix("/api/v1", api))
	root.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { httpx.Fail(w, r, httpx.ErrNotFound) })

	h := httpx.Chain(root,
		httpx.RequestContextWithProxies(cfg.TrustedProxies),
		httpx.AccessLog(),
		httpx.Recover(),
		httpx.SecurityHeaders(cfg.CookieSecure),
		httpx.OriginCheck(cfg.AllowedOrigins),
	)
	return &App{
		Handler: h,
		Auth:    authMod,
		closeFn: func() {
			close(pruneStop)
			authMod.Close()
			employeeMod.Close()
			attendanceMod.Close()
			leaveMod.Close()
			payrollMod.Close()
			reportMod.Close()
		},
	}, nil
}
