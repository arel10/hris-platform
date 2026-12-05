package domain

import (
	"context"
	"time"

	"github.com/google/uuid"

	"hris/internal/audit"
	"hris/internal/httpx"
	"hris/internal/rbac"
)

// NewEmployee / NewEmployment: parameter insert (nilai sensitif sudah terenkripsi oleh service).
type NewEmployee struct {
	ID, UserID      uuid.UUID
	Code, FullName  string
	NationalIDEnc   []byte
	NationalIDHash  *string
	PersonalEmail   *string
	Phone           string
	BirthDate       *time.Time
	Gender, Marital *string
	Address         string
	EmergencyName   string
	EmergencyPhone  string
	JoinDate        time.Time
	Status          string
}

type NewEmployment struct {
	ID, EmployeeID           uuid.UUID
	DepartmentID, PositionID uuid.UUID
	OfficeLocationID         uuid.UUID
	ManagerID                *uuid.UUID
	Type                     string
	Start                    time.Time
	End                      *time.Time
	Current                  bool
	Reason                   string
}

type StoredBankTax struct {
	BankName, BankCode, AccountHolder string
	AccountEnc                        []byte
	Last4                             string
	HasBank                           bool
	NPWPEnc, BPJSKesEnc, BPJSKetEnc   []byte
	PTKPStatus, TaxMethod             string
	UpdatedAt                         *string
}

type NewDocument struct {
	ID, EmployeeID uuid.UUID
	Type, FileName string
	Key, Mime      string
	Size           int64
	ExpiresAt      *time.Time
	UploadedBy     uuid.UUID
}

// Refs: kamus kode -> id untuk validasi import tanpa N+1 query.
type Refs struct {
	Departments map[string]uuid.UUID
	Positions   map[string]uuid.UUID
	Offices     map[string]uuid.UUID
	Employees   map[string]uuid.UUID // employee_code -> id
	Roles       map[string]uuid.UUID
}

// ActiveRefStatus memverifikasi bahwa referensi organisasi aktif & atasan masih berstatus aktif.
type ActiveRefStatus struct {
	DeptOK    bool
	PosOK     bool
	OfficeOK  bool
	ManagerOK bool
}

// BulkImportRow: satu baris siap batch-insert (user + employee + initial employment) saat import Excel.
type BulkImportRow struct {
	UserID, RoleID  uuid.UUID
	Email, FullName string
	Employee        NewEmployee
	Employment      NewEmployment
}

// Existing: nilai yang sudah ada di DB untuk deteksi duplikat pada dry-run.
type Existing struct {
	Emails map[string]bool
	Codes  map[string]bool
	NIKs   map[string]bool // blind index
}

type Repository interface {
	WithTx(ctx context.Context, fn func(tx Repository) error) error
	LogAudit(ctx context.Context, e audit.Entry) error

	// Pembuatan
	NextEmployeeCode(ctx context.Context) (string, error)
	NextEmployeeCodes(ctx context.Context, count int) ([]string, error)
	RoleIDByCode(ctx context.Context, code string) (uuid.UUID, error)
	CheckActiveRefs(ctx context.Context, deptID, posID, officeID uuid.UUID, managerID *uuid.UUID) (ActiveRefStatus, error)
	InsertUser(ctx context.Context, id, roleID uuid.UUID, email, fullName string) error
	InsertEmployee(ctx context.Context, e NewEmployee) error
	InsertEmployment(ctx context.Context, e NewEmployment) error
	BulkInsertImport(ctx context.Context, rows []BulkImportRow) error

	// Baca (selalu terfilter scope)
	List(ctx context.Context, scope rbac.ResolvedScope, f Filter, p httpx.PageRequest) (PageResult[ListItem], error)
	ListAll(ctx context.Context, scope rbac.ResolvedScope, f Filter, limit int) ([]ListItem, error)
	Get(ctx context.Context, scope rbac.ResolvedScope, id uuid.UUID) (*Detail, error)
	ExistsScoped(ctx context.Context, scope rbac.ResolvedScope, id uuid.UUID) (bool, error)
	EmployeeIDByUser(ctx context.Context, userID uuid.UUID) (uuid.UUID, error)
	ListEmployments(ctx context.Context, employeeID uuid.UUID) ([]Employment, error)
	CurrentEmployment(ctx context.Context, employeeID uuid.UUID) (*Employment, error)

	// Perubahan
	LockEmployeeForUpdate(ctx context.Context, id uuid.UUID) (userID uuid.UUID, roleCode, disabledReason string, err error)
	UpdateColumns(ctx context.Context, id uuid.UUID, cols map[string]any) error
	UpdateNationalID(ctx context.Context, id uuid.UUID, enc []byte, hash *string) error
	CloseCurrentEmployment(ctx context.Context, employeeID uuid.UUID, end time.Time) error
	ManagerWouldCycle(ctx context.Context, employeeID, managerID uuid.UUID) (bool, error)
	SetStatus(ctx context.Context, id uuid.UUID, status string, resign *time.Time) (userID uuid.UUID, err error)
	SetUserAccess(ctx context.Context, userID uuid.UUID, disable bool) error
	RevokeUserTokens(ctx context.Context, userID uuid.UUID) error

	// Rekening & pajak
	GetBankTax(ctx context.Context, employeeID uuid.UUID) (*StoredBankTax, error)
	UpsertBank(ctx context.Context, employeeID uuid.UUID, bankName, bankCode, holder string, enc []byte, last4 string) error
	UpsertTax(ctx context.Context, employeeID uuid.UUID, npwp []byte, ptkp, method string, bpjsKes, bpjsKet []byte) error

	// Dokumen
	InsertDocument(ctx context.Context, d NewDocument) error
	ListDocuments(ctx context.Context, employeeID uuid.UUID) ([]Document, error)
	GetDocument(ctx context.Context, employeeID, docID uuid.UUID) (*Document, error)
	SoftDeleteDocument(ctx context.Context, employeeID, docID uuid.UUID) error

	// Import
	LoadRefs(ctx context.Context, managerCodes []string) (*Refs, error)
	FindExisting(ctx context.Context, emails, codes, nikHashes []string) (*Existing, error)
}

// ActivationSender: pengiriman tautan aktivasi (auth.Service).
type ActivationSender interface {
	NewActivationLink(ctx context.Context, userID uuid.UUID) (string, error)
	SendActivationEmail(email, name, link string) error
}
