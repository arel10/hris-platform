package rbac

import (
	"context"
	"fmt"

	"github.com/google/uuid"
)

type Scope string

const (
	ScopeAll           Scope = "ALL"
	ScopeDepartment    Scope = "DEPARTMENT"
	ScopeDirectReports Scope = "DIRECT_REPORTS"
	ScopeSelf          Scope = "SELF"
	ScopeLimited       Scope = "LIMITED"
	ScopeNone          Scope = "NONE"
)

func (s Scope) Valid() bool {
	switch s {
	case ScopeAll, ScopeDepartment, ScopeDirectReports, ScopeSelf, ScopeLimited, ScopeNone:
		return true
	}
	return false
}

// EmployeeLookup menerjemahkan user -> employee (dan departemen aktif). Diisi pada Fase 1 saat tabel employees tersedia.
// Selama nil, scope SELF/DIRECT_REPORTS/DEPARTMENT tidak cocok dengan baris karyawan mana pun (fail closed).
type EmployeeLookup func(ctx context.Context, userID uuid.UUID) (employeeID, departmentID *uuid.UUID, err error)

// ResolvedScope adalah hasil evaluasi (permission_code, access_scope) untuk seorang pengguna pada satu request.
type ResolvedScope struct {
	Type         Scope
	EmployeeID   *uuid.UUID
	DepartmentID *uuid.UUID
}

type ScopeResolver struct{ lookup EmployeeLookup }

func NewScopeResolver(lookup EmployeeLookup) *ScopeResolver { return &ScopeResolver{lookup: lookup} }

func (r *ScopeResolver) Resolve(ctx context.Context, p *Principal, permission string) (ResolvedScope, error) {
	rs := ResolvedScope{Type: p.ScopeFor(permission), EmployeeID: p.EmployeeID, DepartmentID: p.DepartmentID}
	if rs.Type == ScopeSelf || rs.Type == ScopeDirectReports || rs.Type == ScopeDepartment {
		if rs.EmployeeID == nil && rs.DepartmentID == nil && r.lookup != nil {
			emp, dept, err := r.lookup(ctx, p.UserID)
			if err != nil {
				return rs, err
			}
			rs.EmployeeID, rs.DepartmentID = emp, dept
		}
	}
	return rs, nil
}

// SQLCondition membangun klausa WHERE parameterized untuk kolom employee (mis. "e.id" atau "a.employee_id").
// startArg adalah nomor placeholder berikutnya ($n). Mengembalikan klausa dan argumen tambahan.
// LIMITED tidak memfilter baris (pembatasan kolom ditangani layer serialisasi), NONE selalu menolak.
//
// Bergantung pada tabel employee_employments (Fase 1) untuk DIRECT_REPORTS/DEPARTMENT.
func (s ResolvedScope) SQLCondition(employeeCol string, startArg int) (string, []any) {
	switch s.Type {
	case ScopeAll, ScopeLimited:
		return "TRUE", nil
	case ScopeSelf:
		if s.EmployeeID == nil {
			return "FALSE", nil
		}
		return fmt.Sprintf("%s = $%d", employeeCol, startArg), []any{*s.EmployeeID}
	case ScopeDirectReports:
		if s.EmployeeID == nil {
			return "FALSE", nil
		}
		return fmt.Sprintf(`%s IN (SELECT ee.employee_id FROM employee_employments ee WHERE ee.manager_id = $%d AND ee.is_current)`,
			employeeCol, startArg), []any{*s.EmployeeID}
	case ScopeDepartment:
		if s.DepartmentID == nil {
			return "FALSE", nil
		}
		return fmt.Sprintf(`%s IN (SELECT ee.employee_id FROM employee_employments ee WHERE ee.department_id = $%d AND ee.is_current)`,
			employeeCol, startArg), []any{*s.DepartmentID}
	default:
		return "FALSE", nil
	}
}
