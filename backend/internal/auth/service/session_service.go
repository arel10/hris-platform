package service

import (
	"context"
	"time"

	"github.com/google/uuid"

	"hris/internal/audit"
	"hris/internal/auth/domain"
	"hris/internal/httpx"
	"hris/internal/security"
)

// startSession menerbitkan access token + refresh token (family baru atau lanjutan rotasi).
func (s *Service) startSession(ctx context.Context, repo domain.Repository, userID uuid.UUID, stage security.Stage, family *uuid.UUID) (*domain.SessionTokens, error) {
	access, err := s.jwt.Issue(userID, stage, security.AccessTTL)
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
	id, _ := uuid.NewV7()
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
	rt, err := s.repo.FindRefreshTokenByHash(ctx, security.HashToken(raw))
	if err != nil {
		return nil, clear, httpx.ErrUnauthorized
	}
	if rt.RevokedAt != nil {
		// Token reuse: cabut seluruh keluarga sesi.
		_ = s.repo.RevokeRefreshTokenFamily(ctx, rt.FamilyID)
		s.logf(ctx, &rt.UserID, "REFRESH_TOKEN_REUSE_DETECTED", "USER", &rt.UserID, audit.SeverityHigh, map[string]any{"family_id": rt.FamilyID})
		return nil, clear, httpx.ErrUnauthorized
	}
	if time.Now().After(rt.ExpiresAt) {
		return nil, clear, httpx.ErrUnauthorized
	}
	// Rotasi atomik: hanya satu request yang berhasil me-revoke token ini.
	ok, err := s.repo.RevokeRefreshTokenByID(ctx, rt.ID)
	if err != nil {
		return nil, nil, err
	}
	if !ok {
		return nil, clear, httpx.ErrUnauthorized
	}
	u, err := s.repo.FindUserByID(ctx, rt.UserID)
	if err != nil || u.Status != "ACTIVE" {
		return nil, clear, httpx.ErrUnauthorized
	}
	stage := u.Stage()
	tokens, err := s.startSession(ctx, s.repo, rt.UserID, stage, &rt.FamilyID)
	if err != nil {
		return nil, nil, err
	}
	me, err := s.me(ctx, rt.UserID, stage)
	return &me, tokens, err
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
	_ = s.repo.RevokeRefreshTokenFamily(ctx, rt.FamilyID)
	s.logf(ctx, &rt.UserID, "LOGOUT", "USER", &rt.UserID, audit.SeverityInfo, nil)
	return clear
}
