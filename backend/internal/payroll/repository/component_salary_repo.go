package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"hris/internal/payroll/domain"
)

const compCols = `id, code, name, category, calculation_type, is_fixed_wage, is_taxable,
	default_value::float8, cap_amount::float8, is_system, sort_order, is_active, created_at, updated_at`

func scanComponent(row pgx.Row) (*domain.PayrollComponent, error) {
	var c domain.PayrollComponent
	err := row.Scan(
		&c.ID, &c.Code, &c.Name, &c.Category, &c.CalculationType, &c.IsFixedWage, &c.IsTaxable,
		&c.DefaultValue, &c.CapAmount, &c.IsSystem, &c.SortOrder, &c.IsActive, &c.CreatedAt, &c.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	return &c, err
}

func (r *Postgres) ListComponents(ctx context.Context, activeOnly bool) ([]domain.PayrollComponent, error) {
	q := `SELECT ` + compCols + ` FROM payroll_components`
	if activeOnly {
		q += ` WHERE is_active = true`
	}
	q += ` ORDER BY sort_order ASC, code ASC`
	rows, err := r.q.Query(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.PayrollComponent, 0)
	for rows.Next() {
		c, err := scanComponent(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *c)
	}
	return out, rows.Err()
}

func (r *Postgres) GetComponentByID(ctx context.Context, id uuid.UUID) (*domain.PayrollComponent, error) {
	return scanComponent(r.q.QueryRow(ctx, `SELECT `+compCols+` FROM payroll_components WHERE id = $1`, id))
}

func (r *Postgres) CreateComponent(ctx context.Context, in domain.ComponentInput) (*domain.PayrollComponent, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return nil, err
	}
	active := true
	if in.IsActive != nil {
		active = *in.IsActive
	}
	sortOrder := in.SortOrder
	if sortOrder <= 0 {
		sortOrder = 100
	}
	c, err := scanComponent(r.q.QueryRow(ctx, `
		INSERT INTO payroll_components
			(id, code, name, category, calculation_type, is_fixed_wage, is_taxable, default_value, cap_amount, sort_order, is_active)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
		RETURNING `+compCols,
		id, in.Code, in.Name, in.Category, in.CalculationType, in.IsFixedWage, in.IsTaxable,
		in.DefaultValue, in.CapAmount, sortOrder, active,
	))
	if isUniqueViolation(err) {
		return nil, domain.ErrDuplicate
	}
	return c, err
}

func (r *Postgres) UpdateComponent(ctx context.Context, id uuid.UUID, in domain.ComponentInput) (*domain.PayrollComponent, error) {
	active := true
	if in.IsActive != nil {
		active = *in.IsActive
	}
	sortOrder := in.SortOrder
	if sortOrder <= 0 {
		sortOrder = 100
	}
	c, err := scanComponent(r.q.QueryRow(ctx, `
		UPDATE payroll_components
		SET name = $2, category = $3, calculation_type = $4, is_fixed_wage = $5, is_taxable = $6,
		    default_value = $7, cap_amount = $8, sort_order = $9, is_active = $10, updated_at = NOW()
		WHERE id = $1
		RETURNING `+compCols,
		id, in.Name, in.Category, in.CalculationType, in.IsFixedWage, in.IsTaxable,
		in.DefaultValue, in.CapAmount, sortOrder, active,
	))
	return c, err
}

func (r *Postgres) ListSalarySummaries(ctx context.Context, search string, departmentID *uuid.UUID) ([]domain.SalaryStructureSummary, error) {
	where := []string{`e.employment_status IN ('ACTIVE','PROBATION','ON_LEAVE')`}
	args := []any{}
	idx := 1
	if departmentID != nil {
		where = append(where, fmt.Sprintf(`ee.department_id = $%d`, idx))
		args = append(args, *departmentID)
		idx++
	}
	if s := strings.TrimSpace(search); s != "" {
		where = append(where, fmt.Sprintf(`(lower(e.full_name) LIKE lower($%d) ESCAPE '\' OR lower(e.employee_code) LIKE lower($%d) ESCAPE '\')`, idx, idx))
		args = append(args, "%"+escapeLike(s)+"%")
		idx++
	}

	q := `
		SELECT e.id, e.employee_code, e.full_name,
		       COALESCE(d.name, ''), COALESCE(pos.title, ''), e.employment_status,
		       COALESCE(tp.tax_method, 'GROSS'), COALESCE(tp.ptkp_status, 'TK/0'),
		       (ba.id IS NOT NULL),
		       COUNT(esc.id)::int,
		       COALESCE(SUM(CASE WHEN pc.is_fixed_wage AND pc.category = 'EARNING' THEN ROUND(esc.amount_or_rate) ELSE 0 END), 0)::bigint,
		       to_char(MAX(esc.effective_start_date), 'YYYY-MM-DD')
		FROM employees e
		LEFT JOIN employee_employments ee ON ee.employee_id = e.id AND ee.is_current
		LEFT JOIN departments d ON d.id = ee.department_id
		LEFT JOIN positions pos ON pos.id = ee.position_id
		LEFT JOIN employee_tax_profiles tp ON tp.employee_id = e.id
		LEFT JOIN employee_bank_accounts ba ON ba.employee_id = e.id
		LEFT JOIN employee_salary_components esc ON esc.employee_id = e.id AND esc.effective_end_date IS NULL
		LEFT JOIN payroll_components pc ON pc.id = esc.component_id
		WHERE ` + strings.Join(where, " AND ") + `
		GROUP BY e.id, d.name, pos.title, tp.tax_method, tp.ptkp_status, ba.id
		ORDER BY e.employee_code ASC`

	rows, err := r.q.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.SalaryStructureSummary, 0)
	for rows.Next() {
		var s domain.SalaryStructureSummary
		if err := rows.Scan(
			&s.EmployeeID, &s.EmployeeCode, &s.FullName,
			&s.DepartmentName, &s.PositionTitle, &s.EmploymentStatus,
			&s.TaxMethod, &s.PTKPStatus, &s.HasBankAccount,
			&s.ComponentCount, &s.TotalFixedWage, &s.LastEffectiveDate,
		); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *Postgres) GetEmployeeStructure(ctx context.Context, employeeID uuid.UUID) (*domain.EmployeeStructureResponse, error) {
	var res domain.EmployeeStructureResponse
	err := r.q.QueryRow(ctx, `
		SELECT e.id, e.employee_code, e.full_name,
		       COALESCE(d.name, ''), COALESCE(pos.title, ''),
		       COALESCE(tp.tax_method, 'GROSS'), COALESCE(tp.ptkp_status, 'TK/0')
		FROM employees e
		LEFT JOIN employee_employments ee ON ee.employee_id = e.id AND ee.is_current
		LEFT JOIN departments d ON d.id = ee.department_id
		LEFT JOIN positions pos ON pos.id = ee.position_id
		LEFT JOIN employee_tax_profiles tp ON tp.employee_id = e.id
		WHERE e.id = $1`, employeeID).Scan(
		&res.EmployeeID, &res.EmployeeCode, &res.FullName,
		&res.DepartmentName, &res.PositionTitle,
		&res.TaxMethod, &res.PTKPStatus,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}

	rows, err := r.q.Query(ctx, `
		SELECT esc.id, esc.employee_id, esc.component_id,
		       pc.code, pc.name, pc.category, pc.calculation_type, pc.is_fixed_wage,
		       esc.amount_or_rate::float8,
		       to_char(esc.effective_start_date, 'YYYY-MM-DD'),
		       to_char(esc.effective_end_date, 'YYYY-MM-DD'),
		       esc.notes, esc.created_at
		FROM employee_salary_components esc
		JOIN payroll_components pc ON pc.id = esc.component_id
		WHERE esc.employee_id = $1
		ORDER BY (esc.effective_end_date IS NOT NULL) ASC, pc.sort_order ASC, esc.effective_start_date DESC`, employeeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	res.Active = make([]domain.EmployeeSalaryComponent, 0)
	res.History = make([]domain.EmployeeSalaryComponent, 0)
	for rows.Next() {
		var it domain.EmployeeSalaryComponent
		if err := rows.Scan(
			&it.ID, &it.EmployeeID, &it.ComponentID,
			&it.ComponentCode, &it.ComponentName, &it.Category, &it.CalculationType, &it.IsFixedWage,
			&it.AmountOrRate, &it.EffectiveStartDate, &it.EffectiveEndDate, &it.Notes, &it.CreatedAt,
		); err != nil {
			return nil, err
		}
		if it.EffectiveEndDate == nil {
			res.Active = append(res.Active, it)
			if it.IsFixedWage && it.Category == domain.CatEarning {
				res.TotalFixedWage += int64(it.AmountOrRate + 0.5)
			}
		} else {
			res.History = append(res.History, it)
		}
	}
	return &res, rows.Err()
}

// ReplaceEmployeeStructure menyimpan struktur gaji aktif terbaru sambil menutup baris efektif sebelumnya (effective dating).
func (r *Postgres) ReplaceEmployeeStructure(ctx context.Context, employeeID, actor uuid.UUID, in domain.UpdateSalaryStructureInput) error {
	// Ambil seluruh baris aktif saat ini untuk karyawan ini (lock agar bebas race).
	rows, err := r.q.Query(ctx, `
		SELECT id, component_id, amount_or_rate::float8, to_char(effective_start_date, 'YYYY-MM-DD')
		FROM employee_salary_components
		WHERE employee_id = $1 AND effective_end_date IS NULL
		FOR UPDATE`, employeeID)
	if err != nil {
		return err
	}
	type curRow struct {
		id         uuid.UUID
		compID     uuid.UUID
		amount     float64
		startDate  string
	}
	current := make(map[uuid.UUID]curRow)
	for rows.Next() {
		var cr curRow
		if err := rows.Scan(&cr.id, &cr.compID, &cr.amount, &cr.startDate); err != nil {
			rows.Close()
			return err
		}
		current[cr.compID] = cr
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	desired := make(map[uuid.UUID]float64, len(in.Items))
	for _, it := range in.Items {
		if it.AmountOrRate > 0 {
			desired[it.ComponentID] = it.AmountOrRate
		}
	}

	// 1. Tutup komponen lama yang dihapus atau nominalnya berubah.
	for compID, cr := range current {
		newAmt, stillPresent := desired[compID]
		if stillPresent && newAmt == cr.amount {
			delete(desired, compID) // Tidak berubah — biarkan utuh!
			continue
		}
		if stillPresent && cr.startDate >= in.EffectiveStartDate {
			// Koreksi di tanggal efektif yang sama: perbarui di tempat agar constraint tanggal tetap valid.
			_, err = r.q.Exec(ctx, `
				UPDATE employee_salary_components
				SET amount_or_rate = $2, notes = $3, created_by = $4
				WHERE id = $1`, cr.id, newAmt, in.Notes, actor)
			if err != nil {
				return err
			}
			delete(desired, compID)
			continue
		}
		// Tutup baris lama dengan effective_end_date = MAX(effective_start_date, new_start - 1 day).
		_, err = r.q.Exec(ctx, `
			UPDATE employee_salary_components
			SET effective_end_date = GREATEST(effective_start_date, ($2::date - INTERVAL '1 day')::date)
			WHERE id = $1`, cr.id, in.EffectiveStartDate)
		if err != nil {
			return err
		}
	}

	// 2. Sisipkan baris efektif baru untuk komponen yang ditambah / berubah nilainya.
	for compID, amt := range desired {
		id, err := uuid.NewV7()
		if err != nil {
			return err
		}
		_, err = r.q.Exec(ctx, `
			INSERT INTO employee_salary_components
				(id, employee_id, component_id, amount_or_rate, effective_start_date, notes, created_by)
			VALUES ($1, $2, $3, $4, $5::date, $6, $7)`,
			id, employeeID, compID, amt, in.EffectiveStartDate, in.Notes, actor)
		if err != nil {
			return err
		}
	}
	return nil
}
