package server

import (
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"

	"hris/internal/admin"
	"hris/internal/audit"
	"hris/internal/auth"
	"hris/internal/config"
	"hris/internal/employee"
	"hris/internal/httpx"
	"hris/internal/mailer"
	"hris/internal/org"
	"hris/internal/rbac"
	"hris/internal/security"
	"hris/internal/storage"
)

type App struct {
	Handler http.Handler
	Auth    *auth.Module
	closeFn func()
}

// Close membersihkan resource latar belakang (rate limiter & goroutine email import) saat shutdown.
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
	cipher, err := security.NewCipher(cfg.EncryptionKeys, cfg.EncryptionCurrent)
	if err != nil {
		return nil, err
	}
	jwt := security.NewJWTManager(cfg.JWTSecret)
	auditLog := audit.NewLogger()
	loader := rbac.NewLoader(pool)
	resolver := rbac.NewScopeResolver(rbac.NewPGEmployeeLookup(pool))
	mw := rbac.NewMiddleware(pool, jwt, loader, resolver, auditLog)
	mail := mailer.New(cfg.SMTPAddr, cfg.MailFrom)

	authMod := auth.New(pool, cfg, jwt, cipher, auditLog, mail, loader, mw)
	adminMod := admin.New(pool, auditLog, authMod.Service, mw)
	orgMod := org.New(pool, auditLog, mw)

	store := opts.ObjectStore
	if store == nil {
		store = storage.Unavailable{}
		if m, err := storage.NewMinIO(storage.Config{
			Endpoint: cfg.S3Endpoint, PublicEndpoint: cfg.S3PublicEndpoint,
			AccessKey: cfg.S3AccessKey, SecretKey: cfg.S3SecretKey,
			UseSSL: cfg.S3UseSSL, PublicUseSSL: cfg.S3PublicUseSSL, Bucket: cfg.S3Bucket,
		}); err == nil {
			store = m
		}
	}
	employeeMod := employee.New(pool, auditLog, cipher, store, authMod.Service, mw)

	api := http.NewServeMux()
	authMod.Register(api)
	adminMod.Register(api)
	orgMod.Register(api)
	employeeMod.Register(api)
	api.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		if err := pool.Ping(r.Context()); err != nil {
			httpx.Fail(w, r, httpx.NewError(http.StatusServiceUnavailable, "UNHEALTHY", "database tidak tersedia"))
			return
		}
		httpx.JSON(w, r, http.StatusOK, map[string]any{"status": "ok"})
	})

	root := http.NewServeMux()
	root.Handle("/api/v1/", http.StripPrefix("/api/v1", api))
	root.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { httpx.Fail(w, r, httpx.ErrNotFound) })

	h := httpx.Chain(root,
		httpx.RequestContext(),
		httpx.Recover(),
		httpx.SecurityHeaders(),
		httpx.OriginCheck(cfg.AllowedOrigins),
	)
	return &App{Handler: h, Auth: authMod, closeFn: employeeMod.Close}, nil
}
