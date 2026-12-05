// Package org: master organisasi (departemen, jabatan, lokasi kantor) dengan Layered Architecture.
package org

import (
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"

	"hris/internal/audit"
	"hris/internal/org/handler"
	"hris/internal/org/repository"
	"hris/internal/org/service"
	"hris/internal/rbac"
)

type Module struct {
	Service *service.Service
	Handler *handler.Handler
}

func New(pool *pgxpool.Pool, a *audit.Logger, mw *rbac.Middleware) *Module {
	svc := service.New(repository.NewPostgres(pool, a))
	return &Module{Service: svc, Handler: handler.New(svc, mw)}
}

func (m *Module) Register(mux *http.ServeMux) { m.Handler.Register(mux) }
