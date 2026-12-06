package domain

import (
	"bytes"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"hris/internal/httpx"
)

const (
	WorkModeOffice = "OFFICE"
	WorkModeField  = "FIELD"
	WorkModeWFH    = "WFH"

	StatusPresent    = "PRESENT"
	StatusLate       = "LATE"
	StatusIncomplete = "INCOMPLETE"
	StatusAbsent     = "ABSENT"
	StatusLeave      = "LEAVE"
	StatusSick       = "SICK"
	StatusPermit     = "PERMIT"
	StatusHoliday    = "HOLIDAY"

	ReqPending   = "PENDING"
	ReqApproved  = "APPROVED"
	ReqRejected  = "REJECTED"
	ReqCancelled = "CANCELLED"

	DayTypeWorkday       = "WORKDAY"
	DayTypeRestOrHoliday = "REST_OR_HOLIDAY"

	HolidayNational   = "NATIONAL"
	HolidayJointLeave = "JOINT_LEAVE"
	HolidayCompany    = "COMPANY"

	// PP No. 35 Tahun 2021 batas pengingat lembur: 4 jam/hari dan 18 jam/minggu.
	OvertimeDailyLimitMinutes  = 4 * 60
	OvertimeWeeklyLimitMinutes = 18 * 60

	// Batas akurasi GPS (meter): di atas ambang ini dianggap akurasi rendah & ditandai untuk tinjauan HR.
	LowGPSAccuracyThresholdM = 150.0

	MaxUploadBytes = 5 << 20 // 5 MB
)

type WorkSchedule struct {
	ID                   uuid.UUID `json:"id"`
	Name                 string    `json:"name"`
	WorkDays             []int16   `json:"work_days"`
	StartTime            string    `json:"start_time"` // HH:MM
	EndTime              string    `json:"end_time"`   // HH:MM
	BreakMinutes         int       `json:"break_minutes"`
	LateToleranceMinutes int       `json:"late_tolerance_minutes"`
	IsDefault            bool      `json:"is_default"`
	IsActive             bool      `json:"is_active"`
	CreatedAt            time.Time `json:"created_at"`
	UpdatedAt            time.Time `json:"updated_at"`
}

type ScheduleInput struct {
	Name                 string  `json:"name"`
	WorkDays             []int16 `json:"work_days"`
	StartTime            string  `json:"start_time"`
	EndTime              string  `json:"end_time"`
	BreakMinutes         int     `json:"break_minutes"`
	LateToleranceMinutes int     `json:"late_tolerance_minutes"`
	IsDefault            bool    `json:"is_default"`
	IsActive             *bool   `json:"is_active,omitempty"`
}

type Holiday struct {
	ID                 uuid.UUID `json:"id"`
	HolidayDate        string    `json:"holiday_date"` // YYYY-MM-DD
	Name               string    `json:"name"`
	HolidayType        string    `json:"holiday_type"`
	DeductsAnnualLeave bool      `json:"deducts_annual_leave"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
}

type HolidayInput struct {
	HolidayDate        string `json:"holiday_date"`
	Name               string `json:"name"`
	HolidayType        string `json:"holiday_type"`
	DeductsAnnualLeave bool   `json:"deducts_annual_leave"`
}

type OfficeSummary struct {
	ID                   uuid.UUID `json:"id"`
	Code                 string    `json:"code"`
	Name                 string    `json:"name"`
	Address              string    `json:"address"`
	Latitude             float64   `json:"latitude"`
	Longitude            float64   `json:"longitude"`
	GeofenceRadiusMeters int       `json:"geofence_radius_meters"`
	Timezone             string    `json:"timezone"`
}

// EmployeeContext memuat konteks karyawan aktif beserta penempatan kantor untuk kalkulasi geofence & timezone.
type EmployeeContext struct {
	EmployeeID   uuid.UUID
	UserID       *uuid.UUID
	EmployeeCode string
	FullName     string
	Status       string
	Office       *OfficeSummary
}

type AttendanceRecord struct {
	ID                  uuid.UUID  `json:"id"`
	EmployeeID          uuid.UUID  `json:"employee_id"`
	EmployeeCode        string     `json:"employee_code"`
	EmployeeName        string     `json:"employee_name"`
	DepartmentName      *string    `json:"department_name,omitempty"`
	AttendanceDate      string     `json:"attendance_date"`
	WorkScheduleID      *uuid.UUID `json:"work_schedule_id,omitempty"`
	WorkScheduleName    *string    `json:"work_schedule_name,omitempty"`
	WorkMode            string     `json:"work_mode"`
	CheckInAt           *time.Time `json:"check_in_at"`
	CheckInLat          *float64   `json:"check_in_lat,omitempty"`
	CheckInLng          *float64   `json:"check_in_lng,omitempty"`
	CheckInAccuracyM    *float64   `json:"check_in_accuracy_m,omitempty"`
	HasCheckInSelfie    bool       `json:"has_check_in_selfie"`
	CheckInSelfieKey    *string    `json:"-"`
	CheckInNotes        string     `json:"check_in_notes"`
	CheckOutAt          *time.Time `json:"check_out_at"`
	CheckOutLat         *float64   `json:"check_out_lat,omitempty"`
	CheckOutLng         *float64   `json:"check_out_lng,omitempty"`
	CheckOutAccuracyM   *float64   `json:"check_out_accuracy_m,omitempty"`
	HasCheckOutSelfie   bool       `json:"has_check_out_selfie"`
	CheckOutSelfieKey   *string    `json:"-"`
	CheckOutNotes       string     `json:"check_out_notes"`
	OfficeLocationID    *uuid.UUID `json:"office_location_id,omitempty"`
	OfficeLocationName  *string    `json:"office_location_name,omitempty"`
	DistanceMeters      *float64   `json:"distance_meters,omitempty"`
	IsOutsideGeofence   bool       `json:"is_outside_geofence"`
	RequiresReview      bool       `json:"requires_review"`
	ReviewedBy          *uuid.UUID `json:"reviewed_by,omitempty"`
	ReviewedAt          *time.Time `json:"reviewed_at,omitempty"`
	ReviewNotes         string     `json:"review_notes"`
	LateMinutes         int        `json:"late_minutes"`
	WorkDurationMinutes int        `json:"work_duration_minutes"`
	Status              string     `json:"status"`
	ClientIP            string     `json:"client_ip,omitempty"`
	UserAgent           string     `json:"-"`
	CreatedAt           time.Time  `json:"created_at"`
	UpdatedAt           time.Time  `json:"updated_at"`
}

type TodayStatus struct {
	AttendanceDate string            `json:"attendance_date"`
	ServerTime     time.Time         `json:"server_time"`
	Timezone       string            `json:"timezone"`
	IsWorkday      bool              `json:"is_workday"`
	Holiday        *Holiday          `json:"holiday,omitempty"`
	Schedule       *WorkSchedule     `json:"schedule,omitempty"`
	Office         *OfficeSummary    `json:"office,omitempty"`
	Record         *AttendanceRecord `json:"record,omitempty"`
}

type CheckInInput struct {
	WorkMode          string   `json:"work_mode"`
	Latitude          *float64 `json:"latitude"`
	Longitude         *float64 `json:"longitude"`
	GPSAccuracyMeters *float64 `json:"gps_accuracy_meters"`
	Notes             string   `json:"notes"`
}

type CheckOutInput struct {
	Latitude          *float64 `json:"latitude"`
	Longitude         *float64 `json:"longitude"`
	GPSAccuracyMeters *float64 `json:"gps_accuracy_meters"`
	Notes             string   `json:"notes"`
}

type ReviewInput struct {
	Notes string `json:"notes"`
}

type AttendanceCorrection struct {
	ID                 uuid.UUID  `json:"id"`
	EmployeeID         uuid.UUID  `json:"employee_id"`
	EmployeeCode       string     `json:"employee_code"`
	EmployeeName       string     `json:"employee_name"`
	DepartmentName     *string    `json:"department_name,omitempty"`
	AttendanceRecordID *uuid.UUID `json:"attendance_record_id,omitempty"`
	AttendanceDate     string     `json:"attendance_date"`
	RequestedCheckIn   *time.Time `json:"requested_check_in,omitempty"`
	RequestedCheckOut  *time.Time `json:"requested_check_out,omitempty"`
	Reason             string     `json:"reason"`
	HasAttachment      bool       `json:"has_attachment"`
	AttachmentKey      *string    `json:"-"`
	AttachmentName     string     `json:"attachment_name,omitempty"`
	Status             string     `json:"status"`
	DecidedBy          *uuid.UUID `json:"decided_by,omitempty"`
	DecidedByName      *string    `json:"decided_by_name,omitempty"`
	DecisionNotes      string     `json:"decision_notes"`
	DecidedAt          *time.Time `json:"decided_at,omitempty"`
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`
}

type CorrectionInput struct {
	AttendanceDate    string     `json:"attendance_date"`
	RequestedCheckIn  *time.Time `json:"requested_check_in"`
	RequestedCheckOut *time.Time `json:"requested_check_out"`
	Reason            string     `json:"reason"`
}

type OvertimeRequest struct {
	ID                        uuid.UUID  `json:"id"`
	EmployeeID                uuid.UUID  `json:"employee_id"`
	EmployeeCode              string     `json:"employee_code"`
	EmployeeName              string     `json:"employee_name"`
	DepartmentName            *string    `json:"department_name,omitempty"`
	OvertimeDate              string     `json:"overtime_date"`
	DayType                   string     `json:"day_type"`
	PlannedStartAt            time.Time  `json:"planned_start_at"`
	PlannedEndAt              time.Time  `json:"planned_end_at"`
	PlannedMinutes            int        `json:"planned_minutes"`
	ApprovedMinutes           int        `json:"approved_minutes"`
	CalculatedMultiplierHours float64    `json:"calculated_multiplier_hours"`
	ExceedsDailyLimit         bool       `json:"exceeds_daily_limit"`
	ExceedsWeeklyLimit        bool       `json:"exceeds_weekly_limit"`
	Reason                    string     `json:"reason"`
	Status                    string     `json:"status"`
	DecidedBy                 *uuid.UUID `json:"decided_by,omitempty"`
	DecidedByName             *string    `json:"decided_by_name,omitempty"`
	DecisionNotes             string     `json:"decision_notes"`
	DecidedAt                 *time.Time `json:"decided_at,omitempty"`
	CreatedAt                 time.Time  `json:"created_at"`
	UpdatedAt                 time.Time  `json:"updated_at"`
}

type OvertimeInput struct {
	OvertimeDate   string    `json:"overtime_date"`
	PlannedStartAt time.Time `json:"planned_start_at"`
	PlannedEndAt   time.Time `json:"planned_end_at"`
	Reason         string    `json:"reason"`
}

type DecisionInput struct {
	Decision        string `json:"decision"`         // APPROVED | REJECTED
	Notes           string `json:"notes"`            // wajib saat REJECTED
	ApprovedMinutes *int   `json:"approved_minutes"` // opsional untuk lembur; default planned_minutes
}

type RecordFilter struct {
	From           string
	To             string
	EmployeeID     *uuid.UUID
	DepartmentID   *uuid.UUID
	Status         string
	WorkMode       string
	RequiresReview *bool
	Search         string
}

type CorrectionFilter struct {
	Status     string
	From       string
	To         string
	EmployeeID *uuid.UUID
}

type OvertimeFilter struct {
	Status     string
	From       string
	To         string
	EmployeeID *uuid.UUID
}

type RecapFilter struct {
	From         string
	To           string
	DepartmentID *uuid.UUID
	Search       string
}

type RecapRow struct {
	EmployeeID              uuid.UUID `json:"employee_id"`
	EmployeeCode            string    `json:"employee_code"`
	FullName                string    `json:"full_name"`
	DepartmentName          string    `json:"department_name"`
	PositionTitle           string    `json:"position_title"`
	OfficeLocationName      string    `json:"office_location_name"`
	WorkingDays             int       `json:"working_days"`
	PresentDays             int       `json:"present_days"`
	LateDays                int       `json:"late_days"`
	TotalLateMinutes        int       `json:"total_late_minutes"`
	IncompleteDays          int       `json:"incomplete_days"`
	AbsentDays              int       `json:"absent_days"`
	LeaveDays               int       `json:"leave_days"`
	OutsideGeofenceCount    int       `json:"outside_geofence_count"`
	PendingReviewCount      int       `json:"pending_review_count"`
	TotalWorkMinutes        int       `json:"total_work_minutes"`
	OvertimeApprovedMinutes int       `json:"overtime_approved_minutes"`
	OvertimeMultiplierHours float64   `json:"overtime_multiplier_hours"`
}

type RecapResult struct {
	From        string     `json:"from"`
	To          string     `json:"to"`
	WorkingDays int        `json:"working_days"`
	Rows        []RecapRow `json:"rows"`
}

// IncompleteNotice membawa info karyawan yang record absensinya ditandai INCOMPLETE untuk pengiriman email pengingat.
type IncompleteNotice struct {
	RecordID       uuid.UUID
	EmployeeName   string
	Email          string
	AttendanceDate string
}

// HaversineMeters menghitung jarak garis lengkung (meter) antara dua koordinat GPS (WGS84).
func HaversineMeters(lat1, lng1, lat2, lng2 float64) float64 {
	const earthRadiusM = 6371000.0
	rad := math.Pi / 180.0
	dLat := (lat2 - lat1) * rad
	dLng := (lng2 - lng1) * rad
	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1*rad)*math.Cos(lat2*rad)*math.Sin(dLng/2)*math.Sin(dLng/2)
	c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
	return math.Round(earthRadiusM*c*100) / 100
}

// CalculatePP35Multiplier menghitung total jam pengali lembur resmi PP No. 35 Tahun 2021 (pola 5 hari kerja).
// - WORKDAY: jam ke-1 = 1.5x, jam ke-2 dst. = 2.0x.
// - REST_OR_HOLIDAY: jam ke-1 s.d. ke-8 = 2.0x, jam ke-9 = 3.0x, jam ke-10 dst. = 4.0x.
func CalculatePP35Multiplier(dayType string, minutes int) float64 {
	if minutes <= 0 {
		return 0
	}
	hours := float64(minutes) / 60.0
	var total float64
	if dayType == DayTypeRestOrHoliday {
		seg1 := math.Min(hours, 8.0)
		total += seg1 * 2.0
		if hours > 8.0 {
			seg2 := math.Min(hours-8.0, 1.0)
			total += seg2 * 3.0
		}
		if hours > 9.0 {
			seg3 := hours - 9.0
			total += seg3 * 4.0
		}
	} else {
		seg1 := math.Min(hours, 1.0)
		total += seg1 * 1.5
		if hours > 1.0 {
			total += (hours - 1.0) * 2.0
		}
	}
	return math.Round(total*100) / 100
}

// ISOWeekday mengonversi time.Weekday (Sun=0..Sat=6) menjadi ISO 8601 (Mon=1..Sun=7).
func ISOWeekday(w time.Weekday) int16 {
	if w == time.Sunday {
		return 7
	}
	return int16(w)
}

func IsWorkDay(workDays []int16, w time.Weekday) bool {
	iso := ISOWeekday(w)
	for _, d := range workDays {
		if d == iso {
			return true
		}
	}
	return false
}

// DefaultCutoffRange mengembalikan periode cut-off default tgl 21 s.d. tgl 20 yang mencakup `now`.
func DefaultCutoffRange(now time.Time) (string, string) {
	y, m, d := now.Date()
	loc := now.Location()
	if d <= 20 {
		prev := time.Date(y, m-1, 21, 0, 0, 0, 0, loc)
		end := time.Date(y, m, 20, 0, 0, 0, 0, loc)
		return prev.Format("2006-01-02"), end.Format("2006-01-02")
	}
	start := time.Date(y, m, 21, 0, 0, 0, 0, loc)
	next := time.Date(y, m+1, 20, 0, 0, 0, 0, loc)
	return start.Format("2006-01-02"), next.Format("2006-01-02")
}

// CountWorkingDays menghitung jumlah hari kerja inklusif [from, to] berdasarkan workDays dan set hari libur.
func CountWorkingDays(from, to time.Time, workDays []int16, holidays map[string]bool) int {
	if to.Before(from) {
		return 0
	}
	count := 0
	for cur := from; !cur.After(to); cur = cur.AddDate(0, 0, 1) {
		if !IsWorkDay(workDays, cur.Weekday()) {
			continue
		}
		if holidays[cur.Format("2006-01-02")] {
			continue
		}
		count++
	}
	return count
}

func ValidateWorkMode(mode string) bool {
	return mode == WorkModeOffice || mode == WorkModeField || mode == WorkModeWFH
}

func ValidateHolidayType(t string) bool {
	return t == HolidayNational || t == HolidayJointLeave || t == HolidayCompany
}

func ValidateCoords(lat, lng *float64, required bool) []httpx.Detail {
	var d []httpx.Detail
	if lat == nil || lng == nil {
		if required {
			d = append(d, httpx.Detail{Field: "latitude", Issue: "Koordinat GPS wajib dikirim"})
		}
		return d
	}
	if math.IsNaN(*lat) || math.IsInf(*lat, 0) || *lat < -90 || *lat > 90 {
		d = append(d, httpx.Detail{Field: "latitude", Issue: "Latitude harus antara -90 dan 90"})
	}
	if math.IsNaN(*lng) || math.IsInf(*lng, 0) || *lng < -180 || *lng > 180 {
		d = append(d, httpx.Detail{Field: "longitude", Issue: "Longitude harus antara -180 dan 180"})
	}
	return d
}

func ValidateScheduleInput(in *ScheduleInput) []httpx.Detail {
	in.Name = strings.TrimSpace(in.Name)
	in.StartTime = strings.TrimSpace(in.StartTime)
	in.EndTime = strings.TrimSpace(in.EndTime)
	var d []httpx.Detail
	if n := utf8.RuneCountInString(in.Name); n < 3 || n > 100 {
		d = append(d, httpx.Detail{Field: "name", Issue: "Nama jadwal harus 3–100 karakter"})
	}
	if len(in.WorkDays) == 0 || len(in.WorkDays) > 7 {
		d = append(d, httpx.Detail{Field: "work_days", Issue: "Pilih minimal 1 hari kerja (1=Senin s.d. 7=Minggu)"})
	} else {
		seen := make(map[int16]bool, len(in.WorkDays))
		clean := make([]int16, 0, len(in.WorkDays))
		for _, wd := range in.WorkDays {
			if wd < 1 || wd > 7 {
				d = append(d, httpx.Detail{Field: "work_days", Issue: "Hari kerja harus bernilai 1–7 (ISO 8601)"})
				break
			}
			if !seen[wd] {
				seen[wd] = true
				clean = append(clean, wd)
			}
		}
		in.WorkDays = clean
	}
	st, err1 := parseClock(in.StartTime)
	if err1 != nil {
		d = append(d, httpx.Detail{Field: "start_time", Issue: "Format jam masuk harus HH:MM (mis. 08:00)"})
	}
	et, err2 := parseClock(in.EndTime)
	if err2 != nil {
		d = append(d, httpx.Detail{Field: "end_time", Issue: "Format jam pulang harus HH:MM (mis. 17:00)"})
	}
	if err1 == nil && err2 == nil && !et.After(st) {
		d = append(d, httpx.Detail{Field: "end_time", Issue: "Jam pulang harus lebih akhir dari jam masuk"})
	}
	if in.BreakMinutes < 0 || in.BreakMinutes > 240 {
		d = append(d, httpx.Detail{Field: "break_minutes", Issue: "Durasi istirahat harus 0–240 menit"})
	}
	if in.LateToleranceMinutes < 0 || in.LateToleranceMinutes > 180 {
		d = append(d, httpx.Detail{Field: "late_tolerance_minutes", Issue: "Toleransi keterlambatan harus 0–180 menit"})
	}
	return d
}

func parseClock(v string) (time.Time, error) {
	if len(v) == 5 {
		return time.Parse("15:04", v)
	}
	return time.Parse("15:04:05", v)
}

func ValidateHolidayInput(in *HolidayInput) []httpx.Detail {
	in.Name = strings.TrimSpace(in.Name)
	in.HolidayDate = strings.TrimSpace(in.HolidayDate)
	in.HolidayType = strings.ToUpper(strings.TrimSpace(in.HolidayType))
	var d []httpx.Detail
	if _, err := time.Parse("2006-01-02", in.HolidayDate); err != nil {
		d = append(d, httpx.Detail{Field: "holiday_date", Issue: "Format tanggal harus YYYY-MM-DD"})
	}
	if n := utf8.RuneCountInString(in.Name); n < 2 || n > 150 {
		d = append(d, httpx.Detail{Field: "name", Issue: "Nama hari libur harus 2–150 karakter"})
	}
	if !ValidateHolidayType(in.HolidayType) {
		d = append(d, httpx.Detail{Field: "holiday_type", Issue: "Tipe libur harus NATIONAL, JOINT_LEAVE, atau COMPANY"})
	}
	return d
}

// DetectImageMime memverifikasi selfie (hanya JPEG/PNG yang benar-benar bisa di-decode).
func DetectImageMime(data []byte) (string, bool) {
	if len(data) < 4 {
		return "", false
	}
	ct := http.DetectContentType(data)
	switch ct {
	case "image/jpeg", "image/png":
		if _, _, err := image.DecodeConfig(bytes.NewReader(data)); err != nil {
			return "", false
		}
		return ct, true
	default:
		return "", false
	}
}

// DetectAttachmentMime memverifikasi bukti koreksi (PDF/JPEG/PNG).
func DetectAttachmentMime(data []byte) (string, bool) {
	if len(data) < 4 {
		return "", false
	}
	if bytes.HasPrefix(data, []byte("%PDF-")) {
		return "application/pdf", true
	}
	return DetectImageMime(data)
}

func SanitizeName(n string) string {
	n = strings.TrimSpace(n)
	if n == "" {
		return "lampiran"
	}
	var b strings.Builder
	for _, r := range n {
		if r < 32 || r == 127 || r == '/' || r == '\\' || r == '"' || r == ';' {
			b.WriteByte('_')
		} else {
			b.WriteRune(r)
		}
	}
	out := b.String()
	runes := []rune(out)
	if len(runes) > 180 {
		out = string(runes[:180])
	}
	return out
}
