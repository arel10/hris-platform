package domain

import (
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"hris/internal/httpx"
)

const (
	CatEarning             = "EARNING"
	CatDeduction           = "DEDUCTION"
	CatCompanyContribution = "COMPANY_CONTRIBUTION"
	CatAdjustment          = "ADJUSTMENT"

	CalcFixed           = "FIXED"
	CalcPercentageBase  = "PERCENTAGE_BASE"
	CalcPercentageGross = "PERCENTAGE_GROSS"
	CalcAttendanceBased = "ATTENDANCE_BASED"
	CalcOvertimePP35    = "OVERTIME_PP35"
	CalcProrata         = "PRORATA"
	CalcStatutoryBPJS   = "STATUTORY_BPJS"
	CalcStatutoryPPh21  = "STATUTORY_PPH21"

	PeriodDraft       = "DRAFT"
	PeriodCalculating = "CALCULATING"
	PeriodCalculated  = "CALCULATED"
	PeriodVerified    = "VERIFIED"
	PeriodApproved    = "APPROVED"
	PeriodLocked      = "LOCKED"

	TaxMethodGross   = "GROSS"
	TaxMethodGrossUp = "GROSS_UP"
	TaxMethodNet     = "NET"

	AdjAddition  = "ADDITION"
	AdjDeduction = "DEDUCTION"

	AdjPending   = "PENDING"
	AdjApplied   = "APPLIED"
	AdjCancelled = "CANCELLED"
)

var (
	codeRe       = regexp.MustCompile(`^[A-Z0-9_]{2,40}$`)
	periodCodeRe = regexp.MustCompile(`^\d{4}-(0[1-9]|1[0-2])$`)
)

type PayrollComponent struct {
	ID              uuid.UUID `json:"id"`
	Code            string    `json:"code"`
	Name            string    `json:"name"`
	Category        string    `json:"category"`
	CalculationType string    `json:"calculation_type"`
	IsFixedWage     bool      `json:"is_fixed_wage"`
	IsTaxable       bool      `json:"is_taxable"`
	DefaultValue    float64   `json:"default_value"`
	CapAmount       *float64  `json:"cap_amount,omitempty"`
	IsSystem        bool      `json:"is_system"`
	SortOrder       int       `json:"sort_order"`
	IsActive        bool      `json:"is_active"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type ComponentInput struct {
	Code            string   `json:"code"`
	Name            string   `json:"name"`
	Category        string   `json:"category"`
	CalculationType string   `json:"calculation_type"`
	IsFixedWage     bool     `json:"is_fixed_wage"`
	IsTaxable       bool     `json:"is_taxable"`
	DefaultValue    float64  `json:"default_value"`
	CapAmount       *float64 `json:"cap_amount"`
	SortOrder       int      `json:"sort_order"`
	IsActive        *bool    `json:"is_active,omitempty"`
}

type EmployeeSalaryComponent struct {
	ID                 uuid.UUID `json:"id"`
	EmployeeID         uuid.UUID `json:"employee_id"`
	ComponentID        uuid.UUID `json:"component_id"`
	ComponentCode      string    `json:"component_code"`
	ComponentName      string    `json:"component_name"`
	Category           string    `json:"category"`
	CalculationType    string    `json:"calculation_type"`
	IsFixedWage        bool      `json:"is_fixed_wage"`
	AmountOrRate       float64   `json:"amount_or_rate"`
	EffectiveStartDate string    `json:"effective_start_date"`
	EffectiveEndDate   *string   `json:"effective_end_date,omitempty"`
	Notes              string    `json:"notes"`
	CreatedAt          time.Time `json:"created_at"`
}

type ActiveSalaryComponent struct {
	ComponentID   uuid.UUID
	ComponentCode string
	AmountOrRate  float64
}

type SalaryStructureSummary struct {
	EmployeeID        uuid.UUID `json:"employee_id"`
	EmployeeCode      string    `json:"employee_code"`
	FullName          string    `json:"full_name"`
	DepartmentName    string    `json:"department_name"`
	PositionTitle     string    `json:"position_title"`
	EmploymentStatus  string    `json:"employment_status"`
	TaxMethod         string    `json:"tax_method"`
	PTKPStatus        string    `json:"ptkp_status"`
	HasBankAccount    bool      `json:"has_bank_account"`
	ComponentCount    int       `json:"component_count"`
	TotalFixedWage    int64     `json:"total_fixed_wage"`
	LastEffectiveDate *string   `json:"last_effective_date,omitempty"`
}

type EmployeeStructureResponse struct {
	EmployeeID     uuid.UUID                 `json:"employee_id"`
	EmployeeCode   string                    `json:"employee_code"`
	FullName       string                    `json:"full_name"`
	DepartmentName string                    `json:"department_name"`
	PositionTitle  string                    `json:"position_title"`
	TaxMethod      string                    `json:"tax_method"`
	PTKPStatus     string                    `json:"ptkp_status"`
	TotalFixedWage int64                     `json:"total_fixed_wage"`
	Active         []EmployeeSalaryComponent `json:"active"`
	History        []EmployeeSalaryComponent `json:"history"`
}

type SalaryComponentItemInput struct {
	ComponentID  uuid.UUID `json:"component_id"`
	AmountOrRate float64   `json:"amount_or_rate"`
}

type UpdateSalaryStructureInput struct {
	EffectiveStartDate string                     `json:"effective_start_date"`
	Notes              string                     `json:"notes"`
	Items              []SalaryComponentItemInput `json:"items"`
}

type PayrollPeriod struct {
	ID                  uuid.UUID  `json:"id"`
	PeriodCode          string     `json:"period_code"`
	Name                string     `json:"name"`
	AttendanceStartDate string     `json:"attendance_start_date"`
	AttendanceEndDate   string     `json:"attendance_end_date"`
	PaymentDate         string     `json:"payment_date"`
	Status              string     `json:"status"`
	CalculationError    string     `json:"calculation_error,omitempty"`
	TotalEmployees      int        `json:"total_employees"`
	TotalGross          int64      `json:"total_gross"`
	TotalDeductions     int64      `json:"total_deductions"`
	TotalNet            int64      `json:"total_net"`
	TotalCompanyCost    int64      `json:"total_company_cost"`
	Notes               string     `json:"notes"`
	VerifiedBy          *uuid.UUID `json:"verified_by,omitempty"`
	VerifiedByName      *string    `json:"verified_by_name,omitempty"`
	VerifiedAt          *time.Time `json:"verified_at,omitempty"`
	ApprovedBy          *uuid.UUID `json:"approved_by,omitempty"`
	ApprovedByName      *string    `json:"approved_by_name,omitempty"`
	ApprovedAt          *time.Time `json:"approved_at,omitempty"`
	LockedBy            *uuid.UUID `json:"locked_by,omitempty"`
	LockedByName        *string    `json:"locked_by_name,omitempty"`
	LockedAt            *time.Time `json:"locked_at,omitempty"`
	CreatedAt           time.Time  `json:"created_at"`
	UpdatedAt           time.Time  `json:"updated_at"`
}

type PeriodVariance struct {
	PreviousPeriodCode string  `json:"previous_period_code"`
	PreviousTotalNet   int64   `json:"previous_total_net"`
	PreviousTotalGross int64   `json:"previous_total_gross"`
	DeltaNet           int64   `json:"delta_net"`
	DeltaNetPct        float64 `json:"delta_net_pct"`
	DeltaGross         int64   `json:"delta_gross"`
	DeltaGrossPct      float64 `json:"delta_gross_pct"`
	Flagged            bool    `json:"flagged"` // true bila selisih > 5%
}

type PeriodDetailResponse struct {
	Period   PayrollPeriod   `json:"period"`
	Variance *PeriodVariance `json:"variance,omitempty"`
}

type CreatePeriodInput struct {
	PeriodCode          string `json:"period_code"`
	Name                string `json:"name"`
	AttendanceStartDate string `json:"attendance_start_date"`
	AttendanceEndDate   string `json:"attendance_end_date"`
	PaymentDate         string `json:"payment_date"`
	Notes               string `json:"notes"`
}

type PeriodDecisionInput struct {
	Decision string `json:"decision"` // APPROVED | REJECTED (untuk approve endpoint; default APPROVED)
	Notes    string `json:"notes"`
}

type EmployeeSnapshot struct {
	EmployeeID         uuid.UUID `json:"employee_id"`
	EmployeeCode       string    `json:"employee_code"`
	FullName           string    `json:"full_name"`
	Email              string    `json:"email"`
	DepartmentID       uuid.UUID `json:"department_id"`
	DepartmentName     string    `json:"department_name"`
	PositionTitle      string    `json:"position_title"`
	EmploymentType     string    `json:"employment_type"`
	JoinDate           string    `json:"join_date"`
	ResignDate         *string   `json:"resign_date,omitempty"`
	BankName           string    `json:"bank_name"`
	BankCode           string    `json:"bank_code"`
	AccountHolderName  string    `json:"account_holder_name"`
	AccountNumberLast4 string    `json:"account_number_last4"`
	PTKPStatus         string    `json:"ptkp_status"`
	TaxMethod          string    `json:"tax_method"`
	HasNPWP            bool      `json:"has_npwp"`
}

type PayrollRecord struct {
	ID                        uuid.UUID           `json:"id"`
	PayrollPeriodID           uuid.UUID           `json:"payroll_period_id"`
	EmployeeID                uuid.UUID           `json:"employee_id"`
	EmployeeSnapshot          EmployeeSnapshot    `json:"employee_snapshot"`
	WorkingDays               int                 `json:"working_days"`
	PresentDays               int                 `json:"present_days"`
	PaidLeaveDays             float64             `json:"paid_leave_days"`
	UnpaidLeaveDays           float64             `json:"unpaid_leave_days"`
	AbsentDays                int                 `json:"absent_days"`
	LateMinutes               int                 `json:"late_minutes"`
	OvertimeMultiplierHours   float64             `json:"overtime_multiplier_hours"`
	ProrataFactor             float64             `json:"prorata_factor"`
	GrossEarnings             int64               `json:"gross_earnings"`
	TaxableGross              int64               `json:"taxable_gross"`
	TotalDeductions           int64               `json:"total_deductions"`
	TotalCompanyContributions int64               `json:"total_company_contributions"`
	PPh21Amount               int64               `json:"pph21_amount"`
	TaxAllowance              int64               `json:"tax_allowance"`
	TaxMethod                 string              `json:"tax_method"`
	NetTakeHomePay            int64               `json:"net_take_home_pay"`
	IsLocked                  bool                `json:"is_locked"`
	Items                     []PayrollRecordItem `json:"items,omitempty"`
	CreatedAt                 time.Time           `json:"created_at"`
}

type PayrollRecordItem struct {
	ID              uuid.UUID  `json:"id"`
	PayrollRecordID uuid.UUID  `json:"payroll_record_id"`
	ComponentID     *uuid.UUID `json:"component_id,omitempty"`
	AdjustmentID    *uuid.UUID `json:"adjustment_id,omitempty"`
	ComponentCode   string     `json:"component_code"`
	ComponentName   string     `json:"component_name"`
	Category        string     `json:"category"`
	Amount          int64      `json:"amount"`
	FormulaNote     string     `json:"formula_note"`
	SortOrder       int        `json:"sort_order"`
}

type RecordFilter struct {
	DepartmentID *uuid.UUID
	Search       string
}

type Payslip struct {
	ID                uuid.UUID           `json:"id"`
	PayrollRecordID   uuid.UUID           `json:"payroll_record_id"`
	PayrollPeriodID   uuid.UUID           `json:"payroll_period_id"`
	PeriodCode        string              `json:"period_code"`
	PeriodName        string              `json:"period_name"`
	PaymentDate       string              `json:"payment_date"`
	AttendanceStart   string              `json:"attendance_start_date"`
	AttendanceEnd     string              `json:"attendance_end_date"`
	EmployeeID        uuid.UUID           `json:"employee_id"`
	EmployeeCode      string              `json:"employee_code"`
	EmployeeName      string              `json:"employee_name"`
	DepartmentName    string              `json:"department_name"`
	PositionTitle     string              `json:"position_title"`
	PayslipNumber     string              `json:"payslip_number"`
	PDFStorageKey     string              `json:"-"`
	ChecksumSHA256    string              `json:"checksum_sha256"`
	GrossEarnings     int64               `json:"gross_earnings"`
	TotalDeductions   int64               `json:"total_deductions"`
	NetTakeHomePay    int64               `json:"net_take_home_pay"`
	TaxMethod         string              `json:"tax_method"`
	PublishedAt       time.Time           `json:"published_at"`
	Record            *PayrollRecord      `json:"record,omitempty"`
}

type PayslipFilter struct {
	Year       int
	PeriodID   *uuid.UUID
	EmployeeID *uuid.UUID
	Search     string
}

type PayrollAdjustment struct {
	ID                  uuid.UUID  `json:"id"`
	EmployeeID          uuid.UUID  `json:"employee_id"`
	EmployeeCode        string     `json:"employee_code"`
	EmployeeName        string     `json:"employee_name"`
	DepartmentName      string     `json:"department_name"`
	ReferencePeriodID   *uuid.UUID `json:"reference_period_id,omitempty"`
	ReferencePeriodCode *string    `json:"reference_period_code,omitempty"`
	AppliedPeriodID     *uuid.UUID `json:"applied_period_id,omitempty"`
	AppliedPeriodCode   *string    `json:"applied_period_code,omitempty"`
	AdjustmentType      string     `json:"adjustment_type"`
	IsTaxable           bool       `json:"is_taxable"`
	Amount              int64      `json:"amount"`
	Reason              string     `json:"reason"`
	Status              string     `json:"status"`
	CreatedAt           time.Time  `json:"created_at"`
}

type AdjustmentInput struct {
	EmployeeID        uuid.UUID  `json:"employee_id"`
	ReferencePeriodID *uuid.UUID `json:"reference_period_id"`
	AppliedPeriodID   *uuid.UUID `json:"applied_period_id"`
	AdjustmentType    string     `json:"adjustment_type"`
	IsTaxable         *bool      `json:"is_taxable"`
	Amount            int64      `json:"amount"`
	Reason            string     `json:"reason"`
}

type BankTransferRow struct {
	EmployeeID            uuid.UUID
	EmployeeCode          string
	FullName              string
	Email                 string
	DepartmentName        string
	BankName              string
	BankCode              string
	AccountHolderName     string
	AccountNumberEnc      []byte
	AccountLast4          string
	SnapshotBankName      string
	SnapshotBankCode      string
	SnapshotAccountHolder string
	SnapshotAccountLast4  string
	NetTakeHomePay        int64
}

type EmployeePeriodMetrics struct {
	PresentDays     int
	PaidLeaveDays   float64
	UnpaidLeaveDays float64
	AbsentDays      int
	LateMinutes     int
	OvertimeHours   float64
}

func ValidateComponentInput(in *ComponentInput, isCreate bool) []httpx.Detail {
	in.Code = strings.ToUpper(strings.TrimSpace(in.Code))
	in.Name = strings.TrimSpace(in.Name)
	in.Category = strings.ToUpper(strings.TrimSpace(in.Category))
	in.CalculationType = strings.ToUpper(strings.TrimSpace(in.CalculationType))
	var d []httpx.Detail
	if isCreate && !codeRe.MatchString(in.Code) {
		d = append(d, httpx.Detail{Field: "code", Issue: "Kode komponen harus 2–40 huruf kapital, angka, atau garis bawah"})
	}
	if n := utf8.RuneCountInString(in.Name); n < 2 || n > 120 {
		d = append(d, httpx.Detail{Field: "name", Issue: "Nama komponen harus 2–120 karakter"})
	}
	if in.Category != CatEarning && in.Category != CatDeduction && in.Category != CatCompanyContribution {
		d = append(d, httpx.Detail{Field: "category", Issue: "Kategori harus EARNING, DEDUCTION, atau COMPANY_CONTRIBUTION"})
	}
	switch in.CalculationType {
	case CalcFixed, CalcPercentageBase, CalcPercentageGross, CalcAttendanceBased, CalcOvertimePP35, CalcProrata, CalcStatutoryBPJS, CalcStatutoryPPh21:
	default:
		d = append(d, httpx.Detail{Field: "calculation_type", Issue: "Tipe kalkulasi tidak valid"})
	}
	if in.DefaultValue < 0 || in.DefaultValue > 100_000_000_000 {
		d = append(d, httpx.Detail{Field: "default_value", Issue: "Nilai default harus berada di antara 0 dan 100.000.000.000"})
	} else if (in.CalculationType == CalcPercentageBase || in.CalculationType == CalcPercentageGross || in.CalculationType == CalcStatutoryBPJS) && in.DefaultValue > 100 {
		d = append(d, httpx.Detail{Field: "default_value", Issue: "Tarif persentase tidak boleh melebihi 100%"})
	}
	if in.CapAmount != nil && (*in.CapAmount <= 0 || *in.CapAmount > 100_000_000_000) {
		d = append(d, httpx.Detail{Field: "cap_amount", Issue: "Batas atas (cap) harus lebih besar dari 0 dan maksimal Rp 100.000.000.000"})
	}
	if in.SortOrder < 0 || in.SortOrder > 10000 {
		d = append(d, httpx.Detail{Field: "sort_order", Issue: "Urutan tampilan harus berada di antara 0 dan 10000"})
	}
	return d
}

func ValidateCreatePeriodInput(in *CreatePeriodInput) []httpx.Detail {
	in.PeriodCode = strings.TrimSpace(in.PeriodCode)
	in.Name = strings.TrimSpace(in.Name)
	in.AttendanceStartDate = strings.TrimSpace(in.AttendanceStartDate)
	in.AttendanceEndDate = strings.TrimSpace(in.AttendanceEndDate)
	in.PaymentDate = strings.TrimSpace(in.PaymentDate)
	in.Notes = strings.TrimSpace(in.Notes)

	var d []httpx.Detail
	if !periodCodeRe.MatchString(in.PeriodCode) {
		d = append(d, httpx.Detail{Field: "period_code", Issue: "Format kode periode harus YYYY-MM (mis. 2026-12)"})
	} else {
		y, _ := time.Parse("2006-01", in.PeriodCode)
		// Isi default cut-off 21 bulan lalu – 20 bulan ini & bayar tgl 25 jika kosong.
		if in.AttendanceStartDate == "" {
			in.AttendanceStartDate = time.Date(y.Year(), y.Month()-1, 21, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
		}
		if in.AttendanceEndDate == "" {
			in.AttendanceEndDate = time.Date(y.Year(), y.Month(), 20, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
		}
		if in.PaymentDate == "" {
			in.PaymentDate = time.Date(y.Year(), y.Month(), 25, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
		}
		if in.Name == "" {
			in.Name = FormatPeriodLabel(in.PeriodCode)
		}
	}
	if n := utf8.RuneCountInString(in.Name); n < 2 || n > 100 {
		d = append(d, httpx.Detail{Field: "name", Issue: "Nama periode harus 2–100 karakter"})
	}
	if utf8.RuneCountInString(in.Notes) > 1000 {
		d = append(d, httpx.Detail{Field: "notes", Issue: "Catatan periode maksimal 1000 karakter"})
	}
	st, err1 := time.Parse("2006-01-02", in.AttendanceStartDate)
	if err1 != nil {
		d = append(d, httpx.Detail{Field: "attendance_start_date", Issue: "Format tanggal mulai cut-off harus YYYY-MM-DD"})
	}
	en, err2 := time.Parse("2006-01-02", in.AttendanceEndDate)
	if err2 != nil {
		d = append(d, httpx.Detail{Field: "attendance_end_date", Issue: "Format tanggal akhir cut-off harus YYYY-MM-DD"})
	}
	if err1 == nil && err2 == nil {
		if en.Before(st) {
			d = append(d, httpx.Detail{Field: "attendance_end_date", Issue: "Tanggal akhir cut-off tidak boleh sebelum tanggal mulai"})
		} else if en.Sub(st) > 62*24*time.Hour {
			d = append(d, httpx.Detail{Field: "attendance_end_date", Issue: "Rentang cut-off absensi maksimal 62 hari"})
		}
	}
	if _, err := time.Parse("2006-01-02", in.PaymentDate); err != nil {
		d = append(d, httpx.Detail{Field: "payment_date", Issue: "Format tanggal pembayaran harus YYYY-MM-DD"})
	}
	return d
}

func ValidateAdjustmentInput(in *AdjustmentInput) []httpx.Detail {
	in.AdjustmentType = strings.ToUpper(strings.TrimSpace(in.AdjustmentType))
	in.Reason = strings.TrimSpace(in.Reason)
	var d []httpx.Detail
	if in.EmployeeID == uuid.Nil {
		d = append(d, httpx.Detail{Field: "employee_id", Issue: "Karyawan wajib dipilih"})
	}
	if in.AdjustmentType != AdjAddition && in.AdjustmentType != AdjDeduction {
		d = append(d, httpx.Detail{Field: "adjustment_type", Issue: "Tipe adjustment harus ADDITION atau DEDUCTION"})
	}
	if in.Amount <= 0 || in.Amount > 50_000_000_000 {
		d = append(d, httpx.Detail{Field: "amount", Issue: "Nominal adjustment harus lebih besar dari Rp 0"})
	}
	if n := utf8.RuneCountInString(in.Reason); n < 5 || n > 300 {
		d = append(d, httpx.Detail{Field: "reason", Issue: "Alasan adjustment wajib diisi (5–300 karakter)"})
	}
	return d
}

func FormatPeriodLabel(periodCode string) string {
	t, err := time.Parse("2006-01", periodCode)
	if err != nil {
		return periodCode
	}
	months := [...]string{"", "Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli", "Agustus", "September", "Oktober", "November", "Desember"}
	return months[t.Month()] + " " + t.Format("2006")
}
