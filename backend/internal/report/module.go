package report

import (
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"hris/internal/audit"
	"hris/internal/httpx"
	"hris/internal/rbac"
	"hris/internal/report/handler"
	"hris/internal/report/repository"
	"hris/internal/report/service"
)

type Module struct {
	Service    *service.Service
	Handler    *handler.Handler
	heavyLimit *httpx.RateLimiter
}

func New(pool *pgxpool.Pool, auditLog *audit.Logger, mw *rbac.Middleware) *Module {
	repo := repository.NewPostgres(pool, auditLog)
	svc := service.New(repo)
	heavyLimit := httpx.NewRateLimiter(15, time.Minute)
	h := handler.New(svc, mw, heavyLimit)
	return &Module{Service: svc, Handler: h, heavyLimit: heavyLimit}
}

func (m *Module) Register(mux *http.ServeMux) { m.Handler.Register(mux) }

func (m *Module) Close() {
	if m != nil && m.heavyLimit != nil {
		m.heavyLimit.Stop()
	}
}
