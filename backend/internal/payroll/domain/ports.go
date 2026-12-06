package domain

import (
	"context"
	"time"

	"github.com/google/uuid"

	"hris/internal/audit"
	"hris/internal/httpx"
	"hris/internal/rbac"
)

type Repository interface {
	WithTx(ctx context.Context, fn func(Repository) error) error
	WithAdvisoryLock(ctx context.Context, lockID int64, fn func(context.Context) error) (bool, error)
	LogAudit(ctx context.Context, e audit.Entry) error

	// Master komponen
	ListComponents(ctx context.Context, activeOnly bool) ([]PayrollComponent, error)
	GetComponentByID(ctx context.Context, id uuid.UUID) (*PayrollComponent, error)
	CreateComponent(ctx context.Context, in ComponentInput) (*PayrollComponent, error)
	UpdateComponent(ctx context.Context, id uuid.UUID, in ComponentInput) (*PayrollComponent, error)

	// Struktur gaji individu (effective dating)
	ListSalarySummaries(ctx context.Context, scope rbac.ResolvedScope, search string, departmentID *uuid.UUID, includeRecentResigned bool) ([]SalaryStructureSummary, error)
	GetEmployeeStructure(ctx context.Context, scope rbac.ResolvedScope, employeeID uuid.UUID) (*EmployeeStructureResponse, error)
	ReplaceEmployeeStructure(ctx context.Context, employeeID, actor uuid.UUID, in UpdateSalaryStructureInput) error

	// Periode payroll & status transitions
	ListPeriods(ctx context.Context, year int) ([]PayrollPeriod, error)
	GetPeriodByID(ctx context.Context, id uuid.UUID) (*PayrollPeriod, error)
	GetPeriodByIDForUpdate(ctx context.Context, id uuid.UUID) (*PayrollPeriod, error)
	GetPreviousPeriod(ctx context.Context, beforeCode string) (*PayrollPeriod, error)
	CreatePeriod(ctx context.Context, actor uuid.UUID, in CreatePeriodInput) (*PayrollPeriod, error)
	SetPeriodCalculating(ctx context.Context, id uuid.UUID, staleBefore time.Time) error
	RecoverStaleCalculatingPeriods(ctx context.Context, staleBefore time.Time) (int64, error)
	SetPeriodCalculationFailed(ctx context.Context, id uuid.UUID, errMsg string) error
	FinalizePeriodCalculation(ctx context.Context, periodID uuid.UUID, records []PayrollRecord) (*PayrollPeriod, error)
	ListShortfallEmployeeCodes(ctx context.Context, periodID uuid.UUID) ([]string, error)
	UpdatePeriodVerified(ctx context.Context, id, verifier uuid.UUID, notes string) (*PayrollPeriod, error)
	UpdatePeriodApproved(ctx context.Context, id, approver uuid.UUID, notes string) (*PayrollPeriod, error)
	UpdatePeriodRejectedToCalculated(ctx context.Context, id uuid.UUID, notes string) (*PayrollPeriod, error)
	LockPeriodAndInsertPayslips(ctx context.Context, id, locker uuid.UUID, approver *uuid.UUID, slips []Payslip) (*PayrollPeriod, int, error)

	// Data batch kalkulasi (tanpa N+1)
	GetDefaultWorkDays(ctx context.Context) ([]int16, error)
	ListHolidayDatesBetween(ctx context.Context, from, to string) (map[string]bool, error)
	ListEligibleEmployeesForPeriod(ctx context.Context, attStart, attEnd string) ([]EmployeeSnapshot, error)
	ListActiveSalaryComponentsAsOf(ctx context.Context, asOfDate string) (map[uuid.UUID][]ActiveSalaryComponent, error)
	AggregatePeriodMetrics(ctx context.Context, attStart, attEnd string, workingDays int) (map[uuid.UUID]EmployeePeriodMetrics, error)
	ListPriorYearTaxSummaries(ctx context.Context, year int, beforePeriodCode string) (map[uuid.UUID]PriorYearTaxSummary, error)
	ListPendingAdjustmentsForPeriod(ctx context.Context, periodID uuid.UUID) (map[uuid.UUID][]PayrollAdjustment, []uuid.UUID, error)

	// Payroll records & export
	ListRecords(ctx context.Context, periodID uuid.UUID, f RecordFilter, p httpx.PageRequest) ([]PayrollRecord, int, error)
	ListAllRecordsWithItems(ctx context.Context, periodID uuid.UUID) ([]PayrollRecord, error)
	GetRecordDetail(ctx context.Context, periodID, recordID uuid.UUID) (*PayrollRecord, error)
	ListBankTransferRows(ctx context.Context, periodID uuid.UUID) ([]BankTransferRow, error)

	// Payslips
	ListPayslips(ctx context.Context, scope rbac.ResolvedScope, f PayslipFilter, page httpx.PageRequest) ([]Payslip, int, error)
	GetPayslipByID(ctx context.Context, scope rbac.ResolvedScope, id uuid.UUID) (*Payslip, error)

	// Adjustments
	ListAdjustments(ctx context.Context, periodID *uuid.UUID, status string, page httpx.PageRequest) ([]PayrollAdjustment, int, error)
	CreateAdjustment(ctx context.Context, actor uuid.UUID, in AdjustmentInput) (*PayrollAdjustment, error)
	CancelAdjustment(ctx context.Context, id uuid.UUID) (*PayrollAdjustment, error)
}

type Cipher interface {
	Decrypt(data, aad []byte) ([]byte, error)
}

type Notifier interface {
	Send(to, subject, body string) error
}

type Clock func() time.Time
