package repository

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"hris/internal/employee/domain"
	"hris/internal/httpx"
	"hris/internal/rbac"
)

func (r *Postgres) NextEmployeeCode(ctx context.Context) (string, error) {
	var code string
	err := r.q.QueryRow(ctx, `SELECT 'EMP' || lpad(nextval('employee_code_seq')::text, 5, '0')`).Scan(&code)
	return code, err
}

func (r *Postgres) NextEmployeeCodes(ctx context.Context, count int) ([]string, error) {
	if count <= 0 {
		return nil, nil
	}
	rows, err := r.q.Query(ctx, `SELECT 'EMP' || lpad(nextval('employee_code_seq')::text, 5, '0') FROM generate_series(1, $1)`, count)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	codes := make([]string, 0, count)
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			return nil, err
		}
		codes = append(codes, c)
	}
	return codes, rows.Err()
}

func (r *Postgres) CheckActiveRefs(ctx context.Context, deptID, posID, officeID uuid.UUID, managerID *uuid.UUID) (domain.ActiveRefStatus, error) {
	var st domain.ActiveRefStatus
	err := r.q.QueryRow(ctx, `
		SELECT
			EXISTS (SELECT 1 FROM departments WHERE id = $1 AND is_active),
			EXISTS (SELECT 1 FROM positions WHERE id = $2 AND is_active),
			EXISTS (SELECT 1 FROM office_locations WHERE id = $3 AND is_active),
			($4::uuid IS NULL OR EXISTS (
				SELECT 1 FROM employees WHERE id = $4 AND employment_status NOT IN ('RESIGNED','TERMINATED','RETIRED')
			))`, deptID, posID, officeID, managerID).Scan(&st.DeptOK, &st.PosOK, &st.OfficeOK, &st.ManagerOK)
	return st, err
}

func (r *Postgres) BulkInsertImport(ctx context.Context, rows []domain.BulkImportRow) error {
	if len(rows) == 0 {
		return nil
	}
	b := &pgx.Batch{}
	for _, row := range rows {
		b.Queue(`INSERT INTO users (id, role_id, email, full_name, status) VALUES ($1,$2,$3,$4,'PENDING_ACTIVATION')`,
			row.UserID, row.RoleID, row.Email, row.FullName)
	}
	for _, row := range rows {
		e := row.Employee
		b.Queue(`
			INSERT INTO employees (id, user_id, employee_code, full_name, national_id_enc, national_id_hash, personal_email,
				phone_number, birth_date, gender, marital_status, address, emergency_contact_name, emergency_contact_phone,
				join_date, employment_status)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)`,
			e.ID, e.UserID, e.Code, e.FullName, e.NationalIDEnc, e.NationalIDHash, e.PersonalEmail, e.Phone, e.BirthDate,
			e.Gender, e.Marital, e.Address, e.EmergencyName, e.EmergencyPhone, e.JoinDate, e.Status)
	}
	for _, row := range rows {
		em := row.Employment
		b.Queue(`
			INSERT INTO employee_employments (id, employee_id, department_id, position_id, office_location_id, manager_id,
				employment_type, effective_start_date, effective_end_date, is_current, change_reason)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`,
			em.ID, em.EmployeeID, em.DepartmentID, em.PositionID, em.OfficeLocationID, em.ManagerID, em.Type, em.Start, em.End, em.Current, em.Reason)
	}
	br := r.q.SendBatch(ctx, b)
	for range b.Len() {
		if _, err := br.Exec(); err != nil {
			_ = br.Close()
			return mapErr(err)
		}
	}
	return mapErr(br.Close())
}

func (r *Postgres) RoleIDByCode(ctx context.Context, code string) (uuid.UUID, error) {
	var id uuid.UUID
	err := r.q.QueryRow(ctx, `SELECT id FROM roles WHERE code=$1`, code).Scan(&id)
	return id, mapErr(err)
}

func (r *Postgres) InsertUser(ctx context.Context, id, roleID uuid.UUID, email, fullName string) error {
	_, err := r.q.Exec(ctx, `INSERT INTO users (id, role_id, email, full_name, status) VALUES ($1,$2,$3,$4,'PENDING_ACTIVATION')`,
		id, roleID, email, fullName)
	return mapErr(err)
}

func (r *Postgres) InsertEmployee(ctx context.Context, e domain.NewEmployee) error {
	_, err := r.q.Exec(ctx, `
		INSERT INTO employees (id, user_id, employee_code, full_name, national_id_enc, national_id_hash, personal_email,
			phone_number, birth_date, gender, marital_status, address, emergency_contact_name, emergency_contact_phone,
			join_date, employment_status)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)`,
		e.ID, e.UserID, e.Code, e.FullName, e.NationalIDEnc, e.NationalIDHash, e.PersonalEmail, e.Phone, e.BirthDate,
		e.Gender, e.Marital, e.Address, e.EmergencyName, e.EmergencyPhone, e.JoinDate, e.Status)
	return mapErr(err)
}

func (r *Postgres) InsertEmployment(ctx context.Context, e domain.NewEmployment) error {
	_, err := r.q.Exec(ctx, `
		INSERT INTO employee_employments (id, employee_id, department_id, position_id, office_location_id, manager_id,
			employment_type, effective_start_date, effective_end_date, is_current, change_reason)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`,
		e.ID, e.EmployeeID, e.DepartmentID, e.PositionID, e.OfficeLocationID, e.ManagerID, e.Type, e.Start, e.End, e.Current, e.Reason)
	return mapErr(err)
}

// ---------- List ----------

const listFrom = `
	FROM employees e
	JOIN users u ON u.id = e.user_id
	LEFT JOIN employee_employments ee ON ee.employee_id = e.id AND ee.is_current
	LEFT JOIN departments d ON d.id = ee.department_id
	LEFT JOIN positions p ON p.id = ee.position_id
	LEFT JOIN office_locations o ON o.id = ee.office_location_id
	LEFT JOIN employees m ON m.id = ee.manager_id`

const listSelect = `
	SELECT e.id, e.employee_code, e.full_name, u.email, u.status, e.employment_status,
	       to_char(e.join_date, 'YYYY-MM-DD'),
	       ee.department_id, d.name, ee.position_id, p.title, ee.office_location_id, o.name,
	       ee.manager_id, m.full_name, ee.employment_type, e.phone_number`

// scopedWhere menggabungkan scope RBAC (selalu) dan filter pencarian dalam satu klausa terparameter.
func scopedWhere(scope rbac.ResolvedScope, f domain.Filter) (string, []any) {
	cond, args := scope.SQLCondition("e.id", 1)
	conds := []string{cond}
	add := func(expr string, v any) {
		args = append(args, v)
		conds = append(conds, fmt.Sprintf(expr, len(args)))
	}
	if s := strings.TrimSpace(f.Search); s != "" {
		args = append(args, "%"+strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)+"%")
		n := len(args)
		conds = append(conds, fmt.Sprintf(`(e.full_name ILIKE $%d ESCAPE '\' OR e.employee_code ILIKE $%d ESCAPE '\' OR u.email ILIKE $%d ESCAPE '\')`, n, n, n))
	}
	if f.NationalIDHash != "" {
		add("e.national_id_hash = $%d", f.NationalIDHash)
	}
	if f.DepartmentID != nil {
		add("ee.department_id = $%d", *f.DepartmentID)
	}
	if f.PositionID != nil {
		add("ee.position_id = $%d", *f.PositionID)
	}
	if f.OfficeLocationID != nil {
		add("ee.office_location_id = $%d", *f.OfficeLocationID)
	}
	if f.EmploymentType != "" {
		add("ee.employment_type = $%d", f.EmploymentType)
	}
	if f.Status != "" {
		add("e.employment_status = $%d", f.Status)
	}
	return " WHERE " + strings.Join(conds, " AND "), args
}

func scanListItem(row interface{ Scan(...any) error }) (domain.ListItem, error) {
	var i domain.ListItem
	err := row.Scan(&i.ID, &i.EmployeeCode, &i.FullName, &i.Email, &i.UserStatus, &i.EmploymentStatus, &i.JoinDate,
		&i.DepartmentID, &i.DepartmentName, &i.PositionID, &i.PositionTitle, &i.OfficeLocationID, &i.OfficeLocationName,
		&i.ManagerID, &i.ManagerName, &i.EmploymentType, &i.PhoneNumber)
	return i, err
}

// countFrom hanya melakukan JOIN yang dipakai pada klausa WHERE (menghindari 4 LEFT JOIN lookup yang tidak perlu).
const countFrom = `
	FROM employees e
	JOIN users u ON u.id = e.user_id
	LEFT JOIN employee_employments ee ON ee.employee_id = e.id AND ee.is_current`

func (r *Postgres) List(ctx context.Context, scope rbac.ResolvedScope, f domain.Filter, p httpx.PageRequest) (domain.PageResult[domain.ListItem], error) {
	where, args := scopedWhere(scope, f)
	var total int
	if err := r.q.QueryRow(ctx, `SELECT COUNT(*)`+countFrom+where, args...).Scan(&total); err != nil {
		return domain.PageResult[domain.ListItem]{}, err
	}
	args = append(args, p.PerPage, p.Offset())
	rows, err := r.q.Query(ctx, listSelect+listFrom+where+
		fmt.Sprintf(` ORDER BY e.full_name, e.id LIMIT $%d OFFSET $%d`, len(args)-1, len(args)), args...)
	if err != nil {
		return domain.PageResult[domain.ListItem]{}, err
	}
	defer rows.Close()
	items := []domain.ListItem{}
	for rows.Next() {
		it, err := scanListItem(rows)
		if err != nil {
			return domain.PageResult[domain.ListItem]{}, err
		}
		items = append(items, it)
	}
	return domain.PageResult[domain.ListItem]{Items: items, Total: total}, rows.Err()
}

func (r *Postgres) ListAll(ctx context.Context, scope rbac.ResolvedScope, f domain.Filter, limit int) ([]domain.ListItem, error) {
	where, args := scopedWhere(scope, f)
	args = append(args, limit)
	rows, err := r.q.Query(ctx, listSelect+listFrom+where+fmt.Sprintf(` ORDER BY e.employee_code LIMIT $%d`, len(args)), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []domain.ListItem{}
	for rows.Next() {
		it, err := scanListItem(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

// ---------- Detail ----------

func (r *Postgres) Get(ctx context.Context, scope rbac.ResolvedScope, id uuid.UUID) (*domain.Detail, error) {
	cond, args := scope.SQLCondition("e.id", 2)
	args = append([]any{id}, args...)
	var d domain.Detail
	err := r.q.QueryRow(ctx, `
		SELECT e.id, e.user_id, e.employee_code, e.full_name, u.email, u.status, e.personal_email, e.phone_number,
		       to_char(e.birth_date,'YYYY-MM-DD'), e.gender, e.marital_status, e.address,
		       e.emergency_contact_name, e.emergency_contact_phone, to_char(e.join_date,'YYYY-MM-DD'),
		       to_char(e.resign_date,'YYYY-MM-DD'), e.employment_status, e.national_id_enc
		FROM employees e JOIN users u ON u.id = e.user_id
		WHERE e.id = $1 AND `+cond, args...).
		Scan(&d.ID, &d.UserID, &d.EmployeeCode, &d.FullName, &d.Email, &d.UserStatus, &d.PersonalEmail, &d.PhoneNumber,
			&d.BirthDate, &d.Gender, &d.MaritalStatus, &d.Address, &d.EmergencyContactName, &d.EmergencyContactPhone,
			&d.JoinDate, &d.ResignDate, &d.EmploymentStatus, &d.NationalIDEnc)
	if err != nil {
		return nil, mapErr(err)
	}
	emp, err := r.CurrentEmployment(ctx, d.ID)
	if err != nil && err != domain.ErrNotFound {
		return nil, err
	}
	d.Employment = emp
	return &d, nil
}

func (r *Postgres) ExistsScoped(ctx context.Context, scope rbac.ResolvedScope, id uuid.UUID) (bool, error) {
	cond, args := scope.SQLCondition("e.id", 2)
	args = append([]any{id}, args...)
	var ok bool
	err := r.q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM employees e WHERE e.id = $1 AND `+cond+`)`, args...).Scan(&ok)
	return ok, err
}

func (r *Postgres) LockEmployeeForUpdate(ctx context.Context, id uuid.UUID) (uuid.UUID, string, string, error) {
	var userID uuid.UUID
	var roleCode, disabledReason string
	err := r.q.QueryRow(ctx, `
		SELECT e.user_id, r.code, u.disabled_reason
		FROM employees e
		JOIN users u ON u.id = e.user_id
		JOIN roles r ON r.id = u.role_id
		WHERE e.id = $1 FOR UPDATE OF e, u`, id).Scan(&userID, &roleCode, &disabledReason)
	return userID, roleCode, disabledReason, mapErr(err)
}

func (r *Postgres) EmployeeIDByUser(ctx context.Context, userID uuid.UUID) (uuid.UUID, error) {
	var id uuid.UUID
	err := r.q.QueryRow(ctx, `SELECT id FROM employees WHERE user_id = $1`, userID).Scan(&id)
	return id, mapErr(err)
}

const employmentSelect = `
	SELECT ee.id, ee.department_id, d.name, ee.position_id, p.title, ee.office_location_id, o.name,
	       ee.manager_id, m.full_name, ee.employment_type, to_char(ee.effective_start_date,'YYYY-MM-DD'),
	       to_char(ee.effective_end_date,'YYYY-MM-DD'), ee.is_current, ee.change_reason
	FROM employee_employments ee
	JOIN departments d ON d.id = ee.department_id
	JOIN positions p ON p.id = ee.position_id
	JOIN office_locations o ON o.id = ee.office_location_id
	LEFT JOIN employees m ON m.id = ee.manager_id`

func scanEmployment(row interface{ Scan(...any) error }) (domain.Employment, error) {
	var e domain.Employment
	err := row.Scan(&e.ID, &e.DepartmentID, &e.DepartmentName, &e.PositionID, &e.PositionTitle, &e.OfficeLocationID,
		&e.OfficeLocationName, &e.ManagerID, &e.ManagerName, &e.EmploymentType, &e.EffectiveStartDate,
		&e.EffectiveEndDate, &e.IsCurrent, &e.ChangeReason)
	return e, err
}

func (r *Postgres) CurrentEmployment(ctx context.Context, employeeID uuid.UUID) (*domain.Employment, error) {
	e, err := scanEmployment(r.q.QueryRow(ctx, employmentSelect+` WHERE ee.employee_id = $1 AND ee.is_current`, employeeID))
	if err != nil {
		return nil, mapErr(err)
	}
	return &e, nil
}

func (r *Postgres) ListEmployments(ctx context.Context, employeeID uuid.UUID) ([]domain.Employment, error) {
	rows, err := r.q.Query(ctx, employmentSelect+` WHERE ee.employee_id = $1 ORDER BY ee.effective_start_date DESC, ee.created_at DESC`, employeeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Employment{}
	for rows.Next() {
		e, err := scanEmployment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// ---------- Mutations ----------

var updatableColumns = map[string]bool{
	"full_name": true, "personal_email": true, "phone_number": true, "birth_date": true, "gender": true,
	"marital_status": true, "address": true, "emergency_contact_name": true, "emergency_contact_phone": true,
}

func (r *Postgres) UpdateColumns(ctx context.Context, id uuid.UUID, cols map[string]any) error {
	if len(cols) == 0 {
		return nil
	}
	keys := make([]string, 0, len(cols))
	for k := range cols {
		if !updatableColumns[k] {
			return fmt.Errorf("kolom tidak diizinkan: %s", k)
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	sets := make([]string, 0, len(keys)+1)
	args := []any{id}
	for _, k := range keys {
		args = append(args, cols[k])
		sets = append(sets, fmt.Sprintf("%s = $%d", k, len(args)))
	}
	sets = append(sets, "updated_at = NOW()")
	tag, err := r.q.Exec(ctx, `UPDATE employees SET `+strings.Join(sets, ", ")+` WHERE id = $1`, args...)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() != 1 {
		return domain.ErrNotFound
	}
	if name, ok := cols["full_name"]; ok {
		if _, err := r.q.Exec(ctx, `UPDATE users SET full_name=$2, updated_at=NOW() WHERE id = (SELECT user_id FROM employees WHERE id=$1)`, id, name); err != nil {
			return mapErr(err)
		}
	}
	return nil
}

func (r *Postgres) UpdateNationalID(ctx context.Context, id uuid.UUID, enc []byte, hash *string) error {
	_, err := r.q.Exec(ctx, `UPDATE employees SET national_id_enc=$2, national_id_hash=$3, updated_at=NOW() WHERE id=$1`, id, enc, hash)
	return mapErr(err)
}

func (r *Postgres) CloseCurrentEmployment(ctx context.Context, employeeID uuid.UUID, end time.Time) error {
	_, err := r.q.Exec(ctx, `
		UPDATE employee_employments
		SET is_current = false, effective_end_date = LEAST(COALESCE(effective_end_date, $2::date), $2::date)
		WHERE employee_id = $1 AND is_current`, employeeID, end)
	return mapErr(err)
}

func (r *Postgres) ManagerWouldCycle(ctx context.Context, employeeID, managerID uuid.UUID) (bool, error) {
	// Advisory lock transaksional menserialisasi perubahan hierarki atasan agar dua mutasi paralel tidak membentuk siklus A <-> B.
	const mgrHierarchyLockID int64 = 727274011
	if _, err := r.q.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, mgrHierarchyLockID); err != nil {
		return false, err
	}
	var cycle bool
	err := r.q.QueryRow(ctx, `
		WITH RECURSIVE chain AS (
			SELECT $2::uuid AS id
			UNION
			SELECT ee.manager_id FROM employee_employments ee JOIN chain c ON ee.employee_id = c.id
			WHERE ee.is_current AND ee.manager_id IS NOT NULL
		)
		SELECT EXISTS (SELECT 1 FROM chain WHERE id = $1)`, employeeID, managerID).Scan(&cycle)
	return cycle, err
}

func (r *Postgres) SetStatus(ctx context.Context, id uuid.UUID, status string, resign *time.Time) (uuid.UUID, error) {
	var userID uuid.UUID
	err := r.q.QueryRow(ctx, `UPDATE employees SET employment_status=$2, resign_date=$3, updated_at=NOW() WHERE id=$1 RETURNING user_id`,
		id, status, resign).Scan(&userID)
	return userID, mapErr(err)
}

func (r *Postgres) SetUserAccess(ctx context.Context, userID uuid.UUID, disable bool) error {
	var err error
	if disable {
		_, err = r.q.Exec(ctx, `
			UPDATE users
			SET status='DISABLED',
			    disabled_reason = CASE WHEN disabled_reason = 'ADMIN' THEN 'ADMIN' ELSE 'OFFBOARDING' END,
			    token_version = token_version + 1,
			    updated_at = NOW()
			WHERE id = $1`, userID)
	} else {
		// Hanya aktifkan kembali akun yang dinonaktifkan karena OFFBOARDING (jangan membangkitkan suspensi ADMIN).
		_, err = r.q.Exec(ctx, `
			UPDATE users
			SET status = CASE WHEN password_hash IS NULL THEN 'PENDING_ACTIVATION' ELSE 'ACTIVE' END,
			    disabled_reason = '',
			    failed_login_attempts = 0, locked_until = NULL, updated_at = NOW()
			WHERE id = $1 AND status = 'DISABLED' AND disabled_reason = 'OFFBOARDING'`, userID)
	}
	return err
}

func (r *Postgres) RevokeUserTokens(ctx context.Context, userID uuid.UUID) error {
	_, err := r.q.Exec(ctx, `UPDATE refresh_tokens SET revoked_at=NOW() WHERE user_id=$1 AND revoked_at IS NULL`, userID)
	return err
}
