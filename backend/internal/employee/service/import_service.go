package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/xuri/excelize/v2"

	"hris/internal/audit"
	"hris/internal/employee/domain"
	"hris/internal/httpx"
)

const MaxImportRows = 1000

// ImportColumns urutan kolom pada template Excel.
var ImportColumns = []string{
	"email", "full_name", "employee_code", "national_id", "personal_email", "phone_number", "birth_date",
	"gender", "marital_status", "address", "emergency_contact_name", "emergency_contact_phone", "join_date",
	"employment_status", "employment_type", "effective_end_date", "department_code", "position_code", "office_code", "manager_code", "role_code",
}

var importRequired = []string{"email", "full_name", "join_date", "employment_type", "department_code", "position_code", "office_code"}

type ImportRowError struct {
	Row   int    `json:"row"`
	Field string `json:"field"`
	Issue string `json:"issue"`
}

type ImportResult struct {
	DryRun                 bool             `json:"dry_run"`
	TotalRows              int              `json:"total_rows"`
	ValidRows              int              `json:"valid_rows"`
	Created                int              `json:"created"`
	Committed              bool             `json:"committed"`
	ActivationEmailsQueued int              `json:"activation_emails_queued"`
	Errors                 []ImportRowError `json:"errors"`
}

type importRow struct {
	rowNo   int
	in      domain.CreateInput
	empID   uuid.UUID
	userID  uuid.UUID
	mgrCode string
}

// ImportTemplate menghasilkan template .xlsx (kolom bertipe teks agar tanggal/NIK tidak berubah format).
func (s *Service) ImportTemplate() ([]byte, error) {
	f := excelize.NewFile()
	defer f.Close()
	sheet := "Karyawan"
	f.SetSheetName("Sheet1", sheet)
	text, _ := f.NewStyle(&excelize.Style{NumFmt: 49})
	head, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}, Fill: excelize.Fill{Type: "pattern", Color: []string{"#EEEEEE"}, Pattern: 1}})
	for i, c := range ImportColumns {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		_ = f.SetCellValue(sheet, cell, c)
		col, _ := excelize.ColumnNumberToName(i + 1)
		_ = f.SetColWidth(sheet, col, col, 22)
		_ = f.SetColStyle(sheet, col, text)
	}
	last, _ := excelize.CoordinatesToCellName(len(ImportColumns), 1)
	_ = f.SetCellStyle(sheet, "A1", last, head)

	help := "Petunjuk"
	_, _ = f.NewSheet(help)
	lines := []string{
		"Petunjuk pengisian template import karyawan",
		"Baris pertama (header) jangan diubah. Maksimal 1000 baris data.",
		"Wajib: email, full_name, join_date, employment_type, department_code, position_code, office_code.",
		"Tanggal: YYYY-MM-DD (contoh 2024-01-15). employment_type: PERMANENT atau PKWT (PKWT wajib isi effective_end_date).",
		"employment_status: ACTIVE (default) atau PROBATION. gender: MALE/FEMALE. marital_status: SINGLE/MARRIED/DIVORCED/WIDOWED.",
		"national_id: 16 digit (opsional, disimpan terenkripsi). manager_code: employee_code atasan (boleh yang ada di file ini).",
		"employee_code kosong = dibuatkan otomatis. role_code hanya dapat diisi oleh administrator sistem (default EMPLOYEE).",
		"Gunakan 'Pratinjau' (dry run) dahulu untuk melihat error per baris sebelum commit.",
	}
	for i, l := range lines {
		_ = f.SetCellValue(help, fmt.Sprintf("A%d", i+1), l)
	}
	_ = f.SetColWidth(help, "A", "A", 120)
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func normHeader(h string) string {
	return strings.ReplaceAll(strings.ToLower(strings.TrimSpace(h)), " ", "_")
}

// normDate menerima YYYY-MM-DD, DD/MM/YYYY, atau DD-MM-YYYY.
func normDate(v string) string {
	v = strings.TrimSpace(v)
	for _, layout := range []string{"02/01/2006", "02-01-2006", "2/1/2006"} {
		if t, err := time.Parse(layout, v); err == nil {
			return t.Format(domain.DateLayout)
		}
	}
	return v
}

func (s *Service) Import(ctx context.Context, actor Actor, data io.Reader, dryRun bool) (*ImportResult, error) {
	f, err := excelize.OpenReader(data)
	if err != nil {
		return nil, httpx.Validation(httpx.Detail{Field: "file", Issue: "File bukan Excel (.xlsx) yang valid"})
	}
	defer f.Close()
	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		return nil, httpx.Validation(httpx.Detail{Field: "file", Issue: "Workbook kosong"})
	}
	rows, err := f.GetRows(sheets[0])
	if err != nil || len(rows) < 2 {
		return nil, httpx.Validation(httpx.Detail{Field: "file", Issue: "Tidak ada baris data pada sheet pertama"})
	}
	if len(rows)-1 > MaxImportRows {
		return nil, httpx.Validation(httpx.Detail{Field: "file", Issue: fmt.Sprintf("Maksimal %d baris data per import", MaxImportRows)})
	}
	col := map[string]int{}
	for i, h := range rows[0] {
		col[normHeader(h)] = i
	}
	var missing []httpx.Detail
	for _, h := range importRequired {
		if _, ok := col[h]; !ok {
			missing = append(missing, httpx.Detail{Field: h, Issue: "Kolom wajib tidak ditemukan pada header"})
		}
	}
	if len(missing) > 0 {
		return nil, httpx.Validation(missing...)
	}

	refs, err := s.repo.LoadRefs(ctx)
	if err != nil {
		return nil, err
	}
	get := func(r []string, name string) string {
		if i, ok := col[name]; ok && i < len(r) {
			return strings.TrimSpace(r[i])
		}
		return ""
	}

	res := &ImportResult{DryRun: dryRun, Errors: []ImportRowError{}}
	var parsed []*importRow
	fileCodes := map[string]uuid.UUID{}
	seenEmail, seenCode, seenNIK := map[string]int{}, map[string]int{}, map[string]int{}

	for i, r := range rows[1:] {
		rowNo := i + 2
		empty := true
		for _, c := range r {
			if strings.TrimSpace(c) != "" {
				empty = false
				break
			}
		}
		if empty {
			continue
		}
		res.TotalRows++
		empID, _ := uuid.NewV7()
		userID, _ := uuid.NewV7()
		pr := &importRow{rowNo: rowNo, empID: empID, userID: userID, mgrCode: strings.ToUpper(get(r, "manager_code"))}
		in := domain.CreateInput{
			Email: get(r, "email"), FullName: get(r, "full_name"), EmployeeCode: get(r, "employee_code"),
			NationalID: strings.ReplaceAll(get(r, "national_id"), " ", ""), PersonalEmail: get(r, "personal_email"),
			PhoneNumber: get(r, "phone_number"), BirthDate: normDate(get(r, "birth_date")), Gender: get(r, "gender"),
			MaritalStatus: get(r, "marital_status"), Address: get(r, "address"),
			EmergencyContactName: get(r, "emergency_contact_name"), EmergencyContactPhone: get(r, "emergency_contact_phone"),
			JoinDate: normDate(get(r, "join_date")), EmploymentStatus: get(r, "employment_status"),
			EmploymentType: get(r, "employment_type"), EffectiveEndDate: normDate(get(r, "effective_end_date")),
		}
		var rowErrs []ImportRowError
		addErr := func(field, issue string) {
			rowErrs = append(rowErrs, ImportRowError{Row: rowNo, Field: field, Issue: issue})
		}
		lookup := func(m map[string]uuid.UUID, code, field, label string) uuid.UUID {
			id, ok := m[strings.ToUpper(code)]
			if !ok {
				addErr(field, label+" '"+code+"' tidak ditemukan atau nonaktif")
			}
			return id
		}
		in.DepartmentID = lookup(refs.Departments, get(r, "department_code"), "department_code", "Departemen")
		in.PositionID = lookup(refs.Positions, get(r, "position_code"), "position_code", "Jabatan")
		in.OfficeLocationID = lookup(refs.Offices, get(r, "office_code"), "office_code", "Lokasi kantor")
		if rc := get(r, "role_code"); rc != "" {
			if !actor.CanAssignRole {
				addErr("role_code", "Hanya administrator sistem yang dapat menentukan role")
			} else if id, ok := refs.Roles[strings.ToUpper(rc)]; ok {
				in.RoleID = &id
			} else {
				addErr("role_code", "Role '"+rc+"' tidak ditemukan")
			}
		}
		if err := in.Validate(); err != nil {
			var ae *httpx.APIError
			if errors.As(err, &ae) {
				for _, d := range ae.Details {
					addErr(d.Field, d.Issue)
				}
			}
		}
		dupe := func(seen map[string]int, key, field, issue string) {
			if key == "" {
				return
			}
			if first, ok := seen[key]; ok {
				addErr(field, fmt.Sprintf("%s (sama dengan baris %d)", issue, first))
			} else {
				seen[key] = rowNo
			}
		}
		dupe(seenEmail, in.Email, "email", "Email duplikat dalam file")
		dupe(seenCode, in.EmployeeCode, "employee_code", "Kode karyawan duplikat dalam file")
		dupe(seenNIK, in.NationalID, "national_id", "NIK duplikat dalam file")
		if in.EmployeeCode != "" {
			fileCodes[in.EmployeeCode] = empID
		}
		pr.in = in
		if len(rowErrs) > 0 {
			res.Errors = append(res.Errors, rowErrs...)
			continue
		}
		parsed = append(parsed, pr)
	}

	// Cek bentrok dengan data yang sudah ada (satu query per jenis, bukan per baris).
	var emails, codes, niks []string
	for _, p := range parsed {
		emails = append(emails, p.in.Email)
		if p.in.EmployeeCode != "" {
			codes = append(codes, p.in.EmployeeCode)
		}
		if p.in.NationalID != "" {
			niks = append(niks, s.cipher.BlindIndex(p.in.NationalID))
		}
	}
	ex, err := s.repo.FindExisting(ctx, emails, codes, niks)
	if err != nil {
		return nil, err
	}
	valid := parsed[:0]
	for _, p := range parsed {
		bad := false
		if ex.Emails[p.in.Email] {
			res.Errors = append(res.Errors, ImportRowError{p.rowNo, "email", "Email sudah terdaftar"})
			bad = true
		}
		if p.in.EmployeeCode != "" && ex.Codes[p.in.EmployeeCode] {
			res.Errors = append(res.Errors, ImportRowError{p.rowNo, "employee_code", "Kode karyawan sudah digunakan"})
			bad = true
		}
		if p.in.NationalID != "" && ex.NIKs[s.cipher.BlindIndex(p.in.NationalID)] {
			res.Errors = append(res.Errors, ImportRowError{p.rowNo, "national_id", "NIK sudah terdaftar"})
			bad = true
		}
		if p.mgrCode != "" {
			if id, ok := refs.Employees[p.mgrCode]; ok {
				p.in.ManagerID = &id
			} else if id, ok := fileCodes[p.mgrCode]; ok {
				if id == p.empID {
					res.Errors = append(res.Errors, ImportRowError{p.rowNo, "manager_code", "Karyawan tidak dapat menjadi atasan dirinya sendiri"})
					bad = true
				} else {
					p.in.ManagerID = &id
				}
			} else {
				res.Errors = append(res.Errors, ImportRowError{p.rowNo, "manager_code", "Atasan '" + p.mgrCode + "' tidak ditemukan"})
				bad = true
			}
		}
		if !bad {
			valid = append(valid, p)
		}
	}
	// Deteksi siklus atasan antar baris di dalam file yang sama (mis. A -> B -> A).
	mgrMap := map[uuid.UUID]uuid.UUID{}
	for _, p := range valid {
		if p.in.ManagerID != nil {
			mgrMap[p.empID] = *p.in.ManagerID
		}
	}
	acyclic := valid[:0]
	for _, p := range valid {
		if hasCycleInMap(p.empID, mgrMap) {
			res.Errors = append(res.Errors, ImportRowError{p.rowNo, "manager_code", "Relasi atasan membentuk siklus hierarki"})
			continue
		}
		acyclic = append(acyclic, p)
	}
	valid = acyclic
	res.ValidRows = len(valid)

	if len(res.Errors) > 0 {
		if dryRun {
			return res, nil
		}
		details := make([]httpx.Detail, 0, 100)
		for i, e := range res.Errors {
			if i == 100 {
				break
			}
			details = append(details, httpx.Detail{Field: fmt.Sprintf("baris %d · %s", e.Row, e.Field), Issue: e.Issue})
		}
		return nil, httpx.NewError(http.StatusUnprocessableEntity, "IMPORT_VALIDATION_FAILED",
			fmt.Sprintf("%d kesalahan ditemukan. Tidak ada data yang disimpan; perbaiki file lalu coba lagi.", len(res.Errors)), details...)
	}
	if dryRun || len(valid) == 0 {
		return res, nil
	}

	// Commit atomik dalam 1 batch (pgx.Batch): nol N+1 query untuk ratusan karyawan.
	defaultRoleID, ok := refs.Roles["EMPLOYEE"]
	if !ok {
		return nil, fmt.Errorf("role default EMPLOYEE tidak ditemukan")
	}
	err = s.repo.WithTx(ctx, func(tx domain.Repository) error {
		needCodes := 0
		for _, p := range valid {
			if p.in.EmployeeCode == "" {
				needCodes++
			}
		}
		autoCodes, err := tx.NextEmployeeCodes(ctx, needCodes)
		if err != nil {
			return err
		}
		autoIdx := 0
		batchRows := make([]domain.BulkImportRow, 0, len(valid))
		for _, p := range valid {
			code := p.in.EmployeeCode
			if code == "" {
				code = autoCodes[autoIdx]
				autoIdx++
			}
			roleID := defaultRoleID
			if p.in.RoleID != nil {
				roleID = *p.in.RoleID
			}
			enc, err := s.encrypt(p.empID, "national_id", p.in.NationalID)
			if err != nil {
				return fmt.Errorf("baris %d: %w", p.rowNo, err)
			}
			var hash *string
			if p.in.NationalID != "" {
				h := s.cipher.BlindIndex(p.in.NationalID)
				hash = &h
			}
			emID, _ := uuid.NewV7()
			batchRows = append(batchRows, domain.BulkImportRow{
				UserID:   p.userID,
				RoleID:   roleID,
				Email:    p.in.Email,
				FullName: p.in.FullName,
				Employee: domain.NewEmployee{
					ID: p.empID, UserID: p.userID, Code: code, FullName: p.in.FullName,
					NationalIDEnc: enc, NationalIDHash: hash, PersonalEmail: strPtr(p.in.PersonalEmail),
					Phone: p.in.PhoneNumber, BirthDate: p.in.BirthDateT, Gender: strPtr(p.in.Gender),
					Marital: strPtr(p.in.MaritalStatus), Address: p.in.Address,
					EmergencyName: p.in.EmergencyContactName, EmergencyPhone: p.in.EmergencyContactPhone,
					JoinDate: p.in.JoinDateT, Status: p.in.EmploymentStatus,
				},
				Employment: domain.NewEmployment{
					ID: emID, EmployeeID: p.empID, DepartmentID: p.in.DepartmentID, PositionID: p.in.PositionID,
					OfficeLocationID: p.in.OfficeLocationID, ManagerID: p.in.ManagerID, Type: p.in.EmploymentType,
					Start: p.in.JoinDateT, End: p.in.EffectiveEndDateT, Current: true, Reason: "ONBOARDING",
				},
			})
		}
		if err := tx.BulkInsertImport(ctx, batchRows); err != nil {
			return err
		}
		return tx.LogAudit(ctx, audit.Entry{ActorUserID: &actor.UserID, Action: "EMPLOYEE_IMPORTED", EntityType: "EMPLOYEE",
			Severity: audit.SeverityHigh, NewValues: map[string]any{"rows_created": len(valid)}})
	})
	if err != nil {
		return nil, translate(err)
	}
	res.Created, res.Committed, res.ActivationEmailsQueued = len(valid), true, len(valid)

	type target struct {
		id          uuid.UUID
		email, name string
	}
	targets := make([]target, len(valid))
	for i, p := range valid {
		targets[i] = target{p.userID, p.in.Email, p.in.FullName}
	}
	// Email aktivasi dikirim di latar belakang (terlacak WaitGroup agar graceful shutdown tidak memotong kiriman).
	bg, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Minute)
	s.bgWG.Add(1)
	go func() {
		defer s.bgWG.Done()
		defer cancel()
		failed := 0
		for _, t := range targets {
			if !s.sendActivation(bg, t.id, t.email, t.name) {
				failed++
			}
		}
		slog.Info("email aktivasi import selesai", "total", len(targets), "gagal", failed)
	}()
	return res, nil
}

func hasCycleInMap(start uuid.UUID, mgrMap map[uuid.UUID]uuid.UUID) bool {
	seen := map[uuid.UUID]bool{start: true}
	cur, ok := mgrMap[start]
	for ok {
		if seen[cur] {
			return true
		}
		seen[cur] = true
		cur, ok = mgrMap[cur]
	}
	return false
}
