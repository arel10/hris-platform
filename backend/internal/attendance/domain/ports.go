package domain

import (
	"context"
	"time"

	"github.com/google/uuid"

	"hris/internal/audit"
	"hris/internal/httpx"
	"hris/internal/rbac"
)

// Repository memisahkan kontrak persistensi Fase 2 dari implementasi PostgreSQL.
type Repository interface {
	WithTx(ctx context.Context, fn func(Repository) error) error
	LogAudit(ctx context.Context, e audit.Entry) error

	// Employee & office context
	GetEmployeeContextByUser(ctx context.Context, userID uuid.UUID) (*EmployeeContext, error)
	GetEmployeeContextByID(ctx context.Context, employeeID uuid.UUID) (*EmployeeContext, error)

	// Schedules & holidays
	ListSchedules(ctx context.Context, activeOnly bool) ([]WorkSchedule, error)
	GetDefaultSchedule(ctx context.Context) (*WorkSchedule, error)
	GetSchedule(ctx context.Context, id uuid.UUID) (*WorkSchedule, error)
	CreateSchedule(ctx context.Context, in ScheduleInput) (*WorkSchedule, error)
	UpdateSchedule(ctx context.Context, id uuid.UUID, in ScheduleInput) (*WorkSchedule, error)

	ListHolidays(ctx context.Context, year int) ([]Holiday, error)
	GetHolidayByDate(ctx context.Context, date string) (*Holiday, error)
	ListHolidayDatesBetween(ctx context.Context, from, to string) (map[string]bool, error)
	CreateHoliday(ctx context.Context, in HolidayInput) (*Holiday, error)
	UpsertSyncedHoliday(ctx context.Context, in HolidayInput, overwrite bool) (string, error)
	DeleteHoliday(ctx context.Context, id uuid.UUID) (*Holiday, error)

	// Attendance records
	GetRecordByEmployeeDate(ctx context.Context, employeeID uuid.UUID, date string) (*AttendanceRecord, error)
	GetRecordByIDScoped(ctx context.Context, scope rbac.ResolvedScope, id uuid.UUID) (*AttendanceRecord, error)
	InsertCheckIn(ctx context.Context, rec *AttendanceRecord) (*AttendanceRecord, error)
	UpdateCheckOut(ctx context.Context, rec *AttendanceRecord) (*AttendanceRecord, error)
	ListRecords(ctx context.Context, scope rbac.ResolvedScope, f RecordFilter, p httpx.PageRequest) ([]AttendanceRecord, int, error)
	MarkReviewed(ctx context.Context, id uuid.UUID, reviewerID uuid.UUID, notes string) (*AttendanceRecord, error)
	MarkIncompleteBefore(ctx context.Context, beforeDate string) ([]IncompleteNotice, error)

	// Attendance corrections
	CreateCorrection(ctx context.Context, c *AttendanceCorrection) (*AttendanceCorrection, error)
	ListCorrections(ctx context.Context, scope rbac.ResolvedScope, f CorrectionFilter, p httpx.PageRequest) ([]AttendanceCorrection, int, error)
	GetCorrectionForDecision(ctx context.Context, scope rbac.ResolvedScope, id uuid.UUID) (*AttendanceCorrection, error)
	GetCorrectionByID(ctx context.Context, id uuid.UUID) (*AttendanceCorrection, error)
	UpdateCorrectionDecision(ctx context.Context, id uuid.UUID, status string, deciderID *uuid.UUID, notes string) (*AttendanceCorrection, error)
	UpsertRecordFromCorrection(ctx context.Context, rec *AttendanceRecord) (*AttendanceRecord, error)

	// Overtime requests (SPL)
	CreateOvertime(ctx context.Context, o *OvertimeRequest) (*OvertimeRequest, error)
	ListOvertime(ctx context.Context, scope rbac.ResolvedScope, f OvertimeFilter, p httpx.PageRequest) ([]OvertimeRequest, int, error)
	GetOvertimeForDecision(ctx context.Context, scope rbac.ResolvedScope, id uuid.UUID) (*OvertimeRequest, error)
	GetOvertimeByID(ctx context.Context, id uuid.UUID) (*OvertimeRequest, error)
	UpdateOvertimeDecision(ctx context.Context, id uuid.UUID, status string, deciderID *uuid.UUID, notes string, approvedMinutes int, multiplierHours float64) (*OvertimeRequest, error)
	ListApprovedOvertimeByEmployeeDate(ctx context.Context, employeeID uuid.UUID, date string) ([]OvertimeRequest, error)
	ReconcileOvertimeMinutes(ctx context.Context, id uuid.UUID, approvedMinutes int, multiplierHours float64) error
	SumEmployeeOvertimeMinutes(ctx context.Context, employeeID uuid.UUID, fromDate, toDate string, excludeID *uuid.UUID) (int, error)

	// Recap
	Recap(ctx context.Context, scope rbac.ResolvedScope, f RecapFilter, workingDays, elapsedWorkingDays int, limit int) ([]RecapRow, error)
	WithAdvisoryLock(ctx context.Context, lockID int64, fn func(context.Context) error) (bool, error)
}

type Clock func() time.Time

// Notifier adalah kontrak minimal pengiriman email pengingat (dipenuhi oleh *mailer.Mailer).
type Notifier interface {
	Send(to, subject, body string) error
}
