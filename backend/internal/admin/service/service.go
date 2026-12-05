package service

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"hris/internal/admin/domain"
	"hris/internal/audit"
	"hris/internal/httpx"
	"hris/internal/rbac"
)

// Service menampung seluruh aturan bisnis administrasi sistem (role, user, audit log)
// tanpa ketergantungan pada transport HTTP maupun driver SQL.
type Service struct {
	repo       domain.Repository
	activation domain.ActivationSender
}

func New(repo domain.Repository, activation domain.ActivationSender) *Service {
	return &Service{repo: repo, activation: activation}
}

func (s *Service) ListPermissions(ctx context.Context) ([]domain.Permission, error) {
	return s.repo.ListPermissions(ctx)
}

func (s *Service) ListAuditLogs(ctx context.Context, scope rbac.ResolvedScope, filter domain.AuditFilter, page httpx.PageRequest) (domain.PageResult[domain.AuditLog], error) {
	// Scope LIMITED hanya boleh melihat log domain bisnis, bukan log keamanan/administrasi akses.
	if scope.Type == rbac.ScopeLimited {
		filter.ExcludeSecurityDomains = true
	}
	return s.repo.ListAuditLogs(ctx, filter, page)
}

func recordAudit(ctx context.Context, repo domain.Repository, actor uuid.UUID, action, entity string, entityID *uuid.UUID, sev audit.Severity, oldV, newV any) error {
	return repo.LogAudit(ctx, audit.Entry{
		ActorUserID: &actor,
		Action:      action,
		EntityType:  entity,
		EntityID:    entityID,
		Severity:    sev,
		OldValues:   oldV,
		NewValues:   newV,
	})
}

func mapUnknownPermission(err error) error {
	var up *domain.UnknownPermissionError
	if errors.As(err, &up) {
		return httpx.Validation(httpx.Detail{Field: "permissions." + up.Code, Issue: "Permission tidak dikenal"})
	}
	return err
}
