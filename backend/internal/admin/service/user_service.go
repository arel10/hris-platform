package service

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"hris/internal/admin/domain"
	"hris/internal/audit"
	"hris/internal/httpx"
)

func (s *Service) ListUsers(ctx context.Context, page httpx.PageRequest) (domain.PageResult[domain.User], error) {
	return s.repo.ListUsers(ctx, page)
}

func (s *Service) CreateUser(ctx context.Context, actorID uuid.UUID, actorRoleCode string, in domain.CreateUserInput) (domain.CreateUserResult, error) {
	if err := in.NormalizeAndValidate(); err != nil {
		return domain.CreateUserResult{}, err
	}
	roleCode, err := s.repo.GetRoleCode(ctx, in.RoleID)
	if errors.Is(err, domain.ErrNotFound) {
		return domain.CreateUserResult{}, httpx.Validation(httpx.Detail{Field: "role_id", Issue: "Role tidak ditemukan"})
	}
	if err != nil {
		return domain.CreateUserResult{}, err
	}
	if roleCode == domain.RoleCodeSuperAdmin && actorRoleCode != domain.RoleCodeSuperAdmin {
		return domain.CreateUserResult{}, httpx.NewError(http.StatusForbidden, "PRIVILEGE_ESCALATION_FORBIDDEN", "Hanya Super Admin yang dapat menetapkan role Super Admin.")
	}
	id, err := uuid.NewV7()
	if err != nil {
		return domain.CreateUserResult{}, err
	}

	err = s.repo.WithTx(ctx, func(tx domain.Repository) error {
		if err := tx.CreateUser(ctx, id, in); err != nil {
			return err
		}
		return recordAudit(ctx, tx, actorID, "USER_CREATED", "USER", &id, audit.SeverityInfo, nil,
			map[string]any{"email": in.Email, "role_id": in.RoleID})
	})
	if errors.Is(err, domain.ErrDuplicate) {
		return domain.CreateUserResult{}, httpx.NewError(http.StatusConflict, "EMAIL_EXISTS", "Email sudah terdaftar.")
	}
	if errors.Is(err, domain.ErrForeignKey) {
		return domain.CreateUserResult{}, httpx.Validation(httpx.Detail{Field: "role_id", Issue: "Role tidak ditemukan"})
	}
	if err != nil {
		return domain.CreateUserResult{}, err
	}

	return domain.CreateUserResult{
		ID:                  id,
		Email:               in.Email,
		Status:              domain.UserStatusPending,
		ActivationEmailSent: s.sendActivation(ctx, id, in.Email, in.FullName),
	}, nil
}

func (s *Service) ResendActivation(ctx context.Context, actorID, targetID uuid.UUID) (bool, error) {
	u, err := s.repo.GetUserBasic(ctx, targetID)
	if errors.Is(err, domain.ErrNotFound) {
		return false, httpx.ErrNotFound
	}
	if err != nil {
		return false, err
	}
	if u.Status != domain.UserStatusPending {
		return false, httpx.NewError(http.StatusConflict, "ALREADY_ACTIVATED", "Akun sudah diaktifkan.")
	}
	sent := s.sendActivation(ctx, targetID, u.Email, u.FullName)
	if err := recordAudit(ctx, s.repo, actorID, "ACTIVATION_RESENT", "USER", &targetID, audit.SeverityInfo, nil, map[string]any{"sent": sent}); err != nil {
		slog.Error("gagal mencatat audit ACTIVATION_RESENT", "err", err, "target_id", targetID)
	}
	return sent, nil
}

func (s *Service) Reset2FA(ctx context.Context, actorID uuid.UUID, actorRoleCode string, targetID uuid.UUID, reason string) error {
	if targetID == actorID {
		return httpx.NewError(http.StatusForbidden, "SELF_RESET_FORBIDDEN", "Reset 2FA harus dilakukan oleh Super Admin lain.")
	}
	reason = strings.TrimSpace(reason)
	if n := utf8.RuneCountInString(reason); n < 5 || n > 500 {
		return httpx.Validation(httpx.Detail{Field: "reason", Issue: "Alasan/bukti verifikasi identitas wajib diisi (5-500 karakter)"})
	}

	return s.repo.WithTx(ctx, func(tx domain.Repository) error {
		_, targetRoleCode, err := tx.GetUserStatusForUpdate(ctx, targetID)
		if errors.Is(err, domain.ErrNotFound) {
			return httpx.ErrNotFound
		}
		if err != nil {
			return err
		}
		if targetRoleCode == domain.RoleCodeSuperAdmin && actorRoleCode != domain.RoleCodeSuperAdmin {
			return httpx.NewError(http.StatusForbidden, "PRIVILEGE_ESCALATION_FORBIDDEN", "Hanya Super Admin yang dapat mereset 2FA Super Admin.")
		}
		if err := tx.ResetUser2FA(ctx, targetID); err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return httpx.ErrNotFound
			}
			return err
		}
		if err := tx.RevokeUserTokens(ctx, targetID); err != nil {
			return err
		}
		return recordAudit(ctx, tx, actorID, "2FA_RESET", "USER", &targetID, audit.SeverityHigh, nil,
			map[string]any{"reason": reason})
	})
}

func (s *Service) SetUserStatus(ctx context.Context, actorID uuid.UUID, actorRoleCode string, targetID uuid.UUID, status string) error {
	if status != domain.UserStatusActive && status != domain.UserStatusDisabled {
		return httpx.Validation(httpx.Detail{Field: "status", Issue: "Harus ACTIVE atau DISABLED"})
	}
	if targetID == actorID {
		return httpx.NewError(http.StatusForbidden, "SELF_MODIFY_FORBIDDEN", "Anda tidak dapat mengubah status akun sendiri.")
	}

	return s.repo.WithTx(ctx, func(tx domain.Repository) error {
		oldStatus, targetRoleCode, err := tx.GetUserStatusForUpdate(ctx, targetID)
		if errors.Is(err, domain.ErrNotFound) {
			return httpx.ErrNotFound
		}
		if err != nil {
			return err
		}
		if targetRoleCode == domain.RoleCodeSuperAdmin && actorRoleCode != domain.RoleCodeSuperAdmin {
			return httpx.NewError(http.StatusForbidden, "PRIVILEGE_ESCALATION_FORBIDDEN", "Hanya Super Admin yang dapat mengubah status akun Super Admin.")
		}
		if oldStatus == domain.UserStatusPending {
			return httpx.NewError(http.StatusConflict, "NOT_ACTIVATED", "Akun belum diaktifkan.")
		}
		if status == domain.UserStatusDisabled && targetRoleCode == domain.RoleCodeSuperAdmin && oldStatus == domain.UserStatusActive {
			cnt, err := tx.CountActiveSuperAdmins(ctx)
			if err != nil {
				return err
			}
			if cnt <= 1 {
				return httpx.NewError(http.StatusConflict, "LAST_SUPER_ADMIN", "Minimal satu akun Super Admin aktif harus tetap tersedia.")
			}
		}
		if err := tx.UpdateUserStatus(ctx, targetID, status); err != nil {
			return err
		}
		if status == domain.UserStatusDisabled {
			if err := tx.RevokeUserTokens(ctx, targetID); err != nil {
				return err
			}
		}
		return recordAudit(ctx, tx, actorID, "USER_STATUS_CHANGED", "USER", &targetID, audit.SeverityHigh,
			map[string]any{"status": oldStatus}, map[string]any{"status": status})
	})
}

func (s *Service) SetUserRole(ctx context.Context, actorID uuid.UUID, actorRoleCode string, targetID, roleID uuid.UUID) error {
	if roleID == uuid.Nil {
		return httpx.Validation(httpx.Detail{Field: "role_id", Issue: "Role wajib dipilih"})
	}
	if targetID == actorID {
		return httpx.NewError(http.StatusForbidden, "SELF_MODIFY_FORBIDDEN", "Anda tidak dapat mengubah role sendiri.")
	}

	return s.repo.WithTx(ctx, func(tx domain.Repository) error {
		oldRole, oldRoleCode, err := tx.GetUserRoleForUpdate(ctx, targetID)
		if errors.Is(err, domain.ErrNotFound) {
			return httpx.ErrNotFound
		}
		if err != nil {
			return err
		}
		newRoleCode, err := tx.GetRoleCode(ctx, roleID)
		if errors.Is(err, domain.ErrNotFound) {
			return httpx.Validation(httpx.Detail{Field: "role_id", Issue: "Role tidak ditemukan"})
		}
		if err != nil {
			return err
		}
		if (oldRoleCode == domain.RoleCodeSuperAdmin || newRoleCode == domain.RoleCodeSuperAdmin) && actorRoleCode != domain.RoleCodeSuperAdmin {
			return httpx.NewError(http.StatusForbidden, "PRIVILEGE_ESCALATION_FORBIDDEN", "Hanya Super Admin yang dapat menetapkan atau mencabut role Super Admin.")
		}
		if oldRoleCode == domain.RoleCodeSuperAdmin && newRoleCode != domain.RoleCodeSuperAdmin {
			cnt, err := tx.CountActiveSuperAdmins(ctx)
			if err != nil {
				return err
			}
			if cnt <= 1 {
				return httpx.NewError(http.StatusConflict, "LAST_SUPER_ADMIN", "Minimal satu akun Super Admin aktif harus tetap tersedia.")
			}
		}
		if err := tx.UpdateUserRole(ctx, targetID, roleID); err != nil {
			if errors.Is(err, domain.ErrForeignKey) {
				return httpx.Validation(httpx.Detail{Field: "role_id", Issue: "Role tidak ditemukan"})
			}
			return err
		}
		// Sesi lama dicabut agar stage 2FA mengikuti role baru.
		if err := tx.RevokeUserTokens(ctx, targetID); err != nil {
			return err
		}
		return recordAudit(ctx, tx, actorID, "USER_ROLE_CHANGED", "USER", &targetID, audit.SeverityHigh,
			map[string]any{"role_id": oldRole}, map[string]any{"role_id": roleID})
	})
}

func (s *Service) sendActivation(ctx context.Context, userID uuid.UUID, email, name string) bool {
	link, err := s.activation.NewActivationLink(ctx, userID)
	if err == nil {
		err = s.activation.SendActivationEmail(email, name, link)
	}
	if err != nil {
		slog.Error("gagal mengirim email aktivasi", "user_id", userID, "err", err)
		return false
	}
	return true
}
