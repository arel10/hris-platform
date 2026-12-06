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

func (s *Service) ListAuditLogs(ctx context.Context, actor *rbac.Principal, scope rbac.ResolvedScope, filter domain.AuditFilter, page httpx.PageRequest) (domain.PageResult[domain.AuditLog], error) {
	switch scope.Type {
	case rbac.ScopeAll:
		// Akses penuh (Super Admin / Director).
	case rbac.ScopeLimited:
		// Scope LIMITED dilarang melihat log keamanan/administrasi akses serta domain PII/payroll/HR di luar wewenangnya (UU PDP).
		filter.ExcludeSecurityDomains = true
		if actor == nil || actor.ScopeFor("payroll.read") != rbac.ScopeAll {
			filter.ExcludePayrollDomains = true
		}
		if actor == nil || (actor.ScopeFor("leave.read") != rbac.ScopeAll && actor.ScopeFor("attendance.read") != rbac.ScopeAll && actor.ScopeFor("employee.read") != rbac.ScopeAll) {
			filter.ExcludeHRDomains = true
		}
		if actor == nil || actor.ScopeFor("employee.read") != rbac.ScopeAll {
			filter.ExcludeEmployeePII = true
			if actor != nil {
				empScope := actor.ScopeFor("employee.read")
				if empScope == rbac.ScopeDirectReports || empScope == rbac.ScopeDepartment || empScope == rbac.ScopeSelf {
					rs := rbac.ResolvedScope{
						Type:         empScope,
						EmployeeID:   actor.EmployeeID,
						DepartmentID: actor.DepartmentID,
					}
					filter.EmployeeScope = &rs
				}
			}
		}
	default:
		// Fail-closed: scope selain ALL/LIMITED ditolak agar tidak jatuh ke akses penuh.
		return domain.PageResult[domain.AuditLog]{}, httpx.ErrForbidden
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
	if up, ok := errors.AsType[*domain.UnknownPermissionError](err); ok {
		return httpx.Validation(httpx.Detail{Field: "permissions." + up.Code, Issue: "Permission tidak dikenal"})
	}
	return err
}
