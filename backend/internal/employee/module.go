// Package employee: manajemen karyawan (profil, pekerjaan, rekening & pajak, dokumen, import/export).
package employee

import (
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"hris/internal/audit"
	"hris/internal/employee/domain"
	"hris/internal/employee/handler"
	"hris/internal/employee/repository"
	"hris/internal/employee/service"
	"hris/internal/httpx"
	"hris/internal/rbac"
	"hris/internal/security"
	"hris/internal/storage"
)

type Module struct {
	Service    *service.Service
	Handler    *handler.Handler
	heavyLimit *httpx.RateLimiter
}

func New(pool *pgxpool.Pool, a *audit.Logger, c *security.Cipher, store storage.ObjectStore,
	activation domain.ActivationSender, mw *rbac.Middleware) *Module {
	svc := service.New(repository.NewPostgres(pool, a), c, store, activation)
	lim := httpx.NewRateLimiter(30, time.Minute)
	return &Module{Service: svc, Handler: handler.New(svc, mw, lim), heavyLimit: lim}
}

func (m *Module) Register(mux *http.ServeMux) { m.Handler.Register(mux) }

// SetSelfieStore meneruskan storage bucket selfie agar anonimisasi UU PDP ikut membersihkan foto selfie.
func (m *Module) SetSelfieStore(st storage.ObjectStore) { m.Service.SetSelfieStore(st) }

// Close menghentikan rate limiter dan menunggu pekerjaan latar belakang selesai sebelum server berhenti.
func (m *Module) Close() {
	if m.heavyLimit != nil {
		m.heavyLimit.Stop()
	}
	m.Service.Close()
}
