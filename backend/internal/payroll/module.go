package payroll

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"hris/internal/audit"
	"hris/internal/httpx"
	"hris/internal/payroll/domain"
	"hris/internal/payroll/handler"
	"hris/internal/payroll/repository"
	"hris/internal/payroll/service"
	"hris/internal/rbac"
	"hris/internal/storage"
)

type Module struct {
	Service    *service.Service
	Handler    *handler.Handler
	heavyLimit *httpx.RateLimiter
}

func New(pool *pgxpool.Pool, auditLog *audit.Logger, cipher domain.Cipher, objStore storage.ObjectStore, notifier domain.Notifier, frontendURL string, mw *rbac.Middleware) *Module {
	repo := repository.NewPostgres(pool, auditLog)
	svc := service.New(repo, cipher, objStore, notifier, frontendURL, nil)
	recoverCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	if n, err := svc.RecoverStaleCalculations(recoverCtx); err != nil {
		slog.Warn("gagal memeriksa periode payroll CALCULATING yatim saat startup", "err", err)
	} else if n > 0 {
		slog.Warn("memulihkan periode payroll CALCULATING yatim ke DRAFT saat startup", "count", n)
	}
	cancel()
	heavyLimit := httpx.NewRateLimiter(15, time.Minute)
	h := handler.New(svc, mw, heavyLimit)
	return &Module{Service: svc, Handler: h, heavyLimit: heavyLimit}
}

func (m *Module) Register(mux *http.ServeMux) { m.Handler.Register(mux) }

func (m *Module) Close() {
	if m == nil {
		return
	}
	if m.Service != nil {
		m.Service.Close()
	}
	if m.heavyLimit != nil {
		m.heavyLimit.Stop()
	}
}
