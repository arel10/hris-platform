package domain

import (
	"time"

	"github.com/google/uuid"

	"hris/internal/rbac"
	"hris/internal/security"
)

const (
	MaxFailedAttempts = 5
	LockDuration      = 15 * time.Minute
	RefreshTTL        = 7 * 24 * time.Hour
	ActivationTTL     = 48 * time.Hour
	RecoveryCodeCount = 8
)

// User merepresentasikan record user + flag 2FA dari role untuk proses autentikasi.
type User struct {
	ID           uuid.UUID
	Email        string
	PasswordHash *string
	Status       string
	LockedUntil  *time.Time
	TOTPEnabled  bool
	TOTPSecret   []byte
	TOTPLastStep int64
	Recovery     []byte
	Requires2FA  bool
	TokenVersion int
}

// Stage menentukan level sesi yang berhak diperoleh user pasca verifikasi kredensial.
func (u *User) Stage() security.Stage {
	if u.Requires2FA && !u.TOTPEnabled {
		return security.StageSetup2FA
	}
	return security.StageFull
}

// RefreshToken merepresentasikan baris tabel refresh_tokens.
type RefreshToken struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	FamilyID  uuid.UUID
	ExpiresAt time.Time
	RevokedAt *time.Time
}

// NewRefreshTokenInput dipakai untuk menyimpan refresh token baru ke repository.
type NewRefreshTokenInput struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	TokenHash string
	FamilyID  uuid.UUID
	IP        string
	UserAgent string
	ExpiresAt time.Time
}

// SessionTokens menginstruksikan layer HTTP handler untuk memasang atau menghapus cookie sesi.
type SessionTokens struct {
	AccessToken  string
	RefreshToken string
	PendingToken string
	ClearAll     bool
}

// ---------- API DTOs ----------

type PermissionDTO struct {
	Code  string     `json:"code"`
	Scope rbac.Scope `json:"scope"`
}

type MeDTO struct {
	ID                    uuid.UUID       `json:"id"`
	EmployeeID            *uuid.UUID      `json:"employee_id,omitempty"`
	Email                 string          `json:"email"`
	FullName              string          `json:"full_name"`
	Role                  map[string]any  `json:"role"`
	Stage                 security.Stage  `json:"stage"`
	TOTPEnabled           bool            `json:"totp_enabled"`
	Requires2FA           bool            `json:"requires_2fa"`
	HasApprovalInbox      bool            `json:"has_approval_inbox"`
	PendingApprovalsCount int             `json:"pending_approvals_count"`
	Permissions           []PermissionDTO `json:"permissions"`
}

// MeFromPrincipal membangun MeDTO terurut deterministik dari Principal RBAC.
func MeFromPrincipal(p *rbac.Principal) MeDTO {
	perms := make([]PermissionDTO, 0, len(p.Perms))
	for code, sc := range p.Perms {
		perms = append(perms, PermissionDTO{Code: code, Scope: sc})
	}
	for i := 1; i < len(perms); i++ {
		for j := i; j > 0 && perms[j].Code < perms[j-1].Code; j-- {
			perms[j], perms[j-1] = perms[j-1], perms[j]
		}
	}
	if p.Stage != security.StageFull {
		perms = []PermissionDTO{} // sebelum 2FA selesai tidak ada akses fitur
	}
	return MeDTO{
		ID:          p.UserID,
		EmployeeID:  p.EmployeeID,
		Email:       p.Email,
		FullName:    p.FullName,
		Role:        map[string]any{"id": p.RoleID, "code": p.RoleCode, "name": p.RoleName},
		Stage:       p.Stage,
		TOTPEnabled: p.TOTPEnabled,
		Requires2FA: p.Requires2FA,
		Permissions: perms,
	}
}

type LoginResult struct {
	Requires2FA      bool   `json:"requires_2fa"`
	Requires2FASetup bool   `json:"requires_2fa_setup"`
	TempToken        string `json:"temp_token,omitempty"`
	Me               *MeDTO `json:"me,omitempty"`
}

type Setup2FAResult struct {
	Secret     string `json:"secret"`
	OTPAuthURI string `json:"otpauth_uri"`
}

type ActivateResult struct {
	Requires2FASetup bool `json:"requires_2fa_setup"`
}
