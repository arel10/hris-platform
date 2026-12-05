package service

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"

	"hris/internal/admin/domain"
	"hris/internal/audit"
	"hris/internal/httpx"
)

func (s *Service) ListRoles(ctx context.Context) ([]domain.Role, error) {
	return s.repo.ListRoles(ctx)
}

func (s *Service) GetRole(ctx context.Context, id uuid.UUID) (*domain.Role, error) {
	role, err := s.repo.GetRole(ctx, id)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, httpx.ErrNotFound
	}
	return role, err
}

func grantsSystemManage(grants []domain.Grant) bool {
	for _, g := range grants {
		if g.Code == "system.manage" && g.Scope != "" && g.Scope != "NONE" {
			return true
		}
	}
	return false
}

func (s *Service) CreateRole(ctx context.Context, actorID uuid.UUID, actorRoleCode string, in domain.RoleInput) (*domain.Role, error) {
	if err := in.NormalizeAndValidate(true); err != nil {
		return nil, err
	}
	if actorRoleCode != domain.RoleCodeSuperAdmin && (in.Code == domain.RoleCodeSuperAdmin || grantsSystemManage(in.Permissions)) {
		return nil, httpx.NewError(http.StatusForbidden, "PRIVILEGE_ESCALATION_FORBIDDEN", "Hanya Super Admin yang dapat memberikan izin system.manage.")
	}
	id, err := uuid.NewV7()
	if err != nil {
		return nil, err
	}

	err = s.repo.WithTx(ctx, func(tx domain.Repository) error {
		if err := tx.CreateRole(ctx, id, in); err != nil {
			return err
		}
		if err := tx.ReplaceRolePermissions(ctx, id, in.Permissions); err != nil {
			return mapUnknownPermission(err)
		}
		return recordAudit(ctx, tx, actorID, "ROLE_CREATED", "ROLE", &id, audit.SeverityHigh, nil,
			map[string]any{
				"code":         in.Code,
				"name":         in.Name,
				"requires_2fa": in.Requires2FA,
				"permissions":  domain.GrantsSnapshot(in.Permissions),
			})
	})
	if errors.Is(err, domain.ErrDuplicate) {
		return nil, httpx.NewError(http.StatusConflict, "ROLE_EXISTS", "Kode role sudah digunakan.")
	}
	if err != nil {
		return nil, err
	}
	return s.GetRole(ctx, id)
}

func (s *Service) UpdateRole(ctx context.Context, actorID uuid.UUID, actorRoleCode string, id uuid.UUID, in domain.RoleInput) (*domain.Role, error) {
	if err := in.NormalizeAndValidate(false); err != nil {
		return nil, err
	}
	if actorRoleCode != domain.RoleCodeSuperAdmin && grantsSystemManage(in.Permissions) {
		return nil, httpx.NewError(http.StatusForbidden, "PRIVILEGE_ESCALATION_FORBIDDEN", "Hanya Super Admin yang dapat memberikan izin system.manage.")
	}

	err := s.repo.WithTx(ctx, func(tx domain.Repository) error {
		if err := tx.LockRoleForUpdate(ctx, id); err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return httpx.ErrNotFound
			}
			return err
		}
		old, err := tx.GetRole(ctx, id)
		if errors.Is(err, domain.ErrNotFound) {
			return httpx.ErrNotFound
		}
		if err != nil {
			return err
		}
		if old.Code == domain.RoleCodeSuperAdmin {
			return httpx.NewError(http.StatusForbidden, "ROLE_IMMUTABLE", "Role Super Admin tidak dapat diubah.")
		}
		if err := tx.UpdateRole(ctx, id, in.Name, in.Requires2FA); err != nil {
			return err
		}
		if err := tx.ReplaceRolePermissions(ctx, id, in.Permissions); err != nil {
			return mapUnknownPermission(err)
		}
		return recordAudit(ctx, tx, actorID, "ROLE_UPDATED", "ROLE", &id, audit.SeverityHigh,
			map[string]any{"name": old.Name, "requires_2fa": old.Requires2FA, "permissions": domain.GrantsSnapshot(old.Permissions)},
			map[string]any{"name": in.Name, "requires_2fa": in.Requires2FA, "permissions": domain.GrantsSnapshot(in.Permissions)})
	})
	if err != nil {
		return nil, err
	}
	return s.GetRole(ctx, id)
}

func (s *Service) DeleteRole(ctx context.Context, actorID, id uuid.UUID) error {
	return s.repo.WithTx(ctx, func(tx domain.Repository) error {
		if err := tx.LockRoleForUpdate(ctx, id); err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return httpx.ErrNotFound
			}
			return err
		}
		old, err := tx.GetRole(ctx, id)
		if errors.Is(err, domain.ErrNotFound) {
			return httpx.ErrNotFound
		}
		if err != nil {
			return err
		}
		if old.IsSystem {
			return httpx.NewError(http.StatusForbidden, "ROLE_IMMUTABLE", "Role bawaan sistem tidak dapat dihapus.")
		}
		if old.UserCount > 0 {
			return httpx.NewError(http.StatusConflict, "ROLE_IN_USE", "Role masih dipakai oleh pengguna.")
		}
		if err := tx.DeleteRole(ctx, id); err != nil {
			if errors.Is(err, domain.ErrForeignKey) {
				return httpx.NewError(http.StatusConflict, "ROLE_IN_USE", "Role masih dipakai oleh pengguna.")
			}
			return err
		}
		return recordAudit(ctx, tx, actorID, "ROLE_DELETED", "ROLE", &id, audit.SeverityHigh,
			map[string]any{"code": old.Code, "name": old.Name, "permissions": domain.GrantsSnapshot(old.Permissions)}, nil)
	})
}
