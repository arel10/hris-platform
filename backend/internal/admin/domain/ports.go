package domain

import (
	"context"

	"github.com/google/uuid"

	"hris/internal/audit"
	"hris/internal/httpx"
)

// ActivationSender memisahkan modul admin dari implementasi konkret auth.Service.
type ActivationSender interface {
	NewActivationLink(ctx context.Context, userID uuid.UUID) (string, error)
	SendActivationEmail(email, name, link string) error
}

// Repository mendefinisikan kontrak persistensi untuk modul admin.
// Seluruh operasi mutasi yang membutuhkan atomisitas dijalankan lewat WithTx.
type Repository interface {
	WithTx(ctx context.Context, fn func(txRepo Repository) error) error
	LogAudit(ctx context.Context, entry audit.Entry) error

	// Permissions & Roles
	ListPermissions(ctx context.Context) ([]Permission, error)
	ListRoles(ctx context.Context) ([]Role, error)
	GetRole(ctx context.Context, id uuid.UUID) (*Role, error)
	GetRoleCode(ctx context.Context, id uuid.UUID) (string, error)
	LockRoleForUpdate(ctx context.Context, id uuid.UUID) error
	CreateRole(ctx context.Context, id uuid.UUID, in RoleInput) error
	UpdateRole(ctx context.Context, id uuid.UUID, name string, requires2FA bool) error
	DeleteRole(ctx context.Context, id uuid.UUID) error
	ReplaceRolePermissions(ctx context.Context, roleID uuid.UUID, grants []Grant) error

	// Users & Sessions
	ListUsers(ctx context.Context, page httpx.PageRequest) (PageResult[User], error)
	GetUserBasic(ctx context.Context, id uuid.UUID) (*UserBasic, error)
	GetUserStatusForUpdate(ctx context.Context, id uuid.UUID) (status string, roleCode string, err error)
	GetUserRoleForUpdate(ctx context.Context, id uuid.UUID) (roleID uuid.UUID, roleCode string, err error)
	CountActiveSuperAdmins(ctx context.Context) (int, error)
	CreateUser(ctx context.Context, id uuid.UUID, in CreateUserInput) error
	ResetUser2FA(ctx context.Context, id uuid.UUID) error
	UpdateUserStatus(ctx context.Context, id uuid.UUID, status string) error
	UpdateUserRole(ctx context.Context, id uuid.UUID, roleID uuid.UUID) error
	RevokeUserTokens(ctx context.Context, userID uuid.UUID) error

	// Audit Logs
	ListAuditLogs(ctx context.Context, filter AuditFilter, page httpx.PageRequest) (PageResult[AuditLog], error)
}
