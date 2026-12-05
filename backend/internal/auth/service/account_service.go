package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"

	"hris/internal/audit"
	"hris/internal/auth/domain"
	"hris/internal/httpx"
	"hris/internal/rbac"
	"hris/internal/security"
)

func (s *Service) Activate(ctx context.Context, token, newPassword string, acceptPrivacy bool) (*domain.ActivateResult, *domain.SessionTokens, error) {
	if !acceptPrivacy {
		return nil, nil, httpx.Validation(httpx.Detail{Field: "accept_privacy", Issue: "Persetujuan Pemberitahuan Privasi wajib diberikan"})
	}
	if err := security.ValidatePasswordPolicy(newPassword); err != nil {
		return nil, nil, httpx.Validation(httpx.Detail{Field: "new_password", Issue: err.Error()})
	}
	tokenHash := security.HashToken(token)
	// Validasi keberadaan token sebelum menjalankan Argon2id 64 MiB untuk mencegah DoS tanpa autentikasi.
	valid, err := s.repo.HasValidActivationToken(ctx, tokenHash)
	if err != nil {
		return nil, nil, err
	}
	if !valid {
		return nil, nil, errBadActivate
	}
	hash, err := security.HashPassword(newPassword)
	if err != nil {
		return nil, nil, err
	}
	var (
		userID       uuid.UUID
		requires2FA  bool
		tokenVersion int
		tokens       *domain.SessionTokens
	)
	err = s.repo.WithTx(ctx, func(tx domain.Repository) error {
		var err error
		userID, requires2FA, tokenVersion, err = tx.ActivateUserByToken(ctx, tokenHash, hash)
		if errors.Is(err, domain.ErrNotFound) {
			return errBadActivate
		}
		if err != nil {
			return err
		}
		if err := tx.LogAudit(ctx, audit.Entry{
			ActorUserID: &userID, Action: "ACCOUNT_ACTIVATED", EntityType: "USER", EntityID: &userID,
			Severity: audit.SeverityInfo,
		}); err != nil {
			return err
		}
		if err := tx.LogAudit(ctx, audit.Entry{
			ActorUserID: &userID, Action: "PRIVACY_NOTICE_ACCEPTED", EntityType: "USER", EntityID: &userID,
			Severity:  audit.SeverityInfo,
			NewValues: map[string]any{"version": s.cfg.PrivacyNoticeVersion, "accepted_at": time.Now().UTC().Format(time.RFC3339)},
		}); err != nil {
			return err
		}
		if requires2FA {
			tokens, err = s.startSession(ctx, tx, userID, security.StageSetup2FA, tokenVersion, nil)
			return err
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return &domain.ActivateResult{Requires2FASetup: requires2FA}, tokens, nil
}

// NewActivationLink menyimpan hash token aktivasi baru (berlaku 48 jam) dan mengembalikan tautan lengkap.
func (s *Service) NewActivationLink(ctx context.Context, userID uuid.UUID) (string, error) {
	raw, err := security.RandomToken()
	if err != nil {
		return "", err
	}
	ok, err := s.repo.SetActivationToken(ctx, userID, security.HashToken(raw), time.Now().Add(domain.ActivationTTL))
	if err != nil {
		return "", err
	}
	if !ok {
		return "", httpx.NewError(http.StatusConflict, "ALREADY_ACTIVATED", "Akun sudah diaktifkan.")
	}
	return fmt.Sprintf("%s/activate?token=%s", s.cfg.FrontendURL, raw), nil
}

func (s *Service) SendActivationEmail(email, name, link string) error {
	return s.mail.SendActivation(email, name, link)
}

func (s *Service) ChangePassword(ctx context.Context, p *rbac.Principal, current, next string) (*domain.SessionTokens, error) {
	if err := security.ValidatePasswordPolicy(next); err != nil {
		return nil, httpx.Validation(httpx.Detail{Field: "new_password", Issue: err.Error()})
	}
	u, err := s.repo.FindUserByID(ctx, p.UserID)
	if err != nil || u.PasswordHash == nil {
		return nil, httpx.ErrUnauthorized
	}
	if !security.VerifyPassword(current, *u.PasswordHash) {
		return nil, httpx.Validation(httpx.Detail{Field: "current_password", Issue: "Password saat ini salah"})
	}
	if current == next {
		return nil, httpx.Validation(httpx.Detail{Field: "new_password", Issue: "Password baru harus berbeda"})
	}
	hash, err := security.HashPassword(next)
	if err != nil {
		return nil, err
	}
	var tokens *domain.SessionTokens
	err = s.repo.WithTx(ctx, func(tx domain.Repository) error {
		if err := tx.UpdatePasswordHash(ctx, u.ID, hash); err != nil {
			return err
		}
		newVer, err := tx.BumpTokenVersion(ctx, u.ID)
		if err != nil {
			return err
		}
		if err := tx.RevokeAllUserTokens(ctx, u.ID); err != nil {
			return err
		}
		tokens, err = s.startSession(ctx, tx, u.ID, p.Stage, newVer, nil)
		if err != nil {
			return err
		}
		return tx.LogAudit(ctx, audit.Entry{
			ActorUserID: &u.ID, Action: "PASSWORD_CHANGED", EntityType: "USER", EntityID: &u.ID,
			Severity: audit.SeverityHigh,
		})
	})
	return tokens, err
}

// BootstrapSuperAdmin membuat Super Admin pertama dari env bila belum ada satu pun user.
func (s *Service) BootstrapSuperAdmin(ctx context.Context) error {
	if s.cfg.BootstrapEmail == "" || s.cfg.BootstrapPassword == "" {
		return nil
	}
	count, err := s.repo.CountUsers(ctx)
	if err != nil || count > 0 {
		return err
	}
	if err := security.ValidatePasswordPolicy(s.cfg.BootstrapPassword); err != nil {
		return fmt.Errorf("BOOTSTRAP_ADMIN_PASSWORD: %w", err)
	}
	hash, err := security.HashPassword(s.cfg.BootstrapPassword)
	if err != nil {
		return err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	if err := s.repo.CreateBootstrapSuperAdmin(ctx, id, s.cfg.BootstrapEmail, s.cfg.BootstrapName, hash); err != nil {
		return err
	}
	s.logf(ctx, nil, "SUPER_ADMIN_BOOTSTRAPPED", "USER", &id, audit.SeverityHigh, map[string]any{"email": s.cfg.BootstrapEmail})
	slog.Info("Super Admin awal dibuat", "email", s.cfg.BootstrapEmail)
	return nil
}
