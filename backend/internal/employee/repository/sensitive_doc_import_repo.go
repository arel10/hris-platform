package repository

import (
	"context"

	"github.com/google/uuid"

	"hris/internal/employee/domain"
)

// ---------- Bank & tax ----------

func (r *Postgres) GetBankTax(ctx context.Context, employeeID uuid.UUID) (*domain.StoredBankTax, error) {
	var s domain.StoredBankTax
	err := r.q.QueryRow(ctx, `
		SELECT COALESCE(b.bank_name,''), COALESCE(b.bank_code,''), COALESCE(b.account_holder_name,''),
		       b.account_number_enc, COALESCE(b.account_number_last4,''), (b.id IS NOT NULL),
		       t.npwp_enc, t.bpjs_kesehatan_no_enc, t.bpjs_ketenagakerjaan_no_enc,
		       COALESCE(t.ptkp_status,'TK/0'), COALESCE(t.tax_method,'GROSS'),
		       to_char(GREATEST(b.updated_at, t.updated_at) AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"')
		FROM employees e
		LEFT JOIN employee_bank_accounts b ON b.employee_id = e.id
		LEFT JOIN employee_tax_profiles t ON t.employee_id = e.id
		WHERE e.id = $1`, employeeID).
		Scan(&s.BankName, &s.BankCode, &s.AccountHolder, &s.AccountEnc, &s.Last4, &s.HasBank,
			&s.NPWPEnc, &s.BPJSKesEnc, &s.BPJSKetEnc, &s.PTKPStatus, &s.TaxMethod, &s.UpdatedAt)
	if err != nil {
		return nil, mapErr(err)
	}
	return &s, nil
}

func (r *Postgres) UpsertBank(ctx context.Context, employeeID uuid.UUID, bankName, bankCode, holder string, enc []byte, last4 string) error {
	_, err := r.q.Exec(ctx, `
		INSERT INTO employee_bank_accounts (employee_id, bank_name, bank_code, account_number_enc, account_number_last4, account_holder_name)
		VALUES ($1,$2,$3,$4,$5,$6)
		ON CONFLICT (employee_id) DO UPDATE SET bank_name=EXCLUDED.bank_name, bank_code=EXCLUDED.bank_code,
			account_number_enc=EXCLUDED.account_number_enc, account_number_last4=EXCLUDED.account_number_last4,
			account_holder_name=EXCLUDED.account_holder_name, updated_at=NOW()`,
		employeeID, bankName, bankCode, enc, last4, holder)
	return mapErr(err)
}

func (r *Postgres) UpsertTax(ctx context.Context, employeeID uuid.UUID, npwp []byte, ptkp, method string, bpjsKes, bpjsKet []byte) error {
	_, err := r.q.Exec(ctx, `
		INSERT INTO employee_tax_profiles (employee_id, npwp_enc, ptkp_status, tax_method, bpjs_kesehatan_no_enc, bpjs_ketenagakerjaan_no_enc)
		VALUES ($1,$2,$3,$4,$5,$6)
		ON CONFLICT (employee_id) DO UPDATE SET npwp_enc=EXCLUDED.npwp_enc, ptkp_status=EXCLUDED.ptkp_status,
			tax_method=EXCLUDED.tax_method, bpjs_kesehatan_no_enc=EXCLUDED.bpjs_kesehatan_no_enc,
			bpjs_ketenagakerjaan_no_enc=EXCLUDED.bpjs_ketenagakerjaan_no_enc, updated_at=NOW()`,
		employeeID, npwp, ptkp, method, bpjsKes, bpjsKet)
	return mapErr(err)
}

// ---------- Documents ----------

func (r *Postgres) InsertDocument(ctx context.Context, d domain.NewDocument) error {
	_, err := r.q.Exec(ctx, `
		INSERT INTO employee_documents (id, employee_id, document_type, file_name, storage_key, mime_type, file_size_bytes, expires_at, uploaded_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		d.ID, d.EmployeeID, d.Type, d.FileName, d.Key, d.Mime, d.Size, d.ExpiresAt, d.UploadedBy)
	return mapErr(err)
}

const docSelect = `
	SELECT id, employee_id, document_type, file_name, mime_type, file_size_bytes,
	       to_char(expires_at,'YYYY-MM-DD'), uploaded_by, created_at, storage_key
	FROM employee_documents`

func scanDoc(row interface{ Scan(...any) error }) (domain.Document, error) {
	var d domain.Document
	err := row.Scan(&d.ID, &d.EmployeeID, &d.DocumentType, &d.FileName, &d.MimeType, &d.FileSizeBytes,
		&d.ExpiresAt, &d.UploadedBy, &d.CreatedAt, &d.StorageKey)
	return d, err
}

func (r *Postgres) ListDocuments(ctx context.Context, employeeID uuid.UUID) ([]domain.Document, error) {
	rows, err := r.q.Query(ctx, docSelect+` WHERE employee_id=$1 AND deleted_at IS NULL ORDER BY created_at DESC`, employeeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Document{}
	for rows.Next() {
		d, err := scanDoc(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (r *Postgres) GetDocument(ctx context.Context, employeeID, docID uuid.UUID) (*domain.Document, error) {
	d, err := scanDoc(r.q.QueryRow(ctx, docSelect+` WHERE id=$1 AND employee_id=$2 AND deleted_at IS NULL`, docID, employeeID))
	if err != nil {
		return nil, mapErr(err)
	}
	return &d, nil
}

func (r *Postgres) SoftDeleteDocument(ctx context.Context, employeeID, docID uuid.UUID) error {
	tag, err := r.q.Exec(ctx, `UPDATE employee_documents SET deleted_at = NOW() WHERE id=$1 AND employee_id=$2 AND deleted_at IS NULL`, docID, employeeID)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() != 1 {
		return domain.ErrNotFound
	}
	return nil
}

// ---------- Import support ----------

func (r *Postgres) loadMap(ctx context.Context, query string) (map[string]uuid.UUID, error) {
	rows, err := r.q.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := map[string]uuid.UUID{}
	for rows.Next() {
		var code string
		var id uuid.UUID
		if err := rows.Scan(&code, &id); err != nil {
			return nil, err
		}
		m[code] = id
	}
	return m, rows.Err()
}

func (r *Postgres) LoadRefs(ctx context.Context, managerCodes []string) (*domain.Refs, error) {
	refs := &domain.Refs{Employees: map[string]uuid.UUID{}}
	var err error
	if refs.Departments, err = r.loadMap(ctx, `SELECT code, id FROM departments WHERE is_active`); err != nil {
		return nil, err
	}
	if refs.Positions, err = r.loadMap(ctx, `SELECT code, id FROM positions WHERE is_active`); err != nil {
		return nil, err
	}
	if refs.Offices, err = r.loadMap(ctx, `SELECT code, id FROM office_locations WHERE is_active`); err != nil {
		return nil, err
	}
	// Hanya muat karyawan aktif yang benar-benar dirujuk sebagai manager_code di file import (hindari full-table scan).
	if len(managerCodes) > 0 {
		rows, err := r.q.Query(ctx, `
			SELECT employee_code, id FROM employees
			WHERE employee_code = ANY($1) AND employment_status NOT IN ('RESIGNED','TERMINATED','RETIRED')`,
			managerCodes)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var code string
			var id uuid.UUID
			if err := rows.Scan(&code, &id); err != nil {
				return nil, err
			}
			refs.Employees[code] = id
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	if refs.Roles, err = r.loadMap(ctx, `SELECT code, id FROM roles`); err != nil {
		return nil, err
	}
	return refs, nil
}

func (r *Postgres) FindExisting(ctx context.Context, emails, codes, nikHashes []string) (*domain.Existing, error) {
	ex := &domain.Existing{Emails: map[string]bool{}, Codes: map[string]bool{}, NIKs: map[string]bool{}}
	collect := func(query string, arg []string, dst map[string]bool) error {
		if len(arg) == 0 {
			return nil
		}
		rows, err := r.q.Query(ctx, query, arg)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var v string
			if err := rows.Scan(&v); err != nil {
				return err
			}
			dst[v] = true
		}
		return rows.Err()
	}
	if err := collect(`SELECT email FROM users WHERE email = ANY($1)`, emails, ex.Emails); err != nil {
		return nil, err
	}
	if err := collect(`SELECT employee_code FROM employees WHERE employee_code = ANY($1)`, codes, ex.Codes); err != nil {
		return nil, err
	}
	if err := collect(`SELECT national_id_hash FROM employees WHERE national_id_hash = ANY($1)`, nikHashes, ex.NIKs); err != nil {
		return nil, err
	}
	return ex, nil
}
