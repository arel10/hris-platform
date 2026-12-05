package service

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/google/uuid"

	"hris/internal/audit"
	"hris/internal/auth/domain"
	"hris/internal/config"
	"hris/internal/httpx"
	"hris/internal/security"
)

var (
	errInvalidCreds = httpx.NewError(http.StatusUnauthorized, "INVALID_CREDENTIALS", "Email atau password salah.")
	errLocked       = httpx.NewError(http.StatusLocked, "ACCOUNT_LOCKED", "Akun dikunci sementara karena terlalu banyak percobaan gagal. Coba lagi dalam 15 menit.")
	errBadCode      = httpx.NewError(http.StatusUnauthorized, "INVALID_2FA_CODE", "Kode verifikasi tidak valid.")
	errBadActivate  = httpx.NewError(http.StatusBadRequest, "INVALID_ACTIVATION_TOKEN", "Tautan aktivasi tidak valid atau sudah kedaluwarsa.")
)

// Service menampung seluruh bisnis logic autentikasi, aktivasi akun, sesi, dan 2FA TOTP
// tanpa ketergantungan pada HTTP cookie writer maupun driver SQL.
type Service struct {
	repo   domain.Repository
	cfg    *config.Config
	jwt    *security.JWTManager
	cipher *security.Cipher
	mail   domain.MailSender
	loader domain.PrincipalLoader
}

func New(repo domain.Repository, cfg *config.Config, jwt *security.JWTManager, c *security.Cipher,
	m domain.MailSender, loader domain.PrincipalLoader) *Service {
	return &Service{repo: repo, cfg: cfg, jwt: jwt, cipher: c, mail: m, loader: loader}
}

func (s *Service) logf(ctx context.Context, actor *uuid.UUID, action, entity string, entityID *uuid.UUID, sev audit.Severity, nv any) {
	if err := s.repo.LogAudit(ctx, audit.Entry{
		ActorUserID: actor,
		Action:      action,
		EntityType:  entity,
		EntityID:    entityID,
		Severity:    sev,
		NewValues:   nv,
	}); err != nil {
		slog.Error("gagal menulis audit log", "action", action, "err", err)
	}
}

func (s *Service) me(ctx context.Context, userID uuid.UUID, stage security.Stage) (domain.MeDTO, error) {
	p, err := s.loader.Load(ctx, userID, stage)
	if err != nil {
		return domain.MeDTO{}, err
	}
	return domain.MeFromPrincipal(p), nil
}
