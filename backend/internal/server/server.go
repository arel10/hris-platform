package server

import (
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"hris/internal/admin"
	"hris/internal/audit"
	"hris/internal/auth"
	"hris/internal/config"
	"hris/internal/httpx"
	"hris/internal/mailer"
	"hris/internal/rbac"
	"hris/internal/security"
)

type App struct {
	Handler http.Handler
	Auth    *auth.Service
}

func New(cfg *config.Config, pool *pgxpool.Pool) (*App, error) {
	cipher, err := security.NewCipher(cfg.EncryptionKeys, cfg.EncryptionCurrent)
	if err != nil {
		return nil, err
	}
	jwt := security.NewJWTManager(cfg.JWTSecret)
	auditLog := audit.NewLogger()
	loader := rbac.NewLoader(pool)
	resolver := rbac.NewScopeResolver(nil) // diisi lookup employee pada Fase 1
	mw := rbac.NewMiddleware(pool, jwt, loader, resolver, auditLog)
	mail := mailer.New(cfg.SMTPAddr, cfg.MailFrom)

	authSvc := auth.NewService(pool, cfg, jwt, cipher, auditLog, mail, loader)
	authH := auth.NewHandler(authSvc, mw,
		httpx.NewRateLimiter(30, time.Minute),    // per IP
		httpx.NewRateLimiter(10, 15*time.Minute)) // per email
	adminH := admin.NewHandler(pool, auditLog, authSvc, mw)

	api := http.NewServeMux()
	authH.Register(api)
	adminH.Register(api)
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
	return &App{Handler: h, Auth: authSvc}, nil
}
