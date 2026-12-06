// Package leave merakit modul Fase 3: jenis cuti, saldo & buku besar mutasi, pengajuan/revisi/pembatalan cuti,
// approval berjenjang (Manager -> HR) dengan delegasi & eskalasi SLA 48 jam kerja, kalender cuti, serta laporan/export.
package leave

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"hris/internal/audit"
	"hris/internal/httpx"
	"hris/internal/leave/domain"
	"hris/internal/leave/handler"
	"hris/internal/leave/repository"
	"hris/internal/leave/service"
	"hris/internal/rbac"
	"hris/internal/storage"
)

type Module struct {
	Service    *service.Service
	Handler    *handler.Handler
	heavyLimit *httpx.RateLimiter
	stopJob    chan struct{}
}

func New(pool *pgxpool.Pool, auditLog *audit.Logger, docStore storage.ObjectStore, notifier domain.Notifier, frontendURL string, mw *rbac.Middleware) *Module {
	repo := repository.NewPostgres(pool, auditLog)
	svc := service.NewWithNotifier(repo, docStore, notifier, frontendURL, time.Now)
	heavyLimit := httpx.NewRateLimiter(15, time.Minute)
	stopJob := make(chan struct{})

	// Job berkala tiap 1 jam: eskalasi SLA 48 jam kerja ke HR & hangus akhir tahun otomatis di awal Januari.
	go func() {
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
				if _, err := svc.SendSLAReminders(ctx); err != nil {
					slog.Warn("gagal menjalankan job pengingat SLA cuti", "err", err)
				}
				if _, err := svc.EscalateOverdueSteps(ctx); err != nil {
					slog.Warn("gagal menjalankan job eskalasi SLA cuti", "err", err)
				}
				if _, err := svc.RunScheduledYearEndIfNeeded(ctx); err != nil {
					slog.Warn("gagal menjalankan job tutup tahun cuti", "err", err)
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
