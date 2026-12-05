// Package auth menyatukan wiring modul autentikasi, aktivasi akun, sesi, dan 2FA TOTP.
package auth

import (
	"context"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"hris/internal/audit"
	"hris/internal/auth/domain"
	"hris/internal/auth/handler"
	"hris/internal/auth/repository"
	"hris/internal/auth/service"
	"hris/internal/config"
	"hris/internal/httpx"
	"hris/internal/rbac"
	"hris/internal/security"
)

// Module adalah facade modul auth yang siap dipasang pada HTTP router utama.
type Module struct {
	Service *service.Service
	Handler *handler.Handler
}

// New merangkai seluruh layer modul auth (Postgres Repository -> Service -> HTTP Handler).
func New(pool *pgxpool.Pool, cfg *config.Config, jwt *security.JWTManager, cipher *security.Cipher,
	auditLogger *audit.Logger, mail domain.MailSender, loader domain.PrincipalLoader, mw *rbac.Middleware) *Module {
	repo := repository.NewPostgres(pool, auditLogger)
	svc := service.New(repo, cfg, jwt, cipher, mail, loader)
	h := handler.New(
		svc, mw,
		httpx.NewRateLimiter(30, time.Minute),    // login/2fa/activate per IP
		httpx.NewRateLimiter(10, 15*time.Minute), // login per (IP, email)
		httpx.NewRateLimiter(60, time.Minute),    // refresh per IP
		httpx.NewRateLimiter(10, 15*time.Minute), // change password per IP
		cfg.CookieDomain, cfg.CookieSecure,
	)
	return &Module{Service: svc, Handler: h}
}

// Close menghentikan seluruh background goroutine rate limiter modul auth.
func (m *Module) Close() {
	if m != nil && m.Handler != nil {
		m.Handler.Close()
	}
}

// Register memasang seluruh rute /auth/* pada mux.
func (m *Module) Register(mux *http.ServeMux) {
	m.Handler.Register(mux)
}

// BootstrapSuperAdmin mendelegasikan pembuatan Super Admin awal ke auth service.
func (m *Module) BootstrapSuperAdmin(ctx context.Context) error {
	return m.Service.BootstrapSuperAdmin(ctx)
}
