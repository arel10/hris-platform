package domain

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"net/mail"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"hris/internal/httpx"
)

var (
	ErrNotFound = errors.New("record tidak ditemukan")
	// ErrReference: foreign key / check constraint gagal (mis. departemen tidak ada).
	ErrReference = errors.New("referensi tidak valid")
)

// DuplicateError menyebut kolom unik yang bentrok agar pesan error spesifik.
type DuplicateError struct{ Field string }

func (e *DuplicateError) Error() string { return "duplikasi pada " + e.Field }

const DateLayout = "2006-01-02"

const (
	StatusProbation  = "PROBATION"
	StatusActive     = "ACTIVE"
	StatusOnLeave    = "ON_LEAVE"
	StatusResigned   = "RESIGNED"
	StatusTerminated = "TERMINATED"
	StatusRetired    = "RETIRED"
)

var (
	allStatuses = map[string]bool{StatusProbation: true, StatusActive: true, StatusOnLeave: true,
		StatusResigned: true, StatusTerminated: true, StatusRetired: true}
	genders       = map[string]bool{"MALE": true, "FEMALE": true}
	maritals      = map[string]bool{"SINGLE": true, "MARRIED": true, "DIVORCED": true, "WIDOWED": true}
	employTypes   = map[string]bool{"PERMANENT": true, "PKWT": true}
	changeReasons = map[string]bool{"PROMOTION": true, "TRANSFER": true, "CONTRACT_RENEWAL": true}
	docTypes      = map[string]bool{"KTP": true, "NPWP": true, "CONTRACT": true, "DIPLOMA": true, "MEDICAL_CERT": true, "OTHER": true}
	taxMethods    = map[string]bool{"GROSS": true, "GROSS_UP": true, "NET": true}

	codeRe  = regexp.MustCompile(`^[A-Z0-9][A-Z0-9_-]{1,29}$`)
	nikRe   = regexp.MustCompile(`^\d{16}$`)
	npwpRe  = regexp.MustCompile(`^\d{15,16}$`)
	bpjsRe  = regexp.MustCompile(`^\d{8,20}$`)
	phoneRe = regexp.MustCompile(`^[0-9+\-\s()]{6,30}$`)
	ptkpRe  = regexp.MustCompile(`^(TK|K|HB)/[0-3]$`)
	digitRe = regexp.MustCompile(`^[0-9]{4,30}$`)
)

func validEmail(s string) bool {
	if s == "" || len(s) > 254 || strings.ContainsAny(s, " \t\r\n,;") {
		return false
	}
	addr, err := mail.ParseAddress(s)
	if err != nil || addr.Address != s {
		return false
	}
	_, dom, ok := strings.Cut(s, "@")
	return ok && strings.Contains(dom, ".") && !strings.HasPrefix(dom, ".") && !strings.HasSuffix(dom, ".") && !strings.Contains(dom, "..")
}

// IsTerminalStatus: status yang menonaktifkan akun login (offboarding).
func IsTerminalStatus(s string) bool {
	return s == StatusResigned || s == StatusTerminated || s == StatusRetired
}

// ---------- Views ----------

type Employment struct {
	ID                 uuid.UUID  `json:"id"`
	DepartmentID       uuid.UUID  `json:"department_id"`
	DepartmentName     string     `json:"department_name"`
	PositionID         uuid.UUID  `json:"position_id"`
	PositionTitle      string     `json:"position_title"`
	OfficeLocationID   uuid.UUID  `json:"office_location_id"`
	OfficeLocationName string     `json:"office_location_name"`
	ManagerID          *uuid.UUID `json:"manager_id"`
	ManagerName        *string    `json:"manager_name"`
	EmploymentType     string     `json:"employment_type"`
	EffectiveStartDate string     `json:"effective_start_date"`
	EffectiveEndDate   *string    `json:"effective_end_date"`
	IsCurrent          bool       `json:"is_current"`
	ChangeReason       string     `json:"change_reason"`
}

type Detail struct {
	ID                    uuid.UUID   `json:"id"`
	UserID                uuid.UUID   `json:"user_id"`
	EmployeeCode          string      `json:"employee_code"`
	FullName              string      `json:"full_name"`
	Email                 string      `json:"email"`
	UserStatus            string      `json:"user_status"`
	PersonalEmail         *string     `json:"personal_email"`
	PhoneNumber           string      `json:"phone_number"`
	BirthDate             *string     `json:"birth_date"`
	Gender                *string     `json:"gender"`
	MaritalStatus         *string     `json:"marital_status"`
	Address               string      `json:"address"`
	EmergencyContactName  string      `json:"emergency_contact_name"`
	EmergencyContactPhone string      `json:"emergency_contact_phone"`
	JoinDate              string      `json:"join_date"`
	ResignDate            *string     `json:"resign_date"`
	EmploymentStatus      string      `json:"employment_status"`
	NationalIDMasked      *string     `json:"national_id_masked"`
	Employment            *Employment `json:"employment"`
	// Limited true bila field pribadi disembunyikan karena scope LIMITED.
	Limited bool `json:"limited"`

	NationalIDEnc []byte `json:"-"`
}

// Redact menyembunyikan data pribadi non-esensial untuk scope LIMITED (mis. Finance).
func (d *Detail) Redact() {
	d.Limited = true
	d.PersonalEmail, d.BirthDate, d.Gender, d.MaritalStatus, d.NationalIDMasked = nil, nil, nil, nil, nil
	d.PhoneNumber, d.Address = "", ""
	d.EmergencyContactName, d.EmergencyContactPhone = "", ""
}

type ListItem struct {
	ID                 uuid.UUID  `json:"id"`
	EmployeeCode       string     `json:"employee_code"`
	FullName           string     `json:"full_name"`
	Email              string     `json:"email"`
	UserStatus         string     `json:"user_status"`
	EmploymentStatus   string     `json:"employment_status"`
	JoinDate           string     `json:"join_date"`
	DepartmentID       *uuid.UUID `json:"department_id"`
	DepartmentName     *string    `json:"department_name"`
	PositionID         *uuid.UUID `json:"position_id"`
	PositionTitle      *string    `json:"position_title"`
	OfficeLocationID   *uuid.UUID `json:"office_location_id"`
	OfficeLocationName *string    `json:"office_location_name"`
	ManagerID          *uuid.UUID `json:"manager_id"`
	ManagerName        *string    `json:"manager_name"`
	EmploymentType     *string    `json:"employment_type"`
	PhoneNumber        string     `json:"phone_number"`
}

type PageResult[T any] struct {
	Items []T
	Total int
}

type Filter struct {
	Search           string
	NationalIDHash   string
	DepartmentID     *uuid.UUID
	PositionID       *uuid.UUID
	OfficeLocationID *uuid.UUID
	EmploymentType   string
	Status           string
}

// ---------- Create ----------

type CreateInput struct {
	Email                 string     `json:"email"`
	FullName              string     `json:"full_name"`
	EmployeeCode          string     `json:"employee_code"`
	NationalID            string     `json:"national_id"`
	PersonalEmail         string     `json:"personal_email"`
	PhoneNumber           string     `json:"phone_number"`
	BirthDate             string     `json:"birth_date"`
	Gender                string     `json:"gender"`
	MaritalStatus         string     `json:"marital_status"`
	Address               string     `json:"address"`
	EmergencyContactName  string     `json:"emergency_contact_name"`
	EmergencyContactPhone string     `json:"emergency_contact_phone"`
	JoinDate              string     `json:"join_date"`
	EmploymentStatus      string     `json:"employment_status"`
	RoleID                *uuid.UUID `json:"role_id"`
	DepartmentID          uuid.UUID  `json:"department_id"`
	PositionID            uuid.UUID  `json:"position_id"`
	OfficeLocationID      uuid.UUID  `json:"office_location_id"`
	ManagerID             *uuid.UUID `json:"manager_id"`
	EmploymentType        string     `json:"employment_type"`
	EffectiveEndDate      string     `json:"effective_end_date"`

	// Hasil parse (diisi Validate).
	JoinDateT         time.Time  `json:"-"`
	BirthDateT        *time.Time `json:"-"`
	EffectiveEndDateT *time.Time `json:"-"`
}

func parseDate(field, v string, required bool, d *[]httpx.Detail) *time.Time {
	v = strings.TrimSpace(v)
	if v == "" {
		if required {
			*d = append(*d, httpx.Detail{Field: field, Issue: "Wajib diisi (format YYYY-MM-DD)"})
		}
		return nil
	}
	t, err := time.Parse(DateLayout, v)
	if err != nil {
		*d = append(*d, httpx.Detail{Field: field, Issue: "Format tanggal harus YYYY-MM-DD"})
		return nil
	}
	return &t
}

func text(field, v string, max int, d *[]httpx.Detail) string {
	v = strings.TrimSpace(v)
	if len(v) > max {
		*d = append(*d, httpx.Detail{Field: field, Issue: fmt.Sprintf("Maks %d karakter", max)})
	}
	return v
}

func enumOpt(field, v string, set map[string]bool, d *[]httpx.Detail) string {
	v = strings.ToUpper(strings.TrimSpace(v))
	if v != "" && !set[v] {
		*d = append(*d, httpx.Detail{Field: field, Issue: "Nilai tidak valid"})
	}
	return v
}

func validPhone(field, v string, d *[]httpx.Detail) string {
	v = strings.TrimSpace(v)
	if v != "" && !phoneRe.MatchString(v) {
		*d = append(*d, httpx.Detail{Field: field, Issue: "Nomor telepon tidak valid"})
	}
	return v
}

func validEmailOpt(field, v string, d *[]httpx.Detail) string {
	v = strings.ToLower(strings.TrimSpace(v))
	if v != "" && !validEmail(v) {
		*d = append(*d, httpx.Detail{Field: field, Issue: "Format email tidak valid"})
	}
	return v
}

func validNIKOpt(v string, d *[]httpx.Detail) string {
	v = strings.TrimSpace(v)
	if v != "" && !nikRe.MatchString(v) {
		*d = append(*d, httpx.Detail{Field: "national_id", Issue: "NIK harus 16 digit angka"})
	}
	return v
}

// Validate menormalkan dan memvalidasi input pembuatan karyawan.
func (in *CreateInput) Validate() error {
	var d []httpx.Detail
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	if !validEmail(in.Email) {
		d = append(d, httpx.Detail{Field: "email", Issue: "Format email tidak valid"})
	}
	in.FullName = text("full_name", in.FullName, 150, &d)
	if in.FullName == "" {
		d = append(d, httpx.Detail{Field: "full_name", Issue: "Wajib diisi"})
	}
	in.EmployeeCode = strings.ToUpper(strings.TrimSpace(in.EmployeeCode))
	if in.EmployeeCode != "" && !codeRe.MatchString(in.EmployeeCode) {
		d = append(d, httpx.Detail{Field: "employee_code", Issue: "Kode 2-30 karakter: huruf kapital, angka, '-' atau '_'"})
	}
	in.NationalID = validNIKOpt(in.NationalID, &d)
	in.PersonalEmail = validEmailOpt("personal_email", in.PersonalEmail, &d)
	in.PhoneNumber = validPhone("phone_number", in.PhoneNumber, &d)
	in.BirthDateT = parseDate("birth_date", in.BirthDate, false, &d)
	if in.BirthDateT != nil && in.BirthDateT.After(time.Now()) {
		d = append(d, httpx.Detail{Field: "birth_date", Issue: "Tidak boleh di masa depan"})
	}
	in.Gender = enumOpt("gender", in.Gender, genders, &d)
	in.MaritalStatus = enumOpt("marital_status", in.MaritalStatus, maritals, &d)
	in.Address = text("address", in.Address, 1000, &d)
	in.EmergencyContactName = text("emergency_contact_name", in.EmergencyContactName, 150, &d)
	in.EmergencyContactPhone = validPhone("emergency_contact_phone", in.EmergencyContactPhone, &d)
	if jd := parseDate("join_date", in.JoinDate, true, &d); jd != nil {
		in.JoinDateT = *jd
	}
	in.EmploymentStatus = strings.ToUpper(strings.TrimSpace(in.EmploymentStatus))
	if in.EmploymentStatus == "" {
		in.EmploymentStatus = StatusActive
	}
	if in.EmploymentStatus != StatusActive && in.EmploymentStatus != StatusProbation {
		d = append(d, httpx.Detail{Field: "employment_status", Issue: "Karyawan baru harus ACTIVE atau PROBATION"})
	}
	in.EmploymentType = strings.ToUpper(strings.TrimSpace(in.EmploymentType))
	if !employTypes[in.EmploymentType] {
		d = append(d, httpx.Detail{Field: "employment_type", Issue: "Harus PERMANENT atau PKWT"})
	}
	in.EffectiveEndDateT = parseDate("effective_end_date", in.EffectiveEndDate, false, &d)
	if in.EffectiveEndDateT != nil && !in.JoinDateT.IsZero() && in.EffectiveEndDateT.Before(in.JoinDateT) {
		d = append(d, httpx.Detail{Field: "effective_end_date", Issue: "Tidak boleh sebelum tanggal bergabung"})
	}
	if in.EmploymentType == "PKWT" && in.EffectiveEndDateT == nil {
		d = append(d, httpx.Detail{Field: "effective_end_date", Issue: "Kontrak PKWT wajib memiliki tanggal berakhir"})
	}
	if in.DepartmentID == uuid.Nil {
		d = append(d, httpx.Detail{Field: "department_id", Issue: "Departemen wajib dipilih"})
	}
	if in.PositionID == uuid.Nil {
		d = append(d, httpx.Detail{Field: "position_id", Issue: "Jabatan wajib dipilih"})
	}
	if in.OfficeLocationID == uuid.Nil {
		d = append(d, httpx.Detail{Field: "office_location_id", Issue: "Lokasi kantor wajib dipilih"})
	}
	if len(d) > 0 {
		return httpx.Validation(d...)
	}
	return nil
}

// ---------- Update ----------

type UpdateInput struct {
	FullName              *string `json:"full_name"`
	NationalID            *string `json:"national_id"`
	PersonalEmail         *string `json:"personal_email"`
	PhoneNumber           *string `json:"phone_number"`
	BirthDate             *string `json:"birth_date"`
	Gender                *string `json:"gender"`
	MaritalStatus         *string `json:"marital_status"`
	Address               *string `json:"address"`
	EmergencyContactName  *string `json:"emergency_contact_name"`
	EmergencyContactPhone *string `json:"emergency_contact_phone"`
}

// SelfEditableOnly true bila input hanya menyentuh kolom kontak (hak karyawan atas dirinya sendiri).
func (in UpdateInput) SelfEditableOnly() bool {
	return in.FullName == nil && in.NationalID == nil && in.BirthDate == nil && in.Gender == nil && in.MaritalStatus == nil
}

// Columns memvalidasi dan menghasilkan peta kolom->nilai (nil = set NULL) hanya untuk field yang dikirim.
// NationalID ditangani terpisah oleh service (enkripsi) dan tidak dimasukkan di sini.
func (in *UpdateInput) Columns() (map[string]any, error) {
	var d []httpx.Detail
	cols := map[string]any{}
	nullable := func(s string) any {
		if s == "" {
			return nil
		}
		return s
	}
	if in.FullName != nil {
		v := text("full_name", *in.FullName, 150, &d)
		if v == "" {
			d = append(d, httpx.Detail{Field: "full_name", Issue: "Tidak boleh kosong"})
		}
		cols["full_name"] = v
	}
	if in.PersonalEmail != nil {
		cols["personal_email"] = nullable(validEmailOpt("personal_email", *in.PersonalEmail, &d))
	}
	if in.PhoneNumber != nil {
		cols["phone_number"] = validPhone("phone_number", *in.PhoneNumber, &d)
	}
	if in.BirthDate != nil {
		if t := parseDate("birth_date", *in.BirthDate, false, &d); t != nil {
			if t.After(time.Now()) {
				d = append(d, httpx.Detail{Field: "birth_date", Issue: "Tidak boleh di masa depan"})
			}
			cols["birth_date"] = *t
		} else {
			cols["birth_date"] = nil
		}
	}
	if in.Gender != nil {
		cols["gender"] = nullable(enumOpt("gender", *in.Gender, genders, &d))
	}
	if in.MaritalStatus != nil {
		cols["marital_status"] = nullable(enumOpt("marital_status", *in.MaritalStatus, maritals, &d))
	}
	if in.Address != nil {
		cols["address"] = text("address", *in.Address, 1000, &d)
	}
	if in.EmergencyContactName != nil {
		cols["emergency_contact_name"] = text("emergency_contact_name", *in.EmergencyContactName, 150, &d)
	}
	if in.EmergencyContactPhone != nil {
		cols["emergency_contact_phone"] = validPhone("emergency_contact_phone", *in.EmergencyContactPhone, &d)
	}
	if in.NationalID != nil {
		*in.NationalID = validNIKOpt(*in.NationalID, &d)
	}
	if len(d) > 0 {
		return nil, httpx.Validation(d...)
	}
	return cols, nil
}

// ---------- Status ----------

type StatusInput struct {
	Status     string `json:"status"`
	ResignDate string `json:"resign_date"`
	Reason     string `json:"reason"`

	ResignDateT *time.Time `json:"-"`
}

func (in *StatusInput) Validate() error {
	var d []httpx.Detail
	in.Status = strings.ToUpper(strings.TrimSpace(in.Status))
	if !allStatuses[in.Status] {
		d = append(d, httpx.Detail{Field: "status", Issue: "Status tidak valid"})
	}
	in.ResignDateT = parseDate("resign_date", in.ResignDate, false, &d)
	in.Reason = text("reason", in.Reason, 500, &d)
	if IsTerminalStatus(in.Status) && utf8.RuneCountInString(in.Reason) < 3 {
		d = append(d, httpx.Detail{Field: "reason", Issue: "Alasan offboarding wajib diisi (minimal 3 karakter)"})
	}
	if len(d) > 0 {
		return httpx.Validation(d...)
	}
	return nil
}

// ---------- Employment change ----------

type EmploymentInput struct {
	DepartmentID       uuid.UUID  `json:"department_id"`
	PositionID         uuid.UUID  `json:"position_id"`
	OfficeLocationID   uuid.UUID  `json:"office_location_id"`
	ManagerID          *uuid.UUID `json:"manager_id"`
	EmploymentType     string     `json:"employment_type"`
	EffectiveStartDate string     `json:"effective_start_date"`
	EffectiveEndDate   string     `json:"effective_end_date"`
	ChangeReason       string     `json:"change_reason"`

	StartT time.Time  `json:"-"`
	EndT   *time.Time `json:"-"`
}

func (in *EmploymentInput) Validate() error {
	var d []httpx.Detail
	if in.DepartmentID == uuid.Nil {
		d = append(d, httpx.Detail{Field: "department_id", Issue: "Departemen wajib dipilih"})
	}
	if in.PositionID == uuid.Nil {
		d = append(d, httpx.Detail{Field: "position_id", Issue: "Jabatan wajib dipilih"})
	}
	if in.OfficeLocationID == uuid.Nil {
		d = append(d, httpx.Detail{Field: "office_location_id", Issue: "Lokasi kantor wajib dipilih"})
	}
	in.EmploymentType = strings.ToUpper(strings.TrimSpace(in.EmploymentType))
	if !employTypes[in.EmploymentType] {
		d = append(d, httpx.Detail{Field: "employment_type", Issue: "Harus PERMANENT atau PKWT"})
	}
	if t := parseDate("effective_start_date", in.EffectiveStartDate, true, &d); t != nil {
		in.StartT = *t
	}
	in.EndT = parseDate("effective_end_date", in.EffectiveEndDate, false, &d)
	if in.EndT != nil && !in.StartT.IsZero() && in.EndT.Before(in.StartT) {
		d = append(d, httpx.Detail{Field: "effective_end_date", Issue: "Tidak boleh sebelum tanggal mulai"})
	}
	if in.EmploymentType == "PKWT" && in.EndT == nil {
		d = append(d, httpx.Detail{Field: "effective_end_date", Issue: "Kontrak PKWT wajib memiliki tanggal berakhir"})
	}
	in.ChangeReason = strings.ToUpper(strings.TrimSpace(in.ChangeReason))
	if !changeReasons[in.ChangeReason] {
		d = append(d, httpx.Detail{Field: "change_reason", Issue: "Pilih PROMOTION, TRANSFER, atau CONTRACT_RENEWAL"})
	}
	if len(d) > 0 {
		return httpx.Validation(d...)
	}
	return nil
}

// ---------- Bank & tax ----------

type BankTax struct {
	BankName              string  `json:"bank_name"`
	BankCode              string  `json:"bank_code"`
	AccountNumber         string  `json:"account_number"`
	AccountNumberLast4    string  `json:"account_number_last4"`
	AccountHolderName     string  `json:"account_holder_name"`
	NPWP                  string  `json:"npwp"`
	PTKPStatus            string  `json:"ptkp_status"`
	TaxMethod             string  `json:"tax_method"`
	BPJSKesehatanNo       string  `json:"bpjs_kesehatan_no"`
	BPJSKetenagakerjaanNo string  `json:"bpjs_ketenagakerjaan_no"`
	HasBank               bool    `json:"has_bank"`
	UpdatedAt             *string `json:"updated_at"`
}

// BankTaxInput menerima nilai mentah; field kosong untuk NPWP/BPJS berarti dihapus.
type BankTaxInput struct {
	BankName              string `json:"bank_name"`
	BankCode              string `json:"bank_code"`
	AccountNumber         string `json:"account_number"`
	AccountHolderName     string `json:"account_holder_name"`
	NPWP                  string `json:"npwp"`
	PTKPStatus            string `json:"ptkp_status"`
	TaxMethod             string `json:"tax_method"`
	BPJSKesehatanNo       string `json:"bpjs_kesehatan_no"`
	BPJSKetenagakerjaanNo string `json:"bpjs_ketenagakerjaan_no"`
}

func (in *BankTaxInput) Validate() error {
	var d []httpx.Detail
	in.BankName = text("bank_name", in.BankName, 100, &d)
	in.BankCode = text("bank_code", in.BankCode, 20, &d)
	in.AccountHolderName = text("account_holder_name", in.AccountHolderName, 150, &d)
	in.AccountNumber = strings.ReplaceAll(strings.TrimSpace(in.AccountNumber), " ", "")
	if in.BankName == "" || in.AccountHolderName == "" {
		d = append(d, httpx.Detail{Field: "bank_name", Issue: "Nama bank dan nama pemilik rekening wajib diisi"})
	}
	if !digitRe.MatchString(in.AccountNumber) {
		d = append(d, httpx.Detail{Field: "account_number", Issue: "Nomor rekening 4-30 digit angka"})
	}
	in.NPWP = strings.NewReplacer(".", "", "-", "", " ", "").Replace(strings.TrimSpace(in.NPWP))
	if in.NPWP != "" && !npwpRe.MatchString(in.NPWP) {
		d = append(d, httpx.Detail{Field: "npwp", Issue: "NPWP harus 15 atau 16 digit angka"})
	}
	in.PTKPStatus = strings.ToUpper(strings.TrimSpace(in.PTKPStatus))
	if in.PTKPStatus == "" {
		in.PTKPStatus = "TK/0"
	}
	if !ptkpRe.MatchString(in.PTKPStatus) {
		d = append(d, httpx.Detail{Field: "ptkp_status", Issue: "Format PTKP: TK/0, K/1, HB/2 (TK|K|HB)/(0-3)"})
	}
	in.TaxMethod = strings.ToUpper(strings.TrimSpace(in.TaxMethod))
	if in.TaxMethod == "" {
		in.TaxMethod = "GROSS"
	}
	if !taxMethods[in.TaxMethod] {
		d = append(d, httpx.Detail{Field: "tax_method", Issue: "Harus GROSS, GROSS_UP, atau NET"})
	}
	in.BPJSKesehatanNo = strings.NewReplacer(" ", "", "-", "").Replace(strings.TrimSpace(in.BPJSKesehatanNo))
	in.BPJSKetenagakerjaanNo = strings.NewReplacer(" ", "", "-", "").Replace(strings.TrimSpace(in.BPJSKetenagakerjaanNo))
	if in.BPJSKesehatanNo != "" && !bpjsRe.MatchString(in.BPJSKesehatanNo) {
		d = append(d, httpx.Detail{Field: "bpjs_kesehatan_no", Issue: "Nomor BPJS Kesehatan harus 8-20 digit angka"})
	}
	if in.BPJSKetenagakerjaanNo != "" && !bpjsRe.MatchString(in.BPJSKetenagakerjaanNo) {
		d = append(d, httpx.Detail{Field: "bpjs_ketenagakerjaan_no", Issue: "Nomor BPJS Ketenagakerjaan harus 8-20 digit angka"})
	}
	if len(d) > 0 {
		return httpx.Validation(d...)
	}
	return nil
}

// ---------- Documents ----------

type Document struct {
	ID            uuid.UUID  `json:"id"`
	EmployeeID    uuid.UUID  `json:"employee_id"`
	DocumentType  string     `json:"document_type"`
	FileName      string     `json:"file_name"`
	MimeType      string     `json:"mime_type"`
	FileSizeBytes int64      `json:"file_size_bytes"`
	ExpiresAt     *string    `json:"expires_at"`
	UploadedBy    *uuid.UUID `json:"uploaded_by"`
	CreatedAt     time.Time  `json:"created_at"`

	StorageKey string `json:"-"`
}

const MaxDocumentBytes = 5 << 20

// ValidDocumentType memeriksa jenis dokumen.
func ValidDocumentType(t string) bool { return docTypes[strings.ToUpper(t)] }

// DetectMime memeriksa magic bytes + struktur header gambar (bukan ekstensi) dan mengembalikan mime + ekstensi aman.
func DetectMime(b []byte) (mime, ext string, ok bool) {
	switch {
	case len(b) >= 5 && string(b[:5]) == "%PDF-":
		return "application/pdf", "pdf", true
	case len(b) >= 3 && b[0] == 0xFF && b[1] == 0xD8 && b[2] == 0xFF:
		if _, format, err := image.DecodeConfig(bytes.NewReader(b)); err == nil && format == "jpeg" {
			return "image/jpeg", "jpg", true
		}
	case len(b) >= 8 && string(b[:8]) == "\x89PNG\r\n\x1a\n":
		if _, format, err := image.DecodeConfig(bytes.NewReader(b)); err == nil && format == "png" {
			return "image/png", "png", true
		}
	}
	return "", "", false
}
