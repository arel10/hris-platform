package service

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/xuri/excelize/v2"

	"hris/internal/audit"
	"hris/internal/employee/domain"
	"hris/internal/httpx"
	"hris/internal/rbac"
	"hris/internal/security"
)

type fakeRepo struct {
	mu           sync.Mutex
	employees    map[uuid.UUID]*domain.Detail
	employments  map[uuid.UUID][]domain.Employment
	bankTax      map[uuid.UUID]*domain.StoredBankTax
	docs         map[uuid.UUID][]domain.Document
	audits       []audit.Entry
	disabled     []uuid.UUID
	revoked      []uuid.UUID
	refs         *domain.Refs
	existing     *domain.Existing
	lastFilter   domain.Filter
	listItems    []domain.ListItem
	seq          int
	cycle        bool
	roleEmpID    uuid.UUID
	refStatus    *domain.ActiveRefStatus
	errInsertDoc error
	bulkCalls    int
}

func newFakeRepo() *fakeRepo {
	empRole := uuid.New()
	return &fakeRepo{
		employees:   map[uuid.UUID]*domain.Detail{},
		employments: map[uuid.UUID][]domain.Employment{},
		bankTax:     map[uuid.UUID]*domain.StoredBankTax{},
		docs:        map[uuid.UUID][]domain.Document{},
		refs: &domain.Refs{
			Departments: map[string]uuid.UUID{},
			Positions:   map[string]uuid.UUID{},
			Offices:     map[string]uuid.UUID{},
			Employees:   map[string]uuid.UUID{},
			Roles:       map[string]uuid.UUID{"EMPLOYEE": empRole},
		},
		existing: &domain.Existing{
			Emails: map[string]bool{},
			Codes:  map[string]bool{},
			NIKs:   map[string]bool{},
		},
		roleEmpID: empRole,
	}
}

func (f *fakeRepo) WithTx(_ context.Context, fn func(domain.Repository) error) error { return fn(f) }
func (f *fakeRepo) LogAudit(_ context.Context, e audit.Entry) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.audits = append(f.audits, e)
	return nil
}
func (f *fakeRepo) NextEmployeeCode(context.Context) (string, error) {
	f.seq++
	return "EMP00001", nil
}
func (f *fakeRepo) NextEmployeeCodes(_ context.Context, count int) ([]string, error) {
	out := make([]string, count)
	for i := range count {
		f.seq++
		out[i] = "EMP0000" + string(rune('0'+f.seq%10))
	}
	return out, nil
}
func (f *fakeRepo) CheckActiveRefs(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, *uuid.UUID) (domain.ActiveRefStatus, error) {
	if f.refStatus != nil {
		return *f.refStatus, nil
	}
	return domain.ActiveRefStatus{DeptOK: true, PosOK: true, OfficeOK: true, ManagerOK: true}, nil
}
func (f *fakeRepo) BulkInsertImport(ctx context.Context, rows []domain.BulkImportRow) error {
	f.bulkCalls++
	for _, r := range rows {
		_ = f.InsertEmployee(ctx, r.Employee)
		_ = f.InsertEmployment(ctx, r.Employment)
	}
	return nil
}
func (f *fakeRepo) RoleIDByCode(context.Context, string) (uuid.UUID, error) { return f.roleEmpID, nil }
func (f *fakeRepo) InsertUser(context.Context, uuid.UUID, uuid.UUID, string, string) error {
	return nil
}
func (f *fakeRepo) InsertEmployee(_ context.Context, e domain.NewEmployee) error {
	f.employees[e.ID] = &domain.Detail{
		ID: e.ID, UserID: e.UserID, EmployeeCode: e.Code, FullName: e.FullName,
		PhoneNumber: e.Phone, Address: e.Address, JoinDate: e.JoinDate.Format(domain.DateLayout),
		EmploymentStatus: e.Status, NationalIDEnc: e.NationalIDEnc, UserStatus: "PENDING_ACTIVATION",
	}
	return nil
}
func (f *fakeRepo) InsertEmployment(_ context.Context, e domain.NewEmployment) error {
	var end *string
	if e.End != nil {
		s := e.End.Format(domain.DateLayout)
		end = &s
	}
	emp := domain.Employment{
		ID: e.ID, DepartmentID: e.DepartmentID, PositionID: e.PositionID, OfficeLocationID: e.OfficeLocationID,
		ManagerID: e.ManagerID, EmploymentType: e.Type, EffectiveStartDate: e.Start.Format(domain.DateLayout),
		EffectiveEndDate: end, IsCurrent: e.Current, ChangeReason: e.Reason,
	}
	f.employments[e.EmployeeID] = append([]domain.Employment{emp}, f.employments[e.EmployeeID]...)
	return nil
}
func (f *fakeRepo) List(_ context.Context, _ rbac.ResolvedScope, flt domain.Filter, _ httpx.PageRequest) (domain.PageResult[domain.ListItem], error) {
	f.lastFilter = flt
	items := make([]domain.ListItem, len(f.listItems))
	copy(items, f.listItems)
	return domain.PageResult[domain.ListItem]{Items: items, Total: len(items)}, nil
}
func (f *fakeRepo) ListAll(_ context.Context, _ rbac.ResolvedScope, flt domain.Filter, _ int) ([]domain.ListItem, error) {
	f.lastFilter = flt
	items := make([]domain.ListItem, len(f.listItems))
	copy(items, f.listItems)
	return items, nil
}
func (f *fakeRepo) Get(_ context.Context, _ rbac.ResolvedScope, id uuid.UUID) (*domain.Detail, error) {
	d, ok := f.employees[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *d
	if emps := f.employments[id]; len(emps) > 0 {
		e := emps[0]
		cp.Employment = &e
	}
	return &cp, nil
}
func (f *fakeRepo) ExistsScoped(_ context.Context, _ rbac.ResolvedScope, id uuid.UUID) (bool, error) {
	_, ok := f.employees[id]
	return ok, nil
}
func (f *fakeRepo) LockEmployeeForUpdate(_ context.Context, id uuid.UUID) (uuid.UUID, string, string, error) {
	d, ok := f.employees[id]
	if !ok {
		return uuid.Nil, "", "", domain.ErrNotFound
	}
	return d.UserID, "EMPLOYEE", "", nil
}
func (f *fakeRepo) EmployeeIDByUser(_ context.Context, userID uuid.UUID) (uuid.UUID, error) {
	for id, d := range f.employees {
		if d.UserID == userID {
			return id, nil
		}
	}
	return uuid.Nil, domain.ErrNotFound
}
func (f *fakeRepo) ListEmployments(_ context.Context, employeeID uuid.UUID) ([]domain.Employment, error) {
	return f.employments[employeeID], nil
}
func (f *fakeRepo) CurrentEmployment(_ context.Context, employeeID uuid.UUID) (*domain.Employment, error) {
	for _, e := range f.employments[employeeID] {
		if e.IsCurrent {
			cp := e
			return &cp, nil
		}
	}
	return nil, domain.ErrNotFound
}
func (f *fakeRepo) UpdateColumns(_ context.Context, id uuid.UUID, cols map[string]any) error {
	d, ok := f.employees[id]
	if !ok {
		return domain.ErrNotFound
	}
	if v, ok := cols["phone_number"].(string); ok {
		d.PhoneNumber = v
	}
	if v, ok := cols["full_name"].(string); ok {
		d.FullName = v
	}
	return nil
}
func (f *fakeRepo) UpdateNationalID(_ context.Context, id uuid.UUID, enc []byte, _ *string) error {
	f.employees[id].NationalIDEnc = enc
	return nil
}
func (f *fakeRepo) CloseCurrentEmployment(_ context.Context, employeeID uuid.UUID, end time.Time) error {
	s := end.Format(domain.DateLayout)
	for i := range f.employments[employeeID] {
		if f.employments[employeeID][i].IsCurrent {
			f.employments[employeeID][i].IsCurrent = false
			f.employments[employeeID][i].EffectiveEndDate = &s
		}
	}
	return nil
}
func (f *fakeRepo) ManagerWouldCycle(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	return f.cycle, nil
}
func (f *fakeRepo) SetStatus(_ context.Context, id uuid.UUID, status string, _ *time.Time) (uuid.UUID, error) {
	d, ok := f.employees[id]
	if !ok {
		return uuid.Nil, domain.ErrNotFound
	}
	d.EmploymentStatus = status
	return d.UserID, nil
}
func (f *fakeRepo) SetUserAccess(_ context.Context, userID uuid.UUID, disable bool) error {
	if disable {
		f.disabled = append(f.disabled, userID)
	}
	return nil
}
func (f *fakeRepo) RevokeUserTokens(_ context.Context, userID uuid.UUID) error {
	f.revoked = append(f.revoked, userID)
	return nil
}
func (f *fakeRepo) GetBankTax(_ context.Context, employeeID uuid.UUID) (*domain.StoredBankTax, error) {
	if bt, ok := f.bankTax[employeeID]; ok {
		return bt, nil
	}
	return &domain.StoredBankTax{PTKPStatus: "TK/0", TaxMethod: "GROSS"}, nil
}
func (f *fakeRepo) UpsertBank(_ context.Context, employeeID uuid.UUID, bankName, bankCode, holder string, enc []byte, last4 string) error {
	bt := f.bankTax[employeeID]
	if bt == nil {
		bt = &domain.StoredBankTax{}
		f.bankTax[employeeID] = bt
	}
	bt.BankName, bt.BankCode, bt.AccountHolder, bt.AccountEnc, bt.Last4, bt.HasBank = bankName, bankCode, holder, enc, last4, true
	return nil
}
func (f *fakeRepo) UpsertTax(_ context.Context, employeeID uuid.UUID, npwp []byte, ptkp, method string, bpjsKes, bpjsKet []byte) error {
	bt := f.bankTax[employeeID]
	if bt == nil {
		bt = &domain.StoredBankTax{}
		f.bankTax[employeeID] = bt
	}
	bt.NPWPEnc, bt.PTKPStatus, bt.TaxMethod, bt.BPJSKesEnc, bt.BPJSKetEnc = npwp, ptkp, method, bpjsKes, bpjsKet
	return nil
}
func (f *fakeRepo) InsertDocument(_ context.Context, d domain.NewDocument) error {
	if f.errInsertDoc != nil {
		return f.errInsertDoc
	}
	f.docs[d.EmployeeID] = append(f.docs[d.EmployeeID], domain.Document{
		ID: d.ID, EmployeeID: d.EmployeeID, DocumentType: d.Type, FileName: d.FileName,
		MimeType: d.Mime, FileSizeBytes: d.Size, StorageKey: d.Key, CreatedAt: time.Now(),
	})
	return nil
}
func (f *fakeRepo) ListDocuments(_ context.Context, employeeID uuid.UUID) ([]domain.Document, error) {
	return f.docs[employeeID], nil
}
func (f *fakeRepo) GetDocument(_ context.Context, employeeID, docID uuid.UUID) (*domain.Document, error) {
	for _, d := range f.docs[employeeID] {
		if d.ID == docID {
			cp := d
			return &cp, nil
		}
	}
	return nil, domain.ErrNotFound
}
func (f *fakeRepo) SoftDeleteDocument(_ context.Context, employeeID, docID uuid.UUID) error {
	docs := f.docs[employeeID]
	for i, d := range docs {
		if d.ID == docID {
			f.docs[employeeID] = append(docs[:i], docs[i+1:]...)
			return nil
		}
	}
	return domain.ErrNotFound
}
func (f *fakeRepo) LoadRefs(context.Context, []string) (*domain.Refs, error) { return f.refs, nil }
func (f *fakeRepo) FindExisting(context.Context, []string, []string, []string) (*domain.Existing, error) {
	return f.existing, nil
}

type fakeStore struct {
	mu      sync.Mutex
	objects map[string][]byte
}

func (s *fakeStore) Put(_ context.Context, key string, data []byte, _ string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.objects == nil {
		s.objects = map[string][]byte{}
	}
	s.objects[key] = append([]byte(nil), data...)
	return nil
}
func (s *fakeStore) PresignGet(_ context.Context, key, _ string, _ time.Duration) (string, error) {
	return "https://storage.test/presigned/" + key, nil
}
func (s *fakeStore) Delete(_ context.Context, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.objects, key)
	return nil
}

type fakeActivation struct {
	mu   sync.Mutex
	sent []string
}

func (a *fakeActivation) NewActivationLink(_ context.Context, id uuid.UUID) (string, error) {
	return "http://app.test/activate?token=" + id.String(), nil
}
func (a *fakeActivation) SendActivationEmail(email, _, _ string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.sent = append(a.sent, email)
	return nil
}

func newTestSvc(t *testing.T) (*Service, *fakeRepo, *fakeStore, *fakeActivation) {
	t.Helper()
	cipher, err := security.NewCipher(map[byte][]byte{1: bytes.Repeat([]byte{9}, 32)}, 1)
	if err != nil {
		t.Fatal(err)
	}
	repo := newFakeRepo()
	st := &fakeStore{}
	act := &fakeActivation{}
	return New(repo, cipher, st, act), repo, st, act
}

func expectAPIStatus(t *testing.T, err error, status int, code string) {
	t.Helper()
	var ae *httpx.APIError
	if !errors.As(err, &ae) {
		t.Fatalf("diharapkan APIError (%d/%s), dapat: %v", status, code, err)
	}
	if ae.Status != status || ae.Code != code {
		t.Fatalf("dapat %d/%s, diharapkan %d/%s", ae.Status, ae.Code, status, code)
	}
}

func TestCreateUpdateScopeAndStatus(t *testing.T) {
	ctx := context.Background()
	svc, repo, _, act := newTestSvc(t)
	hr := Actor{UserID: uuid.New(), CanAssignRole: false}
	deptID, posID, offID := uuid.New(), uuid.New(), uuid.New()
	roleID := uuid.New()

	// HR tidak boleh assign role eksplisit (anti eskalasi hak).
	_, err := svc.Create(ctx, hr, domain.CreateInput{
		Email: "budi@example.com", FullName: "Budi Santoso", JoinDate: "2026-01-10",
		EmploymentType: "PERMANENT", DepartmentID: deptID, PositionID: posID, OfficeLocationID: offID, RoleID: &roleID,
	})
	expectAPIStatus(t, err, http.StatusForbidden, "ROLE_ASSIGN_FORBIDDEN")

	// PKWT wajib menyertakan effective_end_date saat create.
	_, err = svc.Create(ctx, hr, domain.CreateInput{
		Email: "pkwt@example.com", FullName: "PKWT Tanpa End", JoinDate: "2026-01-10",
		EmploymentType: "PKWT", DepartmentID: deptID, PositionID: posID, OfficeLocationID: offID,
	})
	expectAPIStatus(t, err, http.StatusBadRequest, "VALIDATION_ERROR")

	// Referensi master nonaktif ditolak.
	repo.refStatus = &domain.ActiveRefStatus{DeptOK: false, PosOK: true, OfficeOK: true, ManagerOK: true}
	_, err = svc.Create(ctx, hr, domain.CreateInput{
		Email: "inactive@example.com", FullName: "Dept Nonaktif", JoinDate: "2026-01-10",
		EmploymentType: "PERMANENT", DepartmentID: deptID, PositionID: posID, OfficeLocationID: offID,
	})
	expectAPIStatus(t, err, http.StatusBadRequest, "VALIDATION_ERROR")
	repo.refStatus = nil

	res, err := svc.Create(ctx, hr, domain.CreateInput{
		Email: "budi@example.com", FullName: "Budi Santoso", NationalID: "3171012345678901",
		PhoneNumber: "081234567890", JoinDate: "2026-01-10", EmploymentType: "PERMANENT",
		DepartmentID: deptID, PositionID: posID, OfficeLocationID: offID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !res.ActivationEmailSent || len(act.sent) != 1 {
		t.Fatal("email aktivasi harus dikirim")
	}
	// Resend aktivasi oleh HR berhasil untuk status PENDING_ACTIVATION.
	sent, err := svc.ResendActivation(ctx, hr.UserID, allScope, res.Employee.ID)
	if err != nil || !sent || len(act.sent) != 2 {
		t.Fatalf("resend aktivasi gagal: sent=%v err=%v", sent, err)
	}
	if res.Employee.NationalIDMasked == nil || *res.Employee.NationalIDMasked != "************8901" {
		t.Fatalf("masking NIK salah: %v", res.Employee.NationalIDMasked)
	}

	// Scope LIMITED harus menyembunyikan data pribadi & NationalIDMasked di Get dan tidak boleh memakai blind index NIK di List.
	lim, err := svc.Get(ctx, rbac.ResolvedScope{Type: rbac.ScopeLimited}, res.Employee.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !lim.Limited || lim.PhoneNumber != "" || lim.NationalIDMasked != nil {
		t.Fatalf("data LIMITED tidak diredaksi lengkap: %+v", lim)
	}

	repo.listItems = []domain.ListItem{{ID: res.Employee.ID, EmployeeCode: "EMP00001", FullName: "=CMD()", PhoneNumber: "081234567890"}}
	page, err := svc.List(ctx, rbac.ResolvedScope{Type: rbac.ScopeLimited}, domain.Filter{Search: "3171012345678901"}, httpx.PageRequest{Page: 1, PerPage: 20})
	if err != nil {
		t.Fatal(err)
	}
	if repo.lastFilter.NationalIDHash != "" {
		t.Fatal("scope LIMITED tidak boleh mendapat oracle pencarian blind index NIK")
	}
	if page.Items[0].PhoneNumber != "" {
		t.Fatal("PhoneNumber harus kosong pada List scope LIMITED")
	}

	// Scope ALL tetap memakai blind index untuk pencarian NIK 16 digit.
	if _, err := svc.List(ctx, allScope, domain.Filter{Search: "3171012345678901"}, httpx.PageRequest{Page: 1, PerPage: 20}); err != nil {
		t.Fatal(err)
	}
	if repo.lastFilter.NationalIDHash == "" || repo.lastFilter.Search != "" {
		t.Fatal("pencarian 16 digit pada scope ALL harus memakai blind index")
	}

	// Scope SELF hanya boleh mengubah field kontak.
	newName := "Budi Diubah"
	newPhone := "081111111111"
	_, err = svc.Update(ctx, res.Employee.UserID, rbac.ResolvedScope{Type: rbac.ScopeSelf, EmployeeID: &res.Employee.ID},
		res.Employee.ID, domain.UpdateInput{FullName: &newName})
	expectAPIStatus(t, err, http.StatusForbidden, "FIELD_FORBIDDEN")

	upd, err := svc.Update(ctx, res.Employee.UserID, rbac.ResolvedScope{Type: rbac.ScopeSelf, EmployeeID: &res.Employee.ID},
		res.Employee.ID, domain.UpdateInput{PhoneNumber: &newPhone})
	if err != nil || upd.PhoneNumber != newPhone {
		t.Fatalf("update SELF gagal: %v %+v", err, upd)
	}

	// Self-offboarding dilarang; offboarding oleh HR menonaktifkan akun & mencabut token.
	_, err = svc.ChangeStatus(ctx, Actor{UserID: res.Employee.UserID}, allScope, res.Employee.ID, domain.StatusInput{Status: domain.StatusResigned, Reason: "Mengundurkan diri"})
	expectAPIStatus(t, err, http.StatusForbidden, "SELF_MODIFY_FORBIDDEN")

	_, err = svc.ChangeStatus(ctx, hr, allScope, res.Employee.ID, domain.StatusInput{Status: domain.StatusResigned, Reason: "Mengundurkan diri"})
	if err != nil {
		t.Fatal(err)
	}
	if len(repo.disabled) != 1 || len(repo.revoked) != 1 {
		t.Fatal("offboarding harus menonaktifkan user & mencabut refresh token")
	}
}

func TestBankTaxDocumentsAndExport(t *testing.T) {
	ctx := context.Background()
	svc, repo, st, _ := newTestSvc(t)
	actor := uuid.New()
	empID := uuid.New()
	repo.employees[empID] = &domain.Detail{ID: empID, UserID: uuid.New(), EmployeeCode: "EMP00010", FullName: "Sari"}

	// Scope non-ALL tidak boleh ubah bank/tax.
	_, err := svc.PutBankTax(ctx, actor, rbac.ResolvedScope{Type: rbac.ScopeSelf, EmployeeID: &empID}, empID, domain.BankTaxInput{
		BankName: "BCA", AccountNumber: "1234567890", AccountHolderName: "Sari",
	})
	expectAPIStatus(t, err, http.StatusForbidden, "FORBIDDEN")

	bt, err := svc.PutBankTax(ctx, actor, allScope, empID, domain.BankTaxInput{
		BankName: "BCA", BankCode: "014", AccountNumber: "1234567890", AccountHolderName: "Sari",
		NPWP: "12.345.678.9-012.345", PTKPStatus: "K/1", TaxMethod: "GROSS_UP",
		BPJSKesehatanNo: "0001234567890", BPJSKetenagakerjaanNo: "11001234567",
	})
	if err != nil {
		t.Fatal(err)
	}
	if bt.AccountNumber != "1234567890" || bt.AccountNumberLast4 != "7890" || bt.NPWP != "123456789012345" {
		t.Fatalf("bank/tax tidak sesuai: %+v", bt)
	}
	if bytes.Contains(repo.bankTax[empID].AccountEnc, []byte("1234567890")) {
		t.Fatal("nomor rekening tidak terenkripsi")
	}
	// PutBankTax hanya boleh mencatat 1 audit UPDATED (tidak double-log READ).
	if len(repo.audits) != 1 || repo.audits[0].Action != "EMPLOYEE_PAYROLL_INFO_UPDATED" {
		t.Fatalf("PutBankTax seharusnya mencatat tepat 1 audit UPDATED, dapat: %+v", repo.audits)
	}

	// Upload dokumen: tolak konten spoofed, bersihkan orphan saat DB gagal, terima PDF asli, lalu soft-delete.
	_, err = svc.UploadDocument(ctx, actor, allScope, empID, UploadInput{
		Type: "KTP", FileName: "ktp.pdf", Data: []byte("bukan pdf sungguhan"),
	})
	expectAPIStatus(t, err, http.StatusBadRequest, "VALIDATION_ERROR")

	repo.errInsertDoc = errors.New("db error")
	if _, err := svc.UploadDocument(ctx, actor, allScope, empID, UploadInput{
		Type: "KTP", FileName: "orphan.pdf", Data: []byte("%PDF-1.4 sample"),
	}); err == nil {
		t.Fatal("seharusnya gagal saat DB insert error")
	}
	if len(st.objects) != 0 {
		t.Fatalf("object orphan seharusnya sudah dihapus dari storage, tersisa: %d", len(st.objects))
	}
	repo.errInsertDoc = nil

	doc, err := svc.UploadDocument(ctx, actor, allScope, empID, UploadInput{
		Type: "KTP", FileName: "../../ktp saya.pdf", ExpiresAt: "2030-01-01", Data: []byte("%PDF-1.4 sample"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if doc.FileName != "ktp saya.pdf" || len(st.objects) != 1 {
		t.Fatalf("dokumen tidak sesuai: %+v", doc)
	}
	u, err := svc.DownloadURL(ctx, actor, allScope, empID, doc.ID)
	if err != nil || !strings.HasPrefix(u, "https://storage.test/presigned/") {
		t.Fatalf("presigned URL salah: %s %v", u, err)
	}
	if err := svc.DeleteDocument(ctx, actor, allScope, empID, doc.ID); err != nil {
		t.Fatalf("soft-delete dokumen gagal: %v", err)
	}
	if docs, _ := svc.ListDocuments(ctx, allScope, empID); len(docs) != 0 {
		t.Fatalf("dokumen seharusnya hilang pasca soft-delete, tersisa %d", len(docs))
	}

	// Export XLSX + PDF + proteksi formula injection.
	repo.listItems = []domain.ListItem{{ID: empID, EmployeeCode: "EMP00010", FullName: "=HYPERLINK(1)", Email: "sari@example.com", PhoneNumber: "08123", EmploymentStatus: "ACTIVE", JoinDate: "2026-01-01"}}
	xlsxFile, err := svc.Export(ctx, actor, rbac.ResolvedScope{Type: rbac.ScopeLimited}, domain.Filter{}, "xlsx")
	if err != nil || len(xlsxFile.Data) == 0 {
		t.Fatalf("export xlsx gagal: %v", err)
	}
	wb, err := excelize.OpenReader(bytes.NewReader(xlsxFile.Data))
	if err != nil {
		t.Fatal(err)
	}
	rows, _ := wb.GetRows("Sheet1")
	if rows[1][1] != "'=HYPERLINK(1)" {
		t.Fatalf("formula injection tidak disanitasi: %q", rows[1][1])
	}
	for _, h := range rows[0] {
		if h == "Email" || h == "Telepon" {
			t.Fatalf("scope LIMITED tidak boleh mengekspor kolom %s", h)
		}
	}

	pdfFile, err := svc.Export(ctx, actor, allScope, domain.Filter{}, "pdf")
	if err != nil || !bytes.HasPrefix(pdfFile.Data, []byte("%PDF-")) {
		t.Fatalf("export pdf tidak valid: %v", err)
	}
}

func TestImportDryRunCycleAndCommit(t *testing.T) {
	ctx := context.Background()
	svc, repo, _, act := newTestSvc(t)
	deptID, posID, offID := uuid.New(), uuid.New(), uuid.New()
	repo.refs.Departments["ENG"] = deptID
	repo.refs.Positions["SWE"] = posID
	repo.refs.Offices["HQ"] = offID

	tpl, err := svc.ImportTemplate()
	if err != nil || len(tpl) == 0 {
		t.Fatalf("template gagal: %v", err)
	}

	buildSheet := func(dataRows [][]string) *bytes.Buffer {
		f := excelize.NewFile()
		defer f.Close()
		for i, h := range ImportColumns {
			cell, _ := excelize.CoordinatesToCellName(i+1, 1)
			_ = f.SetCellValue("Sheet1", cell, h)
		}
		for r, row := range dataRows {
			for c, v := range row {
				cell, _ := excelize.CoordinatesToCellName(c+1, r+2)
				_ = f.SetCellValue("Sheet1", cell, v)
			}
		}
		var buf bytes.Buffer
		_ = f.Write(&buf)
		return &buf
	}

	// Siklus atasan antar baris (A -> B -> A) tertangkap pada dry-run.
	cycleBuf := buildSheet([][]string{
		{"a@example.com", "Alice", "EMP-A", "", "", "", "", "", "", "", "", "", "2026-01-01", "ACTIVE", "PERMANENT", "", "ENG", "SWE", "HQ", "EMP-B", ""},
		{"b@example.com", "Bob", "EMP-B", "", "", "", "", "", "", "", "", "", "2026-01-01", "ACTIVE", "PERMANENT", "", "ENG", "SWE", "HQ", "EMP-A", ""},
	})
	dryRes, err := svc.Import(ctx, Actor{UserID: uuid.New()}, cycleBuf, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(dryRes.Errors) != 2 || dryRes.Committed {
		t.Fatalf("siklus harus menghasilkan 2 error baris: %+v", dryRes)
	}

	// Valid dengan forward-reference atasan (row 2 -> row 3), commit memakai 1 batch.
	okBuf := buildSheet([][]string{
		{"staff@example.com", "Staff Satu", "EMP-S1", "", "", "", "", "", "", "", "", "", "2026-01-05", "ACTIVE", "PKWT", "2027-01-04", "ENG", "SWE", "HQ", "EMP-M1", ""},
		{"mgr@example.com", "Manager Satu", "EMP-M1", "", "", "", "", "", "", "", "", "", "2025-01-05", "ACTIVE", "PERMANENT", "", "ENG", "SWE", "HQ", "", ""},
	})
	commitRes, err := svc.Import(ctx, Actor{UserID: uuid.New()}, okBuf, false)
	if err != nil {
		t.Fatal(err)
	}
	if !commitRes.Committed || commitRes.Created != 2 || commitRes.ActivationEmailsQueued != 2 || repo.bulkCalls != 1 {
		t.Fatalf("hasil commit batch salah: %+v bulkCalls=%d", commitRes, repo.bulkCalls)
	}
	svc.Close()
	act.mu.Lock()
	defer act.mu.Unlock()
	if len(act.sent) != 2 {
		t.Fatalf("email aktivasi terkirim = %d, diharapkan 2", len(act.sent))
	}
}
