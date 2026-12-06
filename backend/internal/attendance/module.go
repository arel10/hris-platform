// Package attendance merakit modul Fase 2: absensi harian (geofence + selfie), koreksi, lembur PP 35/2021, jadwal & hari libur, serta rekap/export.
package attendance

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"hris/internal/attendance/domain"
	"hris/internal/attendance/handler"
	"hris/internal/attendance/repository"
	"hris/internal/attendance/service"
	"hris/internal/audit"
	"hris/internal/httpx"
	"hris/internal/rbac"
	"hris/internal/storage"
)

type Module struct {
	Service    *service.Service
	Handler    *handler.Handler
	heavyLimit *httpx.RateLimiter
	stopJob    chan struct{}
}

func New(pool *pgxpool.Pool, auditLog *audit.Logger, selfieStore, docStore storage.ObjectStore, notifier domain.Notifier, frontendURL string, mw *rbac.Middleware) *Module {
	repo := repository.NewPostgres(pool, auditLog)
	svc := service.NewWithNotifier(repo, selfieStore, docStore, notifier, frontendURL, time.Now)
	heavyLimit := httpx.NewRateLimiter(15, time.Minute)
	stopJob := make(chan struct{})

	// Job berkala tiap 1 jam untuk menandai record hari sebelumnya yang lupa check-out sebagai INCOMPLETE.
	go func() {
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
				if _, err := svc.MarkIncompletePreviousDays(ctx); err != nil {
					slog.Warn("gagal menjalankan job penandaan INCOMPLETE", "err", err)
				}
				cancel()
			case <-stopJob:
				return
			}
		}
	}()

	return &Module{
		Service:    svc,
		Handler:    handler.New(svc, mw, heavyLimit),
		heavyLimit: heavyLimit,
		stopJob:    stopJob,
	}
}

func (m *Module) Register(mux *http.ServeMux) {
	m.Handler.Register(mux)
}

func (m *Module) Close() {
	if m == nil {
		return
	}
	if m.stopJob != nil {
		close(m.stopJob)
		m.stopJob = nil
	}
	if m.heavyLimit != nil {
		m.heavyLimit.Stop()
	}
}
