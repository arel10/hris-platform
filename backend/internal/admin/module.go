// Package admin menyatukan wiring modul administrasi sistem (domain, repository, service, handler).
package admin

import (
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"

	"hris/internal/admin/domain"
	"hris/internal/admin/handler"
	"hris/internal/admin/repository"
	"hris/internal/admin/service"
	"hris/internal/audit"
	"hris/internal/rbac"
)

// Module adalah facade modul admin yang siap dipasang pada HTTP router utama.
type Module struct {
	Service *service.Service
	Handler *handler.Handler
}

// New merangkai seluruh layer modul admin (Postgres Repository -> Service -> HTTP Handler).
func New(pool *pgxpool.Pool, auditLogger *audit.Logger, activation domain.ActivationSender, mw *rbac.Middleware) *Module {
	repo := repository.NewPostgres(pool, auditLogger)
	svc := service.New(repo, activation)
	h := handler.New(svc, mw)
	return &Module{Service: svc, Handler: h}
}

// Register memasang seluruh rute /system/* pada mux.
func (m *Module) Register(mux *http.ServeMux) {
	m.Handler.Register(mux)
}
