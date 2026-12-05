package repository

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"hris/internal/httpx"
	"hris/internal/org/domain"
)

const deptSelect = `
	SELECT d.id, d.code, d.name, d.parent_department_id, p.name, d.is_active,
	       COALESCE(ec.cnt, 0), d.created_at
	FROM departments d
	LEFT JOIN departments p ON p.id = d.parent_department_id
	LEFT JOIN (SELECT department_id, COUNT(*) AS cnt FROM employee_employments WHERE is_current GROUP BY department_id) ec
	       ON ec.department_id = d.id`

func scanDept(row interface{ Scan(...any) error }) (domain.Department, error) {
	var d domain.Department
	err := row.Scan(&d.ID, &d.Code, &d.Name, &d.ParentDepartmentID, &d.ParentName, &d.IsActive, &d.EmployeeCount, &d.CreatedAt)
	return d, err
}

func (r *Postgres) ListDepartments(ctx context.Context, f domain.ListFilter, p httpx.PageRequest) (domain.PageResult[domain.Department], error) {
	where, args := filterWhere(f, "d", "code", "name")
	var total int
	if err := r.q.QueryRow(ctx, `SELECT COUNT(*) FROM departments d`+where, args...).Scan(&total); err != nil {
		return domain.PageResult[domain.Department]{}, err
	}
	args = append(args, p.PerPage, p.Offset())
	rows, err := r.q.Query(ctx, deptSelect+where+fmt.Sprintf(` ORDER BY d.name, d.id LIMIT $%d OFFSET $%d`, len(args)-1, len(args)), args...)
	if err != nil {
		return domain.PageResult[domain.Department]{}, err
	}
	defer rows.Close()
	items := []domain.Department{}
	for rows.Next() {
		d, err := scanDept(rows)
		if err != nil {
			return domain.PageResult[domain.Department]{}, err
		}
		items = append(items, d)
	}
	return domain.PageResult[domain.Department]{Items: items, Total: total}, rows.Err()
}

func (r *Postgres) GetDepartment(ctx context.Context, id uuid.UUID) (*domain.Department, error) {
	d, err := scanDept(r.q.QueryRow(ctx, deptSelect+` WHERE d.id = $1`, id))
	if err != nil {
		return nil, mapErr(err)
	}
	return &d, nil
}

func (r *Postgres) CreateDepartment(ctx context.Context, id uuid.UUID, in domain.DepartmentInput) error {
	active := in.IsActive == nil || *in.IsActive
	_, err := r.q.Exec(ctx, `INSERT INTO departments (id, code, name, parent_department_id, is_active) VALUES ($1,$2,$3,$4,$5)`,
		id, in.Code, in.Name, in.ParentDepartmentID, active)
	return mapErr(err)
}

func (r *Postgres) UpdateDepartment(ctx context.Context, id uuid.UUID, in domain.DepartmentInput) error {
	tag, err := r.q.Exec(ctx, `UPDATE departments SET name=$2, parent_department_id=$3, is_active=COALESCE($4, is_active), updated_at=NOW() WHERE id=$1`,
		id, in.Name, in.ParentDepartmentID, in.IsActive)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() != 1 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *Postgres) DepartmentWouldCycle(ctx context.Context, id, parentID uuid.UUID) (bool, error) {
	// Advisory lock transaksional menserialisasi perubahan hierarki agar dua mutasi paralel tidak membentuk siklus A <-> B.
	const deptHierarchyLockID int64 = 727274010
	if _, err := r.q.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, deptHierarchyLockID); err != nil {
		return false, err
	}
	var cycle bool
	err := r.q.QueryRow(ctx, `
		WITH RECURSIVE ancestors AS (
			SELECT id, parent_department_id FROM departments WHERE id = $2
			UNION
			SELECT d.id, d.parent_department_id FROM departments d JOIN ancestors a ON d.id = a.parent_department_id
		)
		SELECT EXISTS (SELECT 1 FROM ancestors WHERE id = $1)`, id, parentID).Scan(&cycle)
	return cycle, err
}
