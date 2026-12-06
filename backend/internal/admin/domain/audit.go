package domain

import (
	"time"

	"github.com/google/uuid"

	"hris/internal/rbac"
)

// PageResult membungkus hasil query berpaginasi dari layer repository/service.
type PageResult[T any] struct {
	Items []T
	Total int
}

type AuditLog struct {
	ID         uuid.UUID  `json:"id"`
	ActorID    *uuid.UUID `json:"actor_user_id"`
	ActorEmail *string    `json:"actor_email"`
	Action     string     `json:"action"`
	EntityType string     `json:"entity_type"`
	EntityID   *uuid.UUID `json:"entity_id"`
	Severity   string     `json:"severity"`
	OldValues  any        `json:"old_values"`
	NewValues  any        `json:"new_values"`
	IP         *string    `json:"ip_address"`
	UserAgent  *string    `json:"user_agent"`
	CreatedAt  time.Time  `json:"created_at"`
}

type AuditFilter struct {
	ActorUserID            *uuid.UUID
	EntityID               *uuid.UUID
	Action                 string
	EntityType             string
	Severity               string
	From                   *time.Time
	To                     *time.Time
	ExcludeSecurityDomains bool
	ExcludeEmployeePII     bool
	ExcludePayrollDomains  bool
	ExcludeHRDomains       bool
	EmployeeScope          *rbac.ResolvedScope
}
