package rbac

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestSQLConditionAllScopesFailClosed(t *testing.T) {
	empID := uuid.New()
	deptID := uuid.New()

	if c, a := (ResolvedScope{Type: ScopeAll}).SQLCondition("e.id", 1); c != "TRUE" || len(a) != 0 {
		t.Fatalf("ScopeAll salah: %s %v", c, a)
	}
	if c, _ := (ResolvedScope{Type: ScopeSelf, EmployeeID: nil}).SQLCondition("e.id", 1); c != "FALSE" {
		t.Fatalf("ScopeSelf tanpa EmployeeID harus FALSE, got %s", c)
	}
	if c, a := (ResolvedScope{Type: ScopeSelf, EmployeeID: &empID}).SQLCondition("e.id", 2); c != "e.id = $2" || len(a) != 1 || a[0] != empID {
		t.Fatalf("ScopeSelf salah: %s %v", c, a)
	}
	if c, a := (ResolvedScope{Type: ScopeDirectReports, EmployeeID: &empID}).SQLCondition("e.id", 1); !strings.Contains(c, "manager_id = $1") || len(a) != 1 {
		t.Fatalf("ScopeDirectReports salah: %s %v", c, a)
	}
	if c, a := (ResolvedScope{Type: ScopeDepartment, DepartmentID: &deptID}).SQLCondition("e.id", 1); !strings.Contains(c, "department_id = $1") || len(a) != 1 {
		t.Fatalf("ScopeDepartment salah: %s %v", c, a)
	}
	if c, _ := (ResolvedScope{Type: ScopeNone}).SQLCondition("e.id", 1); c != "FALSE" {
		t.Fatalf("ScopeNone harus FALSE, got %s", c)
	}
}

func TestScopeResolverUsesPreloadedPrincipalEmployeeWithoutLookup(t *testing.T) {
	empID := uuid.New()
	deptID := uuid.New()
	called := false
	res := NewScopeResolver(func(context.Context, uuid.UUID) (*uuid.UUID, *uuid.UUID, error) {
		called = true
		return nil, nil, nil
	})
	p := &Principal{
		UserID:       uuid.New(),
		EmployeeID:   &empID,
		DepartmentID: &deptID,
		Perms:        map[string]Scope{"employee.read": ScopeSelf},
	}
	rs, err := res.Resolve(context.Background(), p, "employee.read")
	if err != nil {
		t.Fatal(err)
	}
	if called {
		t.Fatal("resolver tidak boleh memanggil lookup DB saat EmployeeID sudah dimuat oleh Loader")
	}
	if rs.EmployeeID == nil || *rs.EmployeeID != empID {
		t.Fatalf("EmployeeID tidak diteruskan: %+v", rs)
	}
}
