package domain

import (
	"bytes"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"hris/internal/httpx"
)

const (
	DayPortionFull   = "FULL"
	DayPortionHalfAM = "HALF_AM"
	DayPortionHalfPM = "HALF_PM"

	StatusPendingManager  = "PENDING_MANAGER"
	StatusPendingHR       = "PENDING_HR"
	StatusApproved        = "APPROVED"
	StatusRejected        = "REJECTED"
	StatusCancelRequested = "CANCEL_REQUESTED"
	StatusCancelled       = "CANCELLED"

	StepPending  = "PENDING"
	StepApproved = "APPROVED"
	StepRejected = "REJECTED"
	StepSkipped  = "SKIPPED"

	RoleManager  = "MANAGER"
	RoleHR       = "HR"
	RoleFinance  = "FINANCE"
	RoleDirector = "DIRECTOR"

	ReqTypeLeave          = "LEAVE"
	ReqTypeLeaveCancel    = "LEAVE_CANCEL"
	ReqTypeAttCorrection  = "ATTENDANCE_CORRECTION"
	ReqTypeOvertime       = "OVERTIME"

	LedgerAccrual          = "ACCRUAL"
	LedgerDeduction        = "DEDUCTION"
	LedgerRefund           = "REFUND"
	LedgerJointLeave       = "JOINT_LEAVE"
	LedgerExpired          = "EXPIRED"
	LedgerManualAdjustment = "MANUAL_ADJUSTMENT"

	AttStatusLeave  = "LEAVE"
	AttStatusSick   = "SICK"
	AttStatusPermit = "PERMIT"

	AnnualLeaveCode = "ANNUAL"
	MaxUploadBytes  = 5 * 1024 * 1024
	SLAWorkingHours = 48
)

var leaveCodeRE = regexp.MustCompile(`^[A-Z0-9_]{2,30}$`)

type EmployeeContext struct {
	EmployeeID        uuid.UUID
	UserID            *uuid.UUID
	Email             string
	EmployeeCode      string
	FullName          string
	JoinDate          time.Time
	Status            string
	DepartmentID      *uuid.UUID
	DepartmentName    string
	OfficeTimezone    string
	ManagerEmployeeID *uuid.UUID
	ManagerUserID     *uuid.UUID
	ManagerName       string
	ManagerEmail      string
	ManagerStatus     string
}

type LeaveType struct {
	ID                   uuid.UUID `json:"id"`
	Code                 string    `json:"code"`
	Name                 string    `json:"name"`
	Description          string    `json:"description"`
	DefaultAnnualQuota   float64   `json:"default_annual_quota"`
	DeductsAnnualBalance bool      `json:"deducts_annual_balance"`
	IsPaid               bool      `json:"is_paid"`
	RequiresAttachment   bool      `json:"requires_attachment"`
	AttachmentAfterDays  int       `json:"attachment_after_days"`
	AllowHalfDay         bool      `json:"allow_half_day"`
	CountCalendarDays    bool      `json:"count_calendar_days"`
	MinTenureMonths      int       `json:"min_tenure_months"`
	ProrataEnabled       bool      `json:"prorata_enabled"`
	AttendanceStatus     string    `json:"attendance_status"`
	IsActive             bool      `json:"is_active"`
	CreatedAt            time.Time `json:"created_at"`
	UpdatedAt            time.Time `json:"updated_at"`
}

type LeaveTypeInput struct {
	Code                 string  `json:"code"`
	Name                 string  `json:"name"`
	Description          string  `json:"description"`
	DefaultAnnualQuota   float64 `json:"default_annual_quota"`
	DeductsAnnualBalance bool    `json:"deducts_annual_balance"`
	IsPaid               bool    `json:"is_paid"`
	RequiresAttachment   bool    `json:"requires_attachment"`
	AttachmentAfterDays  int     `json:"attachment_after_days"`
	AllowHalfDay         bool    `json:"allow_half_day"`
	CountCalendarDays    bool    `json:"count_calendar_days"`
	MinTenureMonths      int     `json:"min_tenure_months"`
	ProrataEnabled       bool    `json:"prorata_enabled"`
	AttendanceStatus     string  `json:"attendance_status"`
	IsActive             *bool   `json:"is_active,omitempty"`
}

type LeaveBalance struct {
	ID             uuid.UUID `json:"id"`
	EmployeeID     uuid.UUID `json:"employee_id"`
	EmployeeCode   string    `json:"employee_code"`
	EmployeeName   string    `json:"employee_name"`
	DepartmentName string    `json:"department_name,omitempty"`
	LeaveTypeID    uuid.UUID `json:"leave_type_id"`
	LeaveTypeCode  string    `json:"leave_type_code"`
	LeaveTypeName  string    `json:"leave_type_name"`
	Year           int       `json:"year"`
	EntitledDays   float64   `json:"entitled_days"`
	UsedDays       float64   `json:"used_days"`
	PendingDays    float64   `json:"pending_days"`
	ExpiredDays    float64   `json:"expired_days"`
	RemainingDays  float64   `json:"remaining_days"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type LeaveLedgerEntry struct {
	ID             uuid.UUID  `json:"id"`
	LeaveBalanceID uuid.UUID  `json:"leave_balance_id"`
	LeaveRequestID *uuid.UUID `json:"leave_request_id,omitempty"`
	HolidayID      *uuid.UUID `json:"holiday_id,omitempty"`
	EntryType      string     `json:"entry_type"`
	DeltaDays      float64    `json:"delta_days"`
	Notes          string     `json:"notes"`
	CreatedBy      *uuid.UUID `json:"created_by,omitempty"`
	CreatedByName  string     `json:"created_by_name,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
}

type BalanceFilter struct {
	Year         int
	EmployeeID   *uuid.UUID
	DepartmentID *uuid.UUID
	Search       string
}

type AdjustBalanceInput struct {
	EmployeeID  uuid.UUID `json:"employee_id"`
	LeaveTypeID uuid.UUID `json:"leave_type_id"`
	Year        int       `json:"year"`
	DeltaDays   float64   `json:"delta_days"`
	Notes       string    `json:"notes"`
}

type ApplyJointLeaveInput struct {
	HolidayID           uuid.UUID   `json:"holiday_id"`
	ExcludedEmployeeIDs []uuid.UUID `json:"excluded_employee_ids"`
	Notes               string      `json:"notes"`
}

type JointLeaveResult struct {
	HolidayID     uuid.UUID `json:"holiday_id"`
	HolidayDate   string    `json:"holiday_date"`
	HolidayName   string    `json:"holiday_name"`
	DeductedCount int       `json:"deducted_count"`
	SkippedCount  int       `json:"skipped_count"`
}

type YearEndResult struct {
	ExpiredYear     int `json:"expired_year"`
	ExpiredBalances int `json:"expired_balances"`
	NewYear         int `json:"new_year"`
	AccruedBalances int `json:"accrued_balances"`
}

type ApprovalStep struct {
	ID                   uuid.UUID  `json:"id"`
	RequestType          string     `json:"request_type"`
	RequestID            uuid.UUID  `json:"request_id"`
	StepOrder            int        `json:"step_order"`
	ApproverRole         string     `json:"approver_role"`
	AssignedApproverID   *uuid.UUID `json:"assigned_approver_id,omitempty"`
	AssignedApproverName string     `json:"assigned_approver_name,omitempty"`
	OriginalApproverID   *uuid.UUID `json:"original_approver_id,omitempty"`
	OriginalApproverName string     `json:"original_approver_name,omitempty"`
	ActedByUserID        *uuid.UUID `json:"acted_by_user_id,omitempty"`
	ActedByName          string     `json:"acted_by_name,omitempty"`
	IsDelegated          bool       `json:"is_delegated"`
	IsEscalated          bool       `json:"is_escalated"`
	Decision             string     `json:"decision"`
	Notes                string     `json:"notes"`
	SLADueAt             *time.Time `json:"sla_due_at,omitempty"`
	ActedAt              *time.Time `json:"acted_at,omitempty"`
	CreatedAt            time.Time  `json:"created_at"`
}

type LeaveRequest struct {
	ID                 uuid.UUID      `json:"id"`
	EmployeeID         uuid.UUID      `json:"employee_id"`
	EmployeeCode       string         `json:"employee_code"`
	EmployeeName       string         `json:"employee_name"`
	DepartmentName     string         `json:"department_name,omitempty"`
	LeaveTypeID        uuid.UUID      `json:"leave_type_id"`
	LeaveTypeCode      string         `json:"leave_type_code"`
	LeaveTypeName      string         `json:"leave_type_name"`
	AttendanceStatus   string         `json:"attendance_status"`
	DeductsAnnual      bool           `json:"deducts_annual_balance"`
	IsPaid             bool           `json:"is_paid"`
	StartDate          string         `json:"start_date"`
	EndDate            string         `json:"end_date"`
	DayPortion         string         `json:"day_portion"`
	TotalWorkingDays   float64        `json:"total_working_days"`
	Reason             string         `json:"reason"`
	HasAttachment      bool           `json:"has_attachment"`
	AttachmentKey      *string        `json:"-"`
	AttachmentName     string         `json:"attachment_name,omitempty"`
	Status             string         `json:"status"`
	ParentRequestID    *uuid.UUID     `json:"parent_request_id,omitempty"`
	CancellationReason string         `json:"cancellation_reason,omitempty"`
	Steps              []ApprovalStep `json:"steps,omitempty"`
	CreatedAt          time.Time      `json:"created_at"`
	UpdatedAt          time.Time      `json:"updated_at"`
}

type LeaveRequestInput struct {
	LeaveTypeID uuid.UUID `json:"leave_type_id"`
	StartDate   string    `json:"start_date"`
	EndDate     string    `json:"end_date"`
	DayPortion  string    `json:"day_portion"`
	Reason      string    `json:"reason"`
}

type LeaveRequestFilter struct {
	Year        int
	Status      string
	LeaveTypeID *uuid.UUID
	EmployeeID  *uuid.UUID
	Search      string
}

type DecisionInput struct {
	Decision string `json:"decision"` // APPROVED | REJECTED
	Notes    string `json:"notes"`
}

type CancelInput struct {
	Reason string `json:"reason"`
}

type ApprovalDelegation struct {
	ID                  uuid.UUID  `json:"id"`
	DelegatorEmployeeID uuid.UUID  `json:"delegator_employee_id"`
	DelegatorCode       string     `json:"delegator_code"`
	DelegatorName       string     `json:"delegator_name"`
	DelegateeEmployeeID uuid.UUID  `json:"delegatee_employee_id"`
	DelegateeCode       string     `json:"delegatee_code"`
	DelegateeName       string     `json:"delegatee_name"`
	DelegateeUserID     *uuid.UUID `json:"-"`
	DelegateeEmail      string     `json:"-"`
	StartDate           string     `json:"start_date"`
	EndDate             string     `json:"end_date"`
	Reason              string     `json:"reason"`
	IsActive            bool       `json:"is_active"`
	CreatedAt           time.Time  `json:"created_at"`
}

type DelegationInput struct {
	DelegatorEmployeeID *uuid.UUID `json:"delegator_employee_id,omitempty"`
	DelegateeEmployeeID uuid.UUID  `json:"delegatee_employee_id"`
	StartDate           string     `json:"start_date"`
	EndDate             string     `json:"end_date"`
	Reason              string     `json:"reason"`
}

type InboxItem struct {
	RequestType       string     `json:"request_type"` // LEAVE | LEAVE_CANCEL | ATTENDANCE_CORRECTION | OVERTIME
	RequestID         uuid.UUID  `json:"request_id"`
	EmployeeID        uuid.UUID  `json:"employee_id"`
	EmployeeCode      string     `json:"employee_code"`
	EmployeeName      string     `json:"employee_name"`
	DepartmentName    string     `json:"department_name,omitempty"`
	Title             string     `json:"title"`
	Subtitle          string     `json:"subtitle"`
	DateSummary       string     `json:"date_summary"`
	Reason            string     `json:"reason"`
	OriginalReason    string     `json:"original_reason,omitempty"`
	ManagerNotes      string     `json:"manager_notes,omitempty"`
	DayPortion        string     `json:"day_portion,omitempty"`
	TotalWorkingDays  float64    `json:"total_working_days,omitempty"`
	IsPaid            *bool      `json:"is_paid,omitempty"`
	RequestedCheckIn  *time.Time `json:"requested_check_in,omitempty"`
	RequestedCheckOut *time.Time `json:"requested_check_out,omitempty"`
	PlannedStartAt    *time.Time `json:"planned_start_at,omitempty"`
	PlannedEndAt      *time.Time `json:"planned_end_at,omitempty"`
	PlannedMinutes    int        `json:"planned_minutes,omitempty"`
	MultiplierHours   float64    `json:"multiplier_hours,omitempty"`
	ExceedsLimit      bool       `json:"exceeds_limit,omitempty"`
	Status            string     `json:"status"`
	ApproverRole      string     `json:"approver_role"`
	IsDelegated       bool       `json:"is_delegated"`
	DelegatedFromName string     `json:"delegated_from_name,omitempty"`
	IsEscalated       bool       `json:"is_escalated"`
	SLADueAt          *time.Time `json:"sla_due_at,omitempty"`
	HasAttachment     bool       `json:"has_attachment"`
	CreatedAt         time.Time  `json:"created_at"`
}

type InboxCounts struct {
	Total       int `json:"total"`
	Leave       int `json:"leave"`
	LeaveCancel int `json:"leave_cancel"`
	Correction  int `json:"correction"`
	Overtime    int `json:"overtime"`
}

type InboxResponse struct {
	Counts InboxCounts `json:"counts"`
	Items  []InboxItem `json:"items"`
}

type CalendarEvent struct {
	RequestID         uuid.UUID `json:"request_id"`
	EmployeeID        uuid.UUID `json:"employee_id"`
	EmployeeCode      string    `json:"employee_code"`
	EmployeeName      string    `json:"employee_name"`
	DepartmentName    string    `json:"department_name,omitempty"`
	LeaveTypeCode     string    `json:"leave_type_code"`
	LeaveTypeName     string    `json:"leave_type_name"`
	AttendanceStatus  string    `json:"attendance_status"`
	CountCalendarDays bool      `json:"count_calendar_days"`
	StartDate         string    `json:"start_date"`
	EndDate           string    `json:"end_date"`
	DayPortion        string    `json:"day_portion"`
	TotalWorkingDays  float64   `json:"total_working_days"`
	Status            string    `json:"status"`
}

type CalendarHoliday struct {
	ID                 uuid.UUID `json:"id"`
	HolidayDate        string    `json:"holiday_date"`
	Name               string    `json:"name"`
	HolidayType        string    `json:"holiday_type"`
	DeductsAnnualLeave bool      `json:"deducts_annual_leave"`
}

type CalendarResponse struct {
	Year     int               `json:"year"`
	Month    int               `json:"month"`
	From     string            `json:"from"`
	To       string            `json:"to"`
	Holidays []CalendarHoliday `json:"holidays"`
	Events   []CalendarEvent   `json:"events"`
}

type LeaveReportFilter struct {
	Year         int
	DepartmentID *uuid.UUID
	Search       string
}

type LeaveReportRow struct {
	EmployeeID     uuid.UUID  `json:"employee_id"`
	BalanceID      *uuid.UUID `json:"balance_id,omitempty"`
	EmployeeCode   string     `json:"employee_code"`
	FullName       string     `json:"full_name"`
	DepartmentName string     `json:"department_name"`
	PositionTitle  string     `json:"position_title"`
	AnnualEntitled float64    `json:"annual_entitled"`
	AnnualUsed     float64    `json:"annual_used"`
	AnnualPending  float64    `json:"annual_pending"`
	AnnualExpired  float64    `json:"annual_expired"`
	AnnualRemain   float64    `json:"annual_remaining"`
	SickDays       float64    `json:"sick_days"`
	SpecialDays    float64    `json:"special_days"`
	UnpaidDays     float64    `json:"unpaid_days"`
	TotalRequests  int        `json:"total_requests"`
}

type LeaveReportResult struct {
	Year int              `json:"year"`
	Rows []LeaveReportRow `json:"rows"`
}

type HolidaySummary struct {
	ID                 uuid.UUID
	HolidayDate        string
	Name               string
	HolidayType        string
	DeductsAnnualLeave bool
}

type EscalatedStepNotice struct {
	RequestID     uuid.UUID
	EmployeeName  string
	LeaveTypeName string
	StartDate     string
	EndDate       string
	ManagerEmail  string
	ManagerName   string
}

type ReminderStepNotice struct {
	RequestID     uuid.UUID
	EmployeeName  string
	LeaveTypeName string
	StartDate     string
	EndDate       string
	ApproverEmail string
	ApproverName  string
	SLADueAt      time.Time
}

type HRRecipient struct {
	UserID   uuid.UUID
	Email    string
	FullName string
}

// --- Pure Domain Helpers ---

func Round2(v float64) float64 {
	return math.Round(v*100) / 100
}

func ISOWeekday(wd time.Weekday) int16 {
	if wd == time.Sunday {
		return 7
	}
	return int16(wd)
}

func IsWorkDay(workDays []int16, wd time.Weekday) bool {
	if len(workDays) == 0 {
		workDays = []int16{1, 2, 3, 4, 5}
	}
	iso := ISOWeekday(wd)
	for _, d := range workDays {
		if d == iso {
			return true
		}
	}
	return false
}

// CalculateLeaveDays menghitung durasi cuti (hari kerja atau kalender) serta daftar tanggal YYYY-MM-DD
// yang perlu disinkronkan ke attendance_records.
func CalculateLeaveDays(start, end time.Time, dayPortion string, countCalendar bool, workDays []int16, holidays map[string]bool) (float64, []string) {
	if end.Before(start) {
		return 0, nil
	}
	var dates []string
	for cur := start; !cur.After(end); cur = cur.AddDate(0, 0, 1) {
		ds := cur.Format("2006-01-02")
		if countCalendar {
			dates = append(dates, ds)
			continue
		}
		if IsWorkDay(workDays, cur.Weekday()) && !holidays[ds] {
			dates = append(dates, ds)
		}
	}
	if len(dates) == 0 {
		return 0, nil
	}
	if dayPortion == DayPortionHalfAM || dayPortion == DayPortionHalfPM {
		return 0.5, dates[:1]
	}
	return float64(len(dates)), dates
}

// ComputeSLADueAt menghitung tenggat SLA dengan menambahkan workingHours (default 48 jam = 2 hari kerja penuh)
// sambil melewati akhir pekan dan hari libur nasional.
func ComputeSLADueAt(from time.Time, workingHours int, workDays []int16, holidays map[string]bool) time.Time {
	if workingHours <= 0 {
		return from
	}
	days := (workingHours + 23) / 24
	cur := from
	added := 0
	for added < days {
		cur = cur.AddDate(0, 0, 1)
		ds := cur.Format("2006-01-02")
		if IsWorkDay(workDays, cur.Weekday()) && !holidays[ds] {
			added++
		}
	}
	return cur
}

// MonthsOfService menghitung bulan masa kerja penuh antara joinDate dan refDate.
func MonthsOfService(joinDate, refDate time.Time) int {
	if refDate.Before(joinDate) {
		return 0
	}
	months := (refDate.Year()-joinDate.Year())*12 + int(refDate.Month()-joinDate.Month())
	if refDate.Day() < joinDate.Day() {
		months--
	}
	if months < 0 {
		return 0
	}
	return months
}

// ComputeAnnualEntitlement menghitung hak cuti tahunan karyawan pada tahun tertentu.
// Mengikuti aturan UU Ketenagakerjaan (aktif penuh setelah minTenureMonths, default 12 bulan)
// dengan opsi prorata bulanan (1 hari/bulan) bila perusahaan mengaktifkan prorataEnabled.
func ComputeAnnualEntitlement(joinDate time.Time, year int, defaultQuota float64, minTenureMonths int, prorataEnabled bool, asOf time.Time) float64 {
	if defaultQuota <= 0 {
		return 0
	}
	yearEnd := time.Date(year, 12, 31, 0, 0, 0, 0, time.UTC)
	if joinDate.After(yearEnd) {
		return 0
	}
	// Tentukan tanggal acuan masa kerja: tahun berjalan -> asOf; tahun lampau -> 31 Des tahun tsb; tahun depan -> 1 Jan tahun tsb.
	ref := asOf
	if year < asOf.Year() {
		ref = yearEnd
	} else if year > asOf.Year() {
		ref = time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC)
	}
	tenure := MonthsOfService(joinDate, ref)
	if !prorataEnabled {
		if tenure < minTenureMonths {
			return 0
		}
		return Round2(defaultQuota)
	}
	// Mode prorata: syarat minimum (mis. lulus probation 3 bulan) terpenuhi;
	// bila bergabung di tahun berjalan, prorata berdasarkan sisa bulan aktif tahun tersebut.
	if tenure < minTenureMonths {
		return 0
	}
	if joinDate.Year() < year {
		return Round2(defaultQuota)
	}
	activeMonths := 12 - int(joinDate.Month()) + 1
	if joinDate.Day() > 15 && activeMonths > 1 {
		activeMonths--
	}
	if activeMonths > 12 {
		activeMonths = 12
	}
	if activeMonths < 0 {
		activeMonths = 0
	}
	return math.Floor(defaultQuota * float64(activeMonths) / 12.0)
}

// DetectDocumentMime memeriksa magic bytes dokumen lampiran (PDF, JPEG, PNG).
func DetectDocumentMime(data []byte) (string, bool) {
	if len(data) < 4 {
		return "", false
	}
	if bytes.HasPrefix(data, []byte("%PDF-")) {
		return "application/pdf", true
	}
	sniff := http.DetectContentType(data)
	if sniff != "image/jpeg" && sniff != "image/png" {
		return "", false
	}
	if _, _, err := image.DecodeConfig(bytes.NewReader(data)); err != nil {
		return "", false
	}
	return sniff, true
}

// --- Input Validations ---

func ValidateLeaveTypeInput(in *LeaveTypeInput, isCreate bool) []httpx.Detail {
	var d []httpx.Detail
	in.Code = strings.ToUpper(strings.TrimSpace(in.Code))
	in.Name = strings.TrimSpace(in.Name)
	in.Description = strings.TrimSpace(in.Description)
	in.AttendanceStatus = strings.ToUpper(strings.TrimSpace(in.AttendanceStatus))
	if in.AttendanceStatus == "" {
		in.AttendanceStatus = AttStatusLeave
	}

	if isCreate && !leaveCodeRE.MatchString(in.Code) {
		d = append(d, httpx.Detail{Field: "code", Issue: "Kode jenis cuti harus 2–30 karakter huruf kapital, angka, atau garis bawah"})
	}
	if utf8.RuneCountInString(in.Name) < 2 || utf8.RuneCountInString(in.Name) > 100 {
		d = append(d, httpx.Detail{Field: "name", Issue: "Nama jenis cuti harus 2–100 karakter"})
	}
	if utf8.RuneCountInString(in.Description) > 500 {
		d = append(d, httpx.Detail{Field: "description", Issue: "Deskripsi maksimal 500 karakter"})
	}
	if in.DefaultAnnualQuota < 0 || in.DefaultAnnualQuota > 365 {
		d = append(d, httpx.Detail{Field: "default_annual_quota", Issue: "Kuota default harus antara 0 hingga 365 hari"})
	}
	if in.AttachmentAfterDays < 0 || in.AttachmentAfterDays > 60 {
		d = append(d, httpx.Detail{Field: "attachment_after_days", Issue: "Ambang hari lampiran harus antara 0 hingga 60 hari"})
	}
	if in.MinTenureMonths < 0 || in.MinTenureMonths > 120 {
		d = append(d, httpx.Detail{Field: "min_tenure_months", Issue: "Masa kerja minimum harus antara 0 hingga 120 bulan"})
	}
	if in.AttendanceStatus != AttStatusLeave && in.AttendanceStatus != AttStatusSick && in.AttendanceStatus != AttStatusPermit {
		d = append(d, httpx.Detail{Field: "attendance_status", Issue: "Status sinkronisasi absensi harus LEAVE, SICK, atau PERMIT"})
	}
	return d
}

func ValidateLeaveRequestInput(in *LeaveRequestInput) (time.Time, time.Time, []httpx.Detail) {
	var d []httpx.Detail
	in.StartDate = strings.TrimSpace(in.StartDate)
	in.EndDate = strings.TrimSpace(in.EndDate)
	in.DayPortion = strings.ToUpper(strings.TrimSpace(in.DayPortion))
	if in.DayPortion == "" {
		in.DayPortion = DayPortionFull
	}
	in.Reason = strings.TrimSpace(in.Reason)

	if in.LeaveTypeID == uuid.Nil {
		d = append(d, httpx.Detail{Field: "leave_type_id", Issue: "Jenis cuti wajib dipilih"})
	}
	st, err1 := time.Parse("2006-01-02", in.StartDate)
	if err1 != nil {
		d = append(d, httpx.Detail{Field: "start_date", Issue: "Format tanggal mulai harus YYYY-MM-DD"})
	}
	en, err2 := time.Parse("2006-01-02", in.EndDate)
	if err2 != nil {
		d = append(d, httpx.Detail{Field: "end_date", Issue: "Format tanggal selesai harus YYYY-MM-DD"})
	}
	if err1 == nil && err2 == nil {
		if en.Before(st) {
			d = append(d, httpx.Detail{Field: "end_date", Issue: "Tanggal selesai harus sama atau setelah tanggal mulai"})
		}
		if en.Sub(st) > 180*24*time.Hour {
			d = append(d, httpx.Detail{Field: "end_date", Issue: "Rentang satu pengajuan maksimal 180 hari kalender"})
		}
	}
	if in.DayPortion != DayPortionFull && in.DayPortion != DayPortionHalfAM && in.DayPortion != DayPortionHalfPM {
		d = append(d, httpx.Detail{Field: "day_portion", Issue: "Pilih FULL, HALF_AM, atau HALF_PM"})
	} else if in.DayPortion != DayPortionFull && err1 == nil && err2 == nil && !st.Equal(en) {
		d = append(d, httpx.Detail{Field: "day_portion", Issue: "Cuti setengah hari hanya berlaku untuk 1 tanggal yang sama"})
	}
	if utf8.RuneCountInString(in.Reason) < 5 || utf8.RuneCountInString(in.Reason) > 1000 {
		d = append(d, httpx.Detail{Field: "reason", Issue: "Alasan pengajuan harus 5–1000 karakter"})
	}
	return st, en, d
}

func ValidateDecisionInput(in *DecisionInput) []httpx.Detail {
	var d []httpx.Detail
	in.Decision = strings.ToUpper(strings.TrimSpace(in.Decision))
	in.Notes = strings.TrimSpace(in.Notes)
	if in.Decision != StepApproved && in.Decision != StepRejected {
		d = append(d, httpx.Detail{Field: "decision", Issue: "Keputusan harus APPROVED atau REJECTED"})
	}
	if in.Decision == StepRejected && utf8.RuneCountInString(in.Notes) < 3 {
		d = append(d, httpx.Detail{Field: "notes", Issue: "Alasan penolakan wajib diisi minimal 3 karakter"})
	}
	if utf8.RuneCountInString(in.Notes) > 500 {
		d = append(d, httpx.Detail{Field: "notes", Issue: "Catatan maksimal 500 karakter"})
	}
	return d
}

func ValidateDelegationInput(in *DelegationInput) (time.Time, time.Time, []httpx.Detail) {
	var d []httpx.Detail
	in.StartDate = strings.TrimSpace(in.StartDate)
	in.EndDate = strings.TrimSpace(in.EndDate)
	in.Reason = strings.TrimSpace(in.Reason)

	if in.DelegateeEmployeeID == uuid.Nil {
		d = append(d, httpx.Detail{Field: "delegatee_employee_id", Issue: "Penerima delegasi wajib dipilih"})
	}
	st, err1 := time.Parse("2006-01-02", in.StartDate)
	if err1 != nil {
		d = append(d, httpx.Detail{Field: "start_date", Issue: "Format tanggal mulai harus YYYY-MM-DD"})
	}
	en, err2 := time.Parse("2006-01-02", in.EndDate)
	if err2 != nil {
		d = append(d, httpx.Detail{Field: "end_date", Issue: "Format tanggal selesai harus YYYY-MM-DD"})
	}
	if err1 == nil && err2 == nil && en.Before(st) {
		d = append(d, httpx.Detail{Field: "end_date", Issue: "Tanggal selesai delegasi harus sama atau setelah tanggal mulai"})
	}
	if utf8.RuneCountInString(in.Reason) > 300 {
		d = append(d, httpx.Detail{Field: "reason", Issue: "Alasan delegasi maksimal 300 karakter"})
	}
	return st, en, d
}
