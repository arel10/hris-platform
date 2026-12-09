package domain

import (
	"time"

	"github.com/google/uuid"
)

type LatestPayslipCard struct {
	ID             uuid.UUID `json:"id"`
	PeriodCode     string    `json:"period_code"`
	PeriodName     string    `json:"period_name"`
	PaymentDate    string    `json:"payment_date"`
	NetTakeHomePay int64     `json:"net_take_home_pay"`
}

type UpcomingHoliday struct {
	HolidayDate string `json:"holiday_date"`
	Name        string `json:"name"`
	HolidayType string `json:"holiday_type"`
}

type EmployeeDashboard struct {
	TodayStatus           string             `json:"today_status"` // NOT_CHECKED_IN | CHECKED_IN | CHECKED_OUT | LEAVE | HOLIDAY
	CheckInAt             *time.Time         `json:"check_in_at,omitempty"`
	CheckOutAt            *time.Time         `json:"check_out_at,omitempty"`
	AnnualLeaveRemain     float64            `json:"annual_leave_remaining"`
	ActiveRequests        int                `json:"active_requests"`
	PendingLeaves         int                `json:"pending_leaves"`
	PendingCorrections    int                `json:"pending_corrections"`
	PendingOvertimes      int                `json:"pending_overtimes"`
	MonthPresentDays      int                `json:"month_present_days"`
	MonthLateDays         int                `json:"month_late_days"`
	MonthOvertimeHours    float64            `json:"month_overtime_hours"`
	LatestPayslip         *LatestPayslipCard `json:"latest_payslip,omitempty"`
	UpcomingHolidays      []UpcomingHoliday  `json:"upcoming_holidays"`
}

type TeamMemberToday struct {
	EmployeeID    uuid.UUID  `json:"employee_id"`
	EmployeeCode  string     `json:"employee_code"`
	FullName      string     `json:"full_name"`
	PositionTitle string     `json:"position_title"`
	TodayStatus   string     `json:"today_status"` // PRESENT | LATE | LEAVE | NOT_CHECKED_IN
	WorkMode      string     `json:"work_mode,omitempty"`
	CheckInAt     *time.Time `json:"check_in_at,omitempty"`
}

type ManagerDashboard struct {
	TeamSize           int               `json:"team_size"`
	PresentToday       int               `json:"present_today"`
	LateToday          int               `json:"late_today"`
	OnLeaveToday       int               `json:"on_leave_today"`
	NotCheckedIn       int               `json:"not_checked_in"`
	ActiveDelegation   bool              `json:"active_delegation"`
	PendingLeaves      int               `json:"pending_leaves"`
	PendingCorrections int               `json:"pending_corrections"`
	PendingOvertimes   int               `json:"pending_overtimes"`
	TeamMembers        []TeamMemberToday `json:"team_members"`
}

type DeptHeadcountItem struct {
	DepartmentName string `json:"department_name"`
	ActiveCount    int    `json:"active_count"`
}

type HRDashboard struct {
	ActiveHeadcount     int                 `json:"active_headcount"`
	PermanentCount      int                 `json:"permanent_count"`
	PKWTCount           int                 `json:"pkwt_count"`
	ProbationCount      int                 `json:"probation_count"`
	ExpiringPKWT30d     int                 `json:"expiring_pkwt_30d"`
	ExpiringPKWT60d     int                 `json:"expiring_pkwt_60d"`
	PresentToday        int                 `json:"present_today"`
	AttendanceRatePct   float64             `json:"attendance_rate_pct"`
	PendingAnomalies    int                 `json:"pending_anomalies"`
	PendingHRLeaves     int                 `json:"pending_hr_leaves"`
	ExpiringContracts   []ExpiringContract  `json:"expiring_contracts"`
	DepartmentHeadcount []DeptHeadcountItem `json:"department_headcount"`
}

type PayrollPeriodCard struct {
	ID               uuid.UUID `json:"id"`
	PeriodCode       string    `json:"period_code"`
	Name             string    `json:"name"`
	Status           string    `json:"status"`
	PaymentDate      string    `json:"payment_date"`
	TotalEmployees   int       `json:"total_employees"`
	TotalGross       int64     `json:"total_gross"`
	TotalNet         int64     `json:"total_net"`
	TotalCompanyCost int64     `json:"total_company_cost"`
}

type PayrollTrendPoint struct {
	PeriodCode       string `json:"period_code"`
	PeriodName       string `json:"period_name"`
	Status           string `json:"status"`
	TotalEmployees   int    `json:"total_employees"`
	TotalGross       int64  `json:"total_gross"`
	TotalNet         int64  `json:"total_net"`
	TotalPPh21       int64  `json:"total_pph21"`
	TotalCompanyCost int64  `json:"total_company_cost"`
}

type PayrollDashboard struct {
	ActivePeriod         *PayrollPeriodCard  `json:"active_period,omitempty"`
	AwaitingVerification *PayrollPeriodCard  `json:"awaiting_verification,omitempty"`
	AwaitingApproval     *PayrollPeriodCard  `json:"awaiting_approval,omitempty"`
	AwaitingLock         *PayrollPeriodCard  `json:"awaiting_lock,omitempty"`
	VarianceNetPct       *float64            `json:"variance_net_pct,omitempty"`
	PendingAdjustments   int                 `json:"pending_adjustments"`
	MissingBankCount     int                 `json:"missing_bank_count"`
	MissingSalaryCount   int                 `json:"missing_salary_count"`
	Trend                []PayrollTrendPoint `json:"trend"`
}

type DirectorDashboard struct {
	TurnoverRate12mPct float64 `json:"turnover_rate_12m_pct"`
	OvertimeHoursMonth float64 `json:"overtime_hours_month"`
}

type RecentAuditItem struct {
	ID         uuid.UUID `json:"id"`
	Action     string    `json:"action"`
	EntityType string    `json:"entity_type"`
	Severity   string    `json:"severity"`
	ActorEmail string    `json:"actor_email"`
	CreatedAt  time.Time `json:"created_at"`
}

type AdminDashboard struct {
	TotalUsers             int               `json:"total_users"`
	ActiveUsers            int               `json:"active_users"`
	PendingActivationUsers int               `json:"pending_activation_users"`
	LockedUsers            int               `json:"locked_users"`
	DisabledUsers          int               `json:"disabled_users"`
	TOTPEnabledUsers       int               `json:"totp_enabled_users"`
	TOTPRequiredMissing    int               `json:"totp_required_missing"`
	TotalRoles             int               `json:"total_roles"`
	HighAudit24h           int               `json:"high_audit_24h"`
	RecentHighAudits       []RecentAuditItem `json:"recent_high_audits"`
}

type DashboardResponse struct {
	GeneratedAt time.Time          `json:"generated_at"`
	TodayDate   string             `json:"today_date"`
	Admin       *AdminDashboard    `json:"admin,omitempty"`
	Employee    *EmployeeDashboard `json:"employee,omitempty"`
	Manager     *ManagerDashboard  `json:"manager,omitempty"`
	HR          *HRDashboard       `json:"hr,omitempty"`
	Payroll     *PayrollDashboard  `json:"payroll,omitempty"`
	Director    *DirectorDashboard `json:"director,omitempty"`
}

// --- Laporan HR ---

type HRDeptStat struct {
	DepartmentID   uuid.UUID `json:"department_id"`
	DepartmentName string    `json:"department_name"`
	ActiveCount    int       `json:"active_count"`
	PermanentCount int       `json:"permanent_count"`
	PKWTCount      int       `json:"pkwt_count"`
	LateDaysMonth  int       `json:"late_days_month"`
	LeaveDaysYear  float64   `json:"leave_days_year"`
}

type ExpiringContract struct {
	EmployeeID     uuid.UUID `json:"employee_id"`
	EmployeeCode   string    `json:"employee_code"`
	FullName       string    `json:"full_name"`
	DepartmentName string    `json:"department_name"`
	PositionTitle  string    `json:"position_title"`
	EndDate        string    `json:"end_date"`
	DaysRemaining  int       `json:"days_remaining"`
}

type MonthlyMovementPoint struct {
	Month  string `json:"month"` // YYYY-MM
	Joined int    `json:"joined"`
	Exited int    `json:"exited"`
}

type HRReportResponse struct {
	Year              int                    `json:"year"`
	TotalActive       int                    `json:"total_active"`
	PermanentCount    int                    `json:"permanent_count"`
	PKWTCount         int                    `json:"pkwt_count"`
	JoinedThisYear    int                    `json:"joined_this_year"`
	ExitedThisYear    int                    `json:"exited_this_year"`
	TurnoverRatePct   float64                `json:"turnover_rate_pct"`
	Departments       []HRDeptStat           `json:"departments"`
	ExpiringContracts []ExpiringContract     `json:"expiring_contracts"`
	MonthlyMovement   []MonthlyMovementPoint `json:"monthly_movement"`
}

// --- Laporan Payroll ---

type PayrollDeptStat struct {
	DepartmentName   string `json:"department_name"`
	EmployeeCount    int    `json:"employee_count"`
	TotalGross       int64  `json:"total_gross"`
	TotalNet         int64  `json:"total_net"`
	TotalPPh21       int64  `json:"total_pph21"`
	TotalCompanyCost int64  `json:"total_company_cost"`
}

type MonthlyTaxRow struct {
	PeriodCode    string `json:"period_code"`
	PeriodName    string `json:"period_name"`
	Status        string `json:"status"`
	EmployeeCount int    `json:"employee_count"`
	TotalPPh21    int64  `json:"total_pph21"`
	BPJSEmp       int64  `json:"bpjs_employee"`
	BPJSComp      int64  `json:"bpjs_company"`
}

type PayrollReportResponse struct {
	Year             int                 `json:"year"`
	PeriodCount      int                 `json:"period_count"`
	TotalGross       int64               `json:"total_gross"`
	TotalDeductions  int64               `json:"total_deductions"`
	TotalNet         int64               `json:"total_net"`
	TotalPPh21       int64               `json:"total_pph21"`
	TotalBPJSEmp     int64               `json:"total_bpjs_employee"`
	TotalBPJSComp    int64               `json:"total_bpjs_company"`
	TotalCompanyCost int64               `json:"total_company_cost"`
	Trend            []PayrollTrendPoint `json:"trend"`
	Departments      []PayrollDeptStat   `json:"departments"`
	TaxSummary       []MonthlyTaxRow     `json:"tax_summary"`
}
