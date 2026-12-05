package service

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"hris/internal/audit"
	"hris/internal/auth/domain"
	"hris/internal/httpx"
	"hris/internal/security"
)

// startSession menerbitkan access token (berversi) + refresh token (family baru atau lanjutan rotasi).
func (s *Service) startSession(ctx context.Context, repo domain.Repository, userID uuid.UUID, stage security.Stage, tokenVersion int, family *uuid.UUID) (*domain.SessionTokens, error) {
	access, err := s.jwt.IssueVersioned(userID, stage, security.AccessTTL, tokenVersion)
	if err != nil {
		return nil, err
	}
	raw, err := security.RandomToken()
	if err != nil {
		return nil, err
	}
	fam := uuid.New()
	if family != nil {
		fam = *family
	}
	ri := httpx.InfoFrom(ctx)
	id, err := uuid.NewV7()
	if err != nil {
		return nil, err
	}
	err = repo.InsertRefreshToken(ctx, domain.NewRefreshTokenInput{
		ID:        id,
		UserID:    userID,
		TokenHash: security.HashToken(raw),
		FamilyID:  fam,
		IP:        ri.IP,
		UserAgent: ri.UserAgent,
		ExpiresAt: time.Now().Add(domain.RefreshTTL),
	})
	if err != nil {
		return nil, err
	}
	return &domain.SessionTokens{AccessToken: access, RefreshToken: raw}, nil
}

func (s *Service) Refresh(ctx context.Context, raw string) (*domain.MeDTO, *domain.SessionTokens, error) {
	if raw == "" {
		return nil, nil, httpx.ErrUnauthorized
	}
	clear := &domain.SessionTokens{ClearAll: true}
	tokenHash := security.HashToken(raw)

	var (
		userID        uuid.UUID
		stage         security.Stage
		tokens        *domain.SessionTokens
		clearRequired bool
		reuseDetected bool
		reuseFamilyID uuid.UUID
	)

	err := s.repo.WithTx(ctx, func(tx domain.Repository) error {
		// FOR UPDATE menserialisasi rotasi paralel sehingga replay konkuren tetap terdeteksi sebagai token reuse.
		rt, err := tx.FindRefreshTokenByHashForUpdate(ctx, tokenHash)
		if errors.Is(err, domain.ErrNotFound) {
			clearRequired = true
			return httpx.ErrUnauthorized
		}
		if err != nil {
			return err
		}
		if rt.RevokedAt != nil {
			// Token reuse: cabut seluruh keluarga sesi secara atomik.
			if err := tx.RevokeRefreshTokenFamily(ctx, rt.FamilyID); err != nil {
				return err
			}
			reuseDetected = true
			reuseFamilyID = rt.FamilyID
			userID = rt.UserID
			clearRequired = true
			return nil
		}
		if time.Now().After(rt.ExpiresAt) {
			clearRequired = true
			return httpx.ErrUnauthorized
		}
		ok, err := tx.RevokeRefreshTokenByID(ctx, rt.ID)
		if err != nil {
			return err
		}
		if !ok {
			if err := tx.RevokeRefreshTokenFamily(ctx, rt.FamilyID); err != nil {
				return err
			}
			reuseDetected = true
			reuseFamilyID = rt.FamilyID
			userID = rt.UserID
			clearRequired = true
			return nil
		}
		u, err := tx.FindUserByID(ctx, rt.UserID)
		if err != nil || u.Status != "ACTIVE" {
			clearRequired = true
			return httpx.ErrUnauthorized
		}
		userID = rt.UserID
		stage = u.Stage()
		tokens, err = s.startSession(ctx, tx, rt.UserID, stage, u.TokenVersion, &rt.FamilyID)
		return err
	})
	if reuseDetected {
		s.logf(ctx, &userID, "REFRESH_TOKEN_REUSE_DETECTED", "USER", &userID, audit.SeverityHigh, map[string]any{"family_id": reuseFamilyID})
		return nil, clear, httpx.ErrUnauthorized
	}
	if err != nil {
		if clearRequired {
			return nil, clear, err
		}
		return nil, nil, err
	}
	me, err := s.me(ctx, userID, stage)
	if err != nil {
		return nil, nil, err
	}
	return &me, tokens, nil
}

func (s *Service) Logout(ctx context.Context, raw string) *domain.SessionTokens {
	clear := &domain.SessionTokens{ClearAll: true}
	if raw == "" {
		return clear
	}
	rt, err := s.repo.FindRefreshTokenByHash(ctx, security.HashToken(raw))
	if err != nil {
		return clear
	}
	if err := s.repo.RevokeRefreshTokenFamily(ctx, rt.FamilyID); err != nil {
		slog.Error("gagal mencabut family refresh token saat logout", "err", err, "user_id", rt.UserID)
	}
	// Naikkan token_version agar access JWT yang masih aktif (maks 15 menit) langsung tidak berlaku.
	if _, err := s.repo.BumpTokenVersion(ctx, rt.UserID); err != nil {
		slog.Error("gagal menaikkan token_version saat logout", "err", err, "user_id", rt.UserID)
	}
	s.logf(ctx, &rt.UserID, "LOGOUT", "USER", &rt.UserID, audit.SeverityInfo, nil)
	return clear
}

// PruneExpiredTokens membersihkan baris refresh_tokens yang sudah lama kedaluwarsa.
func (s *Service) PruneExpiredTokens(ctx context.Context) (int64, error) {
	return s.repo.PruneExpiredRefreshTokens(ctx)
}
