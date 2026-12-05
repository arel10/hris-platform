package domain

import (
	"context"
	"time"

	"github.com/google/uuid"

	"hris/internal/audit"
	"hris/internal/rbac"
	"hris/internal/security"
)

// MailSender memisahkan auth service dari implementasi konkret SMTP client.
type MailSender interface {
	SendActivation(to, name, link string) error
}

// PrincipalLoader memuat principal RBAC terbaru untuk penyusunan MeDTO.
type PrincipalLoader interface {
	Load(ctx context.Context, userID uuid.UUID, stage security.Stage) (*rbac.Principal, error)
}

// Repository mendefinisikan kontrak persistensi untuk modul autentikasi.
type Repository interface {
	WithTx(ctx context.Context, fn func(txRepo Repository) error) error
	LogAudit(ctx context.Context, entry audit.Entry) error

	// Users
	FindUserByEmail(ctx context.Context, email string) (*User, error)
	FindUserByID(ctx context.Context, id uuid.UUID) (*User, error)
	FindUserByIDForUpdate(ctx context.Context, id uuid.UUID) (*User, error)
	UnlockUser(ctx context.Context, id uuid.UUID) (bool, error)
	MarkLoginSuccess(ctx context.Context, id uuid.UUID) error
	IncrementFailedAttempts(ctx context.Context, id uuid.UUID) (int, error)
	LockUserUntil(ctx context.Context, id uuid.UUID, until time.Time) error
	BumpTokenVersion(ctx context.Context, id uuid.UUID) (int, error)

	// 2FA TOTP & Recovery
	UpdateTOTPSecret(ctx context.Context, id uuid.UUID, secretEnc []byte) (bool, error)
	EnableTOTP(ctx context.Context, id uuid.UUID, lastStep int64, recoveryHashJSON []byte) (bool, error)
	UpdateTOTPLastStep(ctx context.Context, id uuid.UUID, step int64) (bool, error)
	SwapRecoveryCodes(ctx context.Context, id uuid.UUID, oldRaw, newRaw []byte) (bool, error)

	// Activation, Password & Bootstrap
	HasValidActivationToken(ctx context.Context, tokenHash string) (bool, error)
	ActivateUserByToken(ctx context.Context, tokenHash, passwordHash string) (userID uuid.UUID, requires2FA bool, tokenVersion int, err error)
	SetActivationToken(ctx context.Context, id uuid.UUID, tokenHash string, expiresAt time.Time) (bool, error)
	UpdatePasswordHash(ctx context.Context, id uuid.UUID, passwordHash string) error
	CountUsers(ctx context.Context) (int, error)
	CreateBootstrapSuperAdmin(ctx context.Context, id uuid.UUID, email, fullName, passwordHash string) error

	// Refresh Tokens / Sessions
	InsertRefreshToken(ctx context.Context, in NewRefreshTokenInput) error
	FindRefreshTokenByHash(ctx context.Context, tokenHash string) (*RefreshToken, error)
	FindRefreshTokenByHashForUpdate(ctx context.Context, tokenHash string) (*RefreshToken, error)
	RevokeRefreshTokenByID(ctx context.Context, id uuid.UUID) (bool, error)
	RevokeRefreshTokenFamily(ctx context.Context, familyID uuid.UUID) error
	RevokeAllUserTokens(ctx context.Context, userID uuid.UUID) error
	PruneExpiredRefreshTokens(ctx context.Context) (int64, error)
}
