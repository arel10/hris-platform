package domain

import (
	"context"
	"time"

	"github.com/google/uuid"

	"hris/internal/audit"
	"hris/internal/httpx"
	"hris/internal/rbac"
)

type Clock func() time.Time

type Notifier interface {
	Send(to, subject, body string) error
}

type Repository interface {
	WithTx(ctx context.Context, fn func(Repository) error) error
	LogAudit(ctx context.Context, e audit.Entry) error
	WithAdvisoryLock(ctx context.Context, lockID int64, fn func(context.Context) error) (bool, error)
	LockEmployeeTx(ctx context.Context, employeeID uuid.UUID) error

	// Konteks karyawan, jadwal kerja, hari libur, & penerima HR
	GetEmployeeContextByUser(ctx context.Context, userID uuid.UUID) (*EmployeeContext, error)
	GetEmployeeContextByID(ctx context.Context, employeeID uuid.UUID) (*EmployeeContext, error)
	ListActiveEmployeesForBalance(ctx context.Context) ([]EmployeeContext, error)
	GetDefaultWorkDays(ctx context.Context) ([]int16, error)
	ListHolidayDatesBetween(ctx context.Context, from, to string) (map[string]bool, error)
	ListHolidaysBetween(ctx context.Context, from, to string) ([]CalendarHoliday, error)
	GetHolidayByID(ctx context.Context, id uuid.UUID) (*HolidaySummary, error)
	ListHRRecipients(ctx context.Context) ([]HRRecipient, error)

	// Master jenis cuti
	ListLeaveTypes(ctx context.Context, includeInactive bool) ([]LeaveType, error)
	GetLeaveTypeByID(ctx context.Context, id uuid.UUID) (*LeaveType, error)
	GetLeaveTypeByCode(ctx context.Context, code string) (*LeaveType, error)
	CreateLeaveType(ctx context.Context, in LeaveTypeInput) (*LeaveType, error)
	UpdateLeaveType(ctx context.Context, id uuid.UUID, in LeaveTypeInput) (*LeaveType, error)

	// Saldo & buku besar mutasi (append-only)
	GetOrCreateBalanceForUpdate(ctx context.Context, employeeID, leaveTypeID uuid.UUID, year int, initialEntitled float64, createdBy *uuid.UUID, notes string) (*LeaveBalance, error)
	GetBalanceByIDScoped(ctx context.Context, scope rbac.ResolvedScope, id uuid.UUID) (*LeaveBalance, error)
	UpdateBalanceTotals(ctx context.Context, id uuid.UUID, entitled, used, pending, expired float64) (*LeaveBalance, error)
	AppendLedger(ctx context.Context, balanceID uuid.UUID, requestID, holidayID *uuid.UUID, entryType string, deltaDays float64, notes string, createdBy *uuid.UUID) (*LeaveLedgerEntry, error)
	HasJointLeaveLedger(ctx context.Context, balanceID, holidayID uuid.UUID) (bool, error)
	HasManualOrAccrualLedger(ctx context.Context, balanceID uuid.UUID) (bool, error)
	ListMissingBalanceEmployees(ctx context.Context, scope rbac.ResolvedScope, employeeID *uuid.UUID, leaveTypeID uuid.UUID, year int) ([]EmployeeContext, error)
	HasPendingBalanceInYear(ctx context.Context, year int) (bool, error)
	ListBalances(ctx context.Context, scope rbac.ResolvedScope, f BalanceFilter) ([]LeaveBalance, error)
	ListLedgerByBalance(ctx context.Context, balanceID uuid.UUID) ([]LeaveLedgerEntry, error)
	ListBalancesToExpire(ctx context.Context, year int) ([]LeaveBalance, error)

	// Pengajuan cuti & approval steps
	HasOverlappingLeave(ctx context.Context, employeeID uuid.UUID, startDate, endDate string, excludeID *uuid.UUID) (bool, error)
	IsEmployeeOnApprovedLeave(ctx context.Context, employeeID uuid.UUID, date string) (bool, error)
	CreateLeaveRequest(ctx context.Context, req *LeaveRequest) (*LeaveRequest, error)
	GetLeaveRequestByID(ctx context.Context, id uuid.UUID) (*LeaveRequest, error)
	GetLeaveRequestByIDForUpdate(ctx context.Context, id uuid.UUID) (*LeaveRequest, error)
	GetLeaveRequestByIDScoped(ctx context.Context, scope rbac.ResolvedScope, actorUserID uuid.UUID, id uuid.UUID) (*LeaveRequest, error)
	ListLeaveRequests(ctx context.Context, scope rbac.ResolvedScope, actorUserID uuid.UUID, f LeaveRequestFilter, p httpx.PageRequest) ([]LeaveRequest, int, error)
	UpdateLeaveRequestStatus(ctx context.Context, id uuid.UUID, status, cancelReason string) (*LeaveRequest, error)
	UpdateLeaveRequestStatusIf(ctx context.Context, id uuid.UUID, expectedStatus, newStatus, cancelReason string) (*LeaveRequest, error)

	CreateApprovalStep(ctx context.Context, step *ApprovalStep) (*ApprovalStep, error)
	ListApprovalSteps(ctx context.Context, requestType string, requestID uuid.UUID) ([]ApprovalStep, error)
	GetPendingStep(ctx context.Context, requestType string, requestID uuid.UUID) (*ApprovalStep, error)
	UpdateApprovalStepDecision(ctx context.Context, stepID uuid.UUID, decision string, actedBy *uuid.UUID, notes string, escalated bool) error
	MarkAndListSLAReminders(ctx context.Context, now time.Time, threshold time.Duration) ([]ReminderStepNotice, error)
	EscalateOverdueManagerSteps(ctx context.Context, now time.Time) ([]EscalatedStepNotice, error)

	// Sinkronisasi ke attendance_records
	SyncApprovedLeaveAttendance(ctx context.Context, employeeID uuid.UUID, dates []string, status, note string) error
	ClearSyncedLeaveAttendance(ctx context.Context, employeeID uuid.UUID, dates []string) error

	// Delegasi, Inbox terpadu, Kalender, & Laporan
	GetActiveDelegation(ctx context.Context, delegatorEmployeeID uuid.UUID, onDate string) (*ApprovalDelegation, error)
	HasOverlappingDelegation(ctx context.Context, delegatorEmployeeID uuid.UUID, startDate, endDate string) (bool, error)
	HasActiveDelegationForUser(ctx context.Context, userID uuid.UUID, onDate string) (bool, error)
	ReassignPendingStepsToDelegatee(ctx context.Context, delegatorUserID, delegateeUserID uuid.UUID, delegatorName, startDate, endDate string) error
	ReclaimDelegatedPendingSteps(ctx context.Context, delegatorUserID, delegateeUserID uuid.UUID) error
	CreateDelegation(ctx context.Context, delegatorID, delegateeID uuid.UUID, startDate, endDate, reason string, createdBy uuid.UUID) (*ApprovalDelegation, error)
	ListDelegations(ctx context.Context, scope rbac.ResolvedScope) ([]ApprovalDelegation, error)
	DeactivateDelegation(ctx context.Context, scope rbac.ResolvedScope, id uuid.UUID) (*ApprovalDelegation, error)

	ListInboxLeave(ctx context.Context, actorUserID uuid.UUID, canAllManager, canHR bool) ([]InboxItem, error)
	ListInboxCorrections(ctx context.Context, scope rbac.ResolvedScope, actorEmployeeID *uuid.UUID) ([]InboxItem, error)
	ListInboxOvertime(ctx context.Context, scope rbac.ResolvedScope, actorEmployeeID *uuid.UUID) ([]InboxItem, error)

	ListCalendarEvents(ctx context.Context, scope rbac.ResolvedScope, from, to string, departmentID *uuid.UUID) ([]CalendarEvent, error)
	LeaveReport(ctx context.Context, scope rbac.ResolvedScope, f LeaveReportFilter, limit int) ([]LeaveReportRow, error)
}
