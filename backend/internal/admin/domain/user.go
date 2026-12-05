package domain

import (
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"hris/internal/httpx"
)

const (
	UserStatusPending  = "PENDING_ACTIVATION"
	UserStatusActive   = "ACTIVE"
	UserStatusDisabled = "DISABLED"
)

func validEmail(s string) bool {
	if s == "" || len(s) > 254 || strings.ContainsAny(s, " \t\r\n,;") {
		return false
	}
	addr, err := mail.ParseAddress(s)
	if err != nil || addr.Address != s {
		return false
	}
	_, dom, ok := strings.Cut(s, "@")
	return ok && strings.Contains(dom, ".") && !strings.HasPrefix(dom, ".") && !strings.HasSuffix(dom, ".") && !strings.Contains(dom, "..")
}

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
	if !validEmail(in.Email) {
		details = append(details, httpx.Detail{Field: "email", Issue: "Format email tidak valid"})
	}
	if n := utf8.RuneCountInString(in.FullName); n == 0 || n > 150 {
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
