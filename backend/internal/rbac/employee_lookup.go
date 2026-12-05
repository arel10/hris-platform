package rbac

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// NewPGEmployeeLookup memetakan user login -> employee + departemen aktif untuk resolusi scope
// SELF / DIRECT_REPORTS / DEPARTMENT. User tanpa data karyawan (mis. Super Admin bootstrap) mengembalikan nil (fail closed).
func NewPGEmployeeLookup(pool *pgxpool.Pool) EmployeeLookup {
	return func(ctx context.Context, userID uuid.UUID) (*uuid.UUID, *uuid.UUID, error) {
		var emp uuid.UUID
		var dept *uuid.UUID
		err := pool.QueryRow(ctx, `
			SELECT e.id, ee.department_id
			FROM employees e
			LEFT JOIN employee_employments ee ON ee.employee_id = e.id AND ee.is_current
			WHERE e.user_id = $1`, userID).Scan(&emp, &dept)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil, nil
		}
		if err != nil {
			return nil, nil, err
		}
		return &emp, dept, nil
	}
}
