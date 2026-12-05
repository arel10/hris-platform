package service

import (
	"context"
	"errors"
	"net/mail"
	"strings"
	"time"

	"github.com/google/uuid"

	"hris/internal/audit"
	"hris/internal/auth/domain"
	"hris/internal/security"
)

func safeEmailForAudit(email string) string {
	if len(email) > 254 {
		return "(invalid)"
	}
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email {
		return "(invalid)"
	}
	return email
}

func (s *Service) Login(ctx context.Context, email, password string) (*domain.LoginResult, *domain.SessionTokens, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	u, err := s.repo.FindUserByEmail(ctx, email)
	if errors.Is(err, domain.ErrNotFound) {
		security.BurnPasswordCheck(password)
		s.logf(ctx, nil, "LOGIN_FAILED", "AUTH", nil, audit.SeverityInfo, map[string]any{"email": safeEmailForAudit(email), "reason": "unknown_user"})
		return nil, nil, errInvalidCreds
	}
	if err != nil {
		return nil, nil, err
	}

	if u.Status == "LOCKED" {
		if u.LockedUntil != nil && u.LockedUntil.After(time.Now()) {
			s.logf(ctx, &u.ID, "LOGIN_BLOCKED", "USER", &u.ID, audit.SeverityInfo, map[string]any{"reason": "locked"})
			return nil, nil, errLocked
		}
		unlocked, err := s.repo.UnlockUser(ctx, u.ID)
		if err != nil {
			return nil, nil, err
		}
		if !unlocked {
			// Akun mungkin baru saja dinonaktifkan oleh admin secara paralel.
			security.BurnPasswordCheck(password)
			return nil, nil, errInvalidCreds
		}
		u.Status = "ACTIVE"
	}
	if u.Status != "ACTIVE" || u.PasswordHash == nil {
		security.BurnPasswordCheck(password)
		s.logf(ctx, &u.ID, "LOGIN_FAILED", "USER", &u.ID, audit.SeverityInfo, map[string]any{"reason": "status_" + strings.ToLower(u.Status)})
		return nil, nil, errInvalidCreds
	}
	if !security.VerifyPassword(password, *u.PasswordHash) {
		if err := s.registerFailure(ctx, u.ID, "wrong_password"); err != nil {
			return nil, nil, err
		}
		return nil, nil, errInvalidCreds
	}

	if u.TOTPEnabled {
		tok, err := s.jwt.IssueVersioned(u.ID, security.StagePending2FA, security.PendingTTL, u.TokenVersion)
		if err != nil {
			return nil, nil, err
		}
		return &domain.LoginResult{Requires2FA: true, TempToken: tok}, &domain.SessionTokens{PendingToken: tok}, nil
	}

	stage := u.Stage()
	if err := s.repo.MarkLoginSuccess(ctx, u.ID); err != nil {
		return nil, nil, err
	}
	tokens, err := s.startSession(ctx, s.repo, u.ID, stage, u.TokenVersion, nil)
	if err != nil {
		return nil, nil, err
	}
	s.logf(ctx, &u.ID, "LOGIN_SUCCESS", "USER", &u.ID, audit.SeverityInfo, map[string]any{"stage": string(stage), "two_factor": false})
	me, err := s.me(ctx, u.ID, stage)
	if err != nil {
		return nil, nil, err
	}
	return &domain.LoginResult{Requires2FASetup: stage == security.StageSetup2FA, Me: &me}, tokens, nil
}

// registerFailure menaikkan counter gagal dan mengunci akun secara atomik setelah batas tercapai.
// Tidak mencabut sesi aktif pada perangkat lain agar penyerang tanpa kredensial tidak dapat melakukan forced-logout DoS.
func (s *Service) registerFailure(ctx context.Context, userID uuid.UUID, reason string) error {
	return s.repo.WithTx(ctx, func(tx domain.Repository) error {
		attempts, err := tx.IncrementFailedAttempts(ctx, userID)
		if errors.Is(err, domain.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := tx.LogAudit(ctx, audit.Entry{
			ActorUserID: &userID, Action: "LOGIN_FAILED", EntityType: "USER", EntityID: &userID,
			Severity: audit.SeverityInfo, NewValues: map[string]any{"reason": reason, "attempts": attempts},
		}); err != nil {
			return err
		}
		if attempts >= domain.MaxFailedAttempts {
			if err := tx.LockUserUntil(ctx, userID, time.Now().Add(domain.LockDuration)); err != nil {
				return err
			}
			return tx.LogAudit(ctx, audit.Entry{
				ActorUserID: &userID, Action: "ACCOUNT_LOCKED", EntityType: "USER", EntityID: &userID,
				Severity: audit.SeverityHigh, NewValues: map[string]any{"locked_minutes": int(domain.LockDuration.Minutes())},
			})
		}
		return nil
	})
}
