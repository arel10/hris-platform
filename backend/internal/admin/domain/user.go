package domain

import (
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"hris/internal/httpx"
)

const (
	UserStatusPending  = "PENDING_ACTIVATION"
	UserStatusActive   = "ACTIVE"
	UserStatusDisabled = "DISABLED"
)

var emailRe = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)

type User struct {
	ID          uuid.UUID  `json:"id"`
	Email       string     `json:"email"`
	FullName    string     `json:"full_name"`
	RoleID      uuid.UUID  `json:"role_id"`
	RoleCode    string     `json:"role_code"`
	RoleName    string     `json:"role_name"`
	Status      string     `json:"status"`
	TOTPEnabled bool       `json:"totp_enabled"`
	LastLoginAt *time.Time `json:"last_login_at"`
	CreatedAt   time.Time  `json:"created_at"`
}

type UserBasic struct {
	ID       uuid.UUID
	Email    string
	FullName string
	Status   string
}

type CreateUserInput struct {
	Email    string    `json:"email"`
	FullName string    `json:"full_name"`
	RoleID   uuid.UUID `json:"role_id"`
}

func (in *CreateUserInput) NormalizeAndValidate() error {
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	in.FullName = strings.TrimSpace(in.FullName)
	var details []httpx.Detail
	if !emailRe.MatchString(in.Email) || len(in.Email) > 255 {
		details = append(details, httpx.Detail{Field: "email", Issue: "Format email tidak valid"})
	}
	if in.FullName == "" || len(in.FullName) > 150 {
		details = append(details, httpx.Detail{Field: "full_name", Issue: "Nama wajib diisi (maks 150 karakter)"})
	}
	if in.RoleID == uuid.Nil {
		details = append(details, httpx.Detail{Field: "role_id", Issue: "Role wajib dipilih"})
	}
	if len(details) > 0 {
		return httpx.Validation(details...)
	}
	return nil
}

type CreateUserResult struct {
	ID                  uuid.UUID `json:"id"`
	Email               string    `json:"email"`
	Status              string    `json:"status"`
	ActivationEmailSent bool      `json:"activation_email_sent"`
}
