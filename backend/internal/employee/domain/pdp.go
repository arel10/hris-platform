package domain

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"hris/internal/httpx"
)

const TaxRetentionYears = 10

type PDPPrivacyConsent struct {
	Version    string `json:"version"`
	AcceptedAt string `json:"accepted_at"`
}

type PDPAttendanceSummary struct {
	TotalRecords      int     `json:"total_records"`
	PresentDays       int     `json:"present_days"`
	LateDays          int     `json:"late_days"`
	LeaveDays         int     `json:"leave_days"`
	SickDays          int     `json:"sick_days"`
	FirstAttendanceOn *string `json:"first_attendance_on"`
	LastAttendanceOn  *string `json:"last_attendance_on"`
}

type PDPLeaveBalance struct {
	Year          int     `json:"year"`
	LeaveTypeCode string  `json:"leave_type_code"`
	LeaveTypeName string  `json:"leave_type_name"`
	EntitledDays  float64 `json:"entitled_days"`
	UsedDays      float64 `json:"used_days"`
	PendingDays   float64 `json:"pending_days"`
	ExpiredDays   float64 `json:"expired_days"`
}

type PDPLeaveRequest struct {
	ID               uuid.UUID `json:"id"`
	LeaveTypeCode    string    `json:"leave_type_code"`
	LeaveTypeName    string    `json:"leave_type_name"`
	StartDate        string    `json:"start_date"`
	EndDate          string    `json:"end_date"`
	TotalWorkingDays float64   `json:"total_working_days"`
	Status           string    `json:"status"`
	Reason           string    `json:"reason"`
	CreatedAt        string    `json:"created_at"`
}

type PDPOvertimeRequest struct {
	ID              uuid.UUID `json:"id"`
	OvertimeDate    string    `json:"overtime_date"`
	DayType         string    `json:"day_type"`
	PlannedMinutes  int       `json:"planned_minutes"`
	ApprovedMinutes int       `json:"approved_minutes"`
	MultiplierHours float64   `json:"calculated_multiplier_hours"`
	Status          string    `json:"status"`
	Reason          string    `json:"reason"`
	CreatedAt       string    `json:"created_at"`
}

type PDPPayslipSummary struct {
	PayslipNumber  string   `json:"payslip_number"`
	PeriodCode     string   `json:"period_code"`
	PeriodName     string   `json:"period_name"`
	PaymentDate    string   `json:"payment_date"`
	PublishedAt    string   `json:"published_at"`
	GrossEarnings  *float64 `json:"gross_earnings,omitempty"`
	PPh21Amount    *float64 `json:"pph21_amount,omitempty"`
	NetTakeHomePay *float64 `json:"net_take_home_pay,omitempty"`
}

type PDPExportProfile struct {
	EmployeeID            uuid.UUID `json:"employee_id"`
	UserID                uuid.UUID `json:"user_id"`
	EmployeeCode          string    `json:"employee_code"`
	FullName              string    `json:"full_name"`
	WorkEmail             string    `json:"work_email"`
	UserStatus            string    `json:"user_status"`
	NationalID            *string   `json:"national_id"`
	PersonalEmail         *string   `json:"personal_email"`
	PhoneNumber           string    `json:"phone_number"`
	BirthDate             *string   `json:"birth_date"`
	Gender                *string   `json:"gender"`
	MaritalStatus         *string   `json:"marital_status"`
	Address               string    `json:"address"`
	EmergencyContactName  string    `json:"emergency_contact_name"`
	EmergencyContactPhone string    `json:"emergency_contact_phone"`
	JoinDate              string    `json:"join_date"`
	ResignDate            *string   `json:"resign_date"`
	EmploymentStatus      string    `json:"employment_status"`
}

// PDPExport adalah paket salinan data pribadi terstruktur sesuai hak akses subjek data UU PDP No. 27/2022.
type PDPExport struct {
	SchemaVersion      string               `json:"schema_version"`
	GeneratedAt        string               `json:"generated_at"`
	RegulationRef      string               `json:"regulation_ref"`
	FinancialIncluded  bool                 `json:"financial_amounts_included"`
	Profile            PDPExportProfile     `json:"profile"`
	PrivacyConsents    []PDPPrivacyConsent  `json:"privacy_consents"`
	Employments        []Employment         `json:"employments"`
	BankTax            *BankTax             `json:"bank_tax"`
	Documents          []Document           `json:"documents"`
	AttendanceSummary  PDPAttendanceSummary `json:"attendance_summary"`
	LeaveBalances      []PDPLeaveBalance    `json:"leave_balances"`
	LeaveRequests      []PDPLeaveRequest    `json:"leave_requests"`
	OvertimeRequests   []PDPOvertimeRequest `json:"overtime_requests"`
	PublishedPayslips  []PDPPayslipSummary  `json:"published_payslips"`
}

type AnonymizeInput struct {
	Reason               string `json:"reason"`
	OverrideTaxRetention bool   `json:"override_tax_retention"`
}

func (in *AnonymizeInput) Validate() error {
	in.Reason = strings.TrimSpace(in.Reason)
	n := utf8.RuneCountInString(in.Reason)
	if n < 10 || n > 500 {
		return httpx.Validation(httpx.Detail{Field: "reason", Issue: "Alasan anonimisasi wajib diisi (10-500 karakter)"})
	}
	return nil
}

type AnonymizeResult struct {
	EmployeeID         uuid.UUID `json:"employee_id"`
	EmployeeCode       string    `json:"employee_code"`
	AnonymizedFullName string    `json:"anonymized_full_name"`
	DocumentsPurged    int       `json:"documents_purged"`
	SelfiesPurged      int       `json:"selfies_purged"`
	AttachmentsPurged  int       `json:"attachments_purged"`
	OverrideRetention  bool      `json:"override_tax_retention"`
	AnonymizedAt       string    `json:"anonymized_at"`
}

type AnonymizeTarget struct {
	EmployeeID       uuid.UUID
	UserID           uuid.UUID
	EmployeeCode     string
	EmploymentStatus string
	ResignDate       *time.Time
	UpdatedAt        time.Time
	DisabledReason   string
}

type AnonymizeDBResult struct {
	DocumentKeys   []string
	SelfieKeys     []string
	AttachmentKeys []string
}

// PDPRepository menyediakan query kepatuhan UU PDP (ekspor subjek data & anonimisasi PII pasca-retensi).
type PDPRepository interface {
	ListPrivacyConsents(ctx context.Context, userID uuid.UUID) ([]PDPPrivacyConsent, error)
	GetAttendanceSummary(ctx context.Context, employeeID uuid.UUID) (PDPAttendanceSummary, error)
	ListLeaveBalancesForPDP(ctx context.Context, employeeID uuid.UUID) ([]PDPLeaveBalance, error)
	ListLeaveRequestsForPDP(ctx context.Context, employeeID uuid.UUID) ([]PDPLeaveRequest, error)
	ListOvertimeRequestsForPDP(ctx context.Context, employeeID uuid.UUID) ([]PDPOvertimeRequest, error)
	ListPublishedPayslipsForPDP(ctx context.Context, employeeID uuid.UUID, includeAmounts bool) ([]PDPPayslipSummary, error)
	LockEmployeeForAnonymize(ctx context.Context, employeeID uuid.UUID) (*AnonymizeTarget, error)
	ScrubEmployeePII(ctx context.Context, target AnonymizeTarget) (*AnonymizeDBResult, error)
}
