package domain

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"hris/internal/httpx"
	"hris/internal/rbac"
)

const RoleCodeSuperAdmin = "SUPER_ADMIN"

// AllScopes adalah daftar seluruh access scope valid yang diekspos pada metadata permission.
var AllScopes = []string{"ALL", "DEPARTMENT", "DIRECT_REPORTS", "SELF", "LIMITED", "NONE"}

var roleCodeRe = regexp.MustCompile(`^[A-Z][A-Z0-9_]{1,49}$`)

type Permission struct {
	Code        string `json:"code"`
	Module      string `json:"module"`
	Description string `json:"description"`
}

type Grant struct {
	Code  string     `json:"code"`
	Scope rbac.Scope `json:"scope"`
}

type Role struct {
	ID          uuid.UUID `json:"id"`
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	Requires2FA bool      `json:"requires_2fa"`
	IsSystem    bool      `json:"is_system"`
	UserCount   int       `json:"user_count"`
	Permissions []Grant   `json:"permissions"`
}

type RoleInput struct {
	Code        string  `json:"code"`
	Name        string  `json:"name"`
	Requires2FA bool    `json:"requires_2fa"`
	Permissions []Grant `json:"permissions"`
}

// NormalizeAndValidate membersihkan input dan memvalidasi aturan role.
func (in *RoleInput) NormalizeAndValidate(requireCode bool) error {
	var details []httpx.Detail
	in.Name = strings.TrimSpace(in.Name)
	if n := utf8.RuneCountInString(in.Name); n < 2 || n > 100 {
		details = append(details, httpx.Detail{Field: "name", Issue: "Nama role 2-100 karakter"})
	}
	if requireCode {
		in.Code = strings.ToUpper(strings.TrimSpace(in.Code))
		if !roleCodeRe.MatchString(in.Code) {
			details = append(details, httpx.Detail{Field: "code", Issue: "Kode role: huruf kapital, angka, underscore (2-50 karakter)"})
		}
	}
	seen := make(map[string]bool, len(in.Permissions))
	for _, g := range in.Permissions {
		if !g.Scope.Valid() {
			details = append(details, httpx.Detail{Field: "permissions." + g.Code, Issue: "Scope tidak valid"})
		}
		if seen[g.Code] {
			details = append(details, httpx.Detail{Field: "permissions." + g.Code, Issue: "Permission duplikat"})
		}
		seen[g.Code] = true
	}
	if len(details) > 0 {
		return httpx.Validation(details...)
	}
	return nil
}

// GrantsSnapshot mengubah daftar grant menjadi map ringkas untuk catatan audit log.
func GrantsSnapshot(gs []Grant) map[string]any {
	m := make(map[string]any, len(gs))
	for _, g := range gs {
		if g.Scope != rbac.ScopeNone {
			m[g.Code] = string(g.Scope)
		}
	}
	return m
}
