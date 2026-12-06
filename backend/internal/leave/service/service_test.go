package service_test

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"hris/internal/audit"
	"hris/internal/httpx"
	"hris/internal/leave/domain"
	"hris/internal/leave/service"
	"hris/internal/rbac"
)

func TestLeaveMathRules(t *testing.T) {
	// 1. CalculateLeaveDays melewati akhir pekan & hari libur nasional
	workDays := []int16{1, 2, 3, 4, 5}
	holidays := map[string]bool{"2026-05-06": true}
	st := time.Date(2026, 5, 4, 0, 0, 0, 0, time.UTC)  // Senin
	en := time.Date(2026, 5, 10, 0, 0, 0, 0, time.UTC) // Minggu
	days, dates := domain.CalculateLeaveDays(st, en, domain.DayPortionFull, false, workDays, holidays)
	if days != 4 || len(dates) != 4 {
		t.Fatalf("working days = %.2f (%v), want 4", days, dates)
	}

	// Half-day pada 1 hari kerja = 0.5
	hd, hdates := domain.CalculateLeaveDays(st, st, domain.DayPortionHalfAM, false, workDays, holidays)
	if hd != 0.5 || len(hdates) != 1 {
		t.Fatalf("half-day = %.2f (%v), want 0.5", hd, hdates)
	}

	// Cuti melahirkan (countCalendar = true) menghitung hari kalender penuh
	calDays, _ := domain.CalculateLeaveDays(st, en, domain.DayPortionFull, true, workDays, holidays)
	if calDays != 7 {
		t.Fatalf("calendar days = %.2f, want 7", calDays)
	}

	// 2. ComputeSLADueAt: Jumat 09:00 + 48 jam kerja (2 hari kerja) melewati Sabtu & Minggu -> Selasa 09:00
	fri := time.Date(2026, 5, 8, 9, 0, 0, 0, time.UTC)
	due := domain.ComputeSLADueAt(fri, 48, workDays, nil)
	if due.Format("2006-01-02") != "2026-05-12" {
		t.Fatalf("SLA due = %s, want 2026-05-12", due.Format("2006-01-02"))
	}

	// 3. ComputeAnnualEntitlement: 12 bulan UU vs prorata
	asOf := time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)
	joinOld := time.Date(2024, 1, 10, 0, 0, 0, 0, time.UTC)
	joinNew := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC) // 6 bulan masa kerja
	if q := domain.ComputeAnnualEntitlement(joinOld, 2026, 12, 12, false, asOf); q != 12 {
		t.Fatalf("karyawan lama harus 12, dapat %.2f", q)
	}
	if q := domain.ComputeAnnualEntitlement(joinNew, 2026, 12, 12, false, asOf); q != 0 {
		t.Fatalf("karyawan baru (6 bln) tanpa prorata harus 0, dapat %.2f", q)
	}
	if q := domain.ComputeAnnualEntitlement(joinNew, 2026, 12, 3, true, asOf); q != 7 {
		t.Fatalf("karyawan bergabung 1 Jun 2026 (7 bln aktif Jun-Des) mode prorata harus 7, dapat %.2f", q)
	}
}

type fakeNotifier struct {
	sent []struct{ to, subject, body string }
}

func (n *fakeNotifier) Send(to, subject, body string) error {
	n.sent = append(n.sent, struct{ to, subject, body string }{to, subject, body})
	return nil
}

type fakeRepo struct {
	emps        map[uuid.UUID]*domain.EmployeeContext
	empByUser   map[uuid.UUID]*domain.EmployeeContext
	leaveTypes  map[uuid.UUID]*domain.LeaveType
	balances    map[uuid.UUID]*domain.LeaveBalance
	ledger      []domain.LeaveLedgerEntry
	requests    map[uuid.UUID]*domain.LeaveRequest
	steps       []*domain.ApprovalStep
	delegations map[uuid.UUID]*domain.ApprovalDelegation
	holidays    map[uuid.UUID]*domain.HolidaySummary
	syncedAtt   map[string]string // empID|date -> status
	hrUsers     []domain.HRRecipient
	audits      []audit.Entry
}

func newFakeRepo() *fakeRepo {
	annID := uuid.New()
	sickID := uuid.New()
	marID := uuid.New()
	r := &fakeRepo{
		emps:        map[uuid.UUID]*domain.EmployeeContext{},
		empByUser:   map[uuid.UUID]*domain.EmployeeContext{},
		leaveTypes:  map[uuid.UUID]*domain.LeaveType{},
		balances:    map[uuid.UUID]*domain.LeaveBalance{},
		requests:    map[uuid.UUID]*domain.LeaveRequest{},
		delegations: map[uuid.UUID]*domain.ApprovalDelegation{},
		holidays:    map[uuid.UUID]*domain.HolidaySummary{},
		syncedAtt:   map[string]string{},
	}
	r.leaveTypes[annID] = &domain.LeaveType{
		ID: annID, Code: "ANNUAL", Name: "Cuti Tahunan", DefaultAnnualQuota: 12,
		DeductsAnnualBalance: true, IsPaid: true, AllowHalfDay: true, MinTenureMonths: 12,
		AttendanceStatus: domain.AttStatusLeave, IsActive: true,
	}
	r.leaveTypes[sickID] = &domain.LeaveType{
		ID: sickID, Code: "SICK", Name: "Cuti Sakit", DefaultAnnualQuota: 0,
		DeductsAnnualBalance: false, IsPaid: true, RequiresAttachment: true, AttachmentAfterDays: 1,
		AllowHalfDay: true, AttendanceStatus: domain.AttStatusSick, IsActive: true,
	}
	r.leaveTypes[marID] = &domain.LeaveType{
		ID: marID, Code: "MARRIAGE", Name: "Cuti Menikah", DefaultAnnualQuota: 3,
		DeductsAnnualBalance: false, IsPaid: true, AttendanceStatus: domain.AttStatusPermit, IsActive: true,
	}
	return r
}

func (f *fakeRepo) marriageType() *domain.LeaveType {
	for _, lt := range f.leaveTypes {
		if lt.Code == "MARRIAGE" {
			return lt
		}
	}
	return nil
}

func (f *fakeRepo) annualType() *domain.LeaveType {
	for _, lt := range f.leaveTypes {
		if lt.Code == "ANNUAL" {
			return lt
		}
	}
	return nil
}

func (f *fakeRepo) sickType() *domain.LeaveType {
	for _, lt := range f.leaveTypes {
		if lt.Code == "SICK" {
			return lt
		}
	}
	return nil
}

func (f *fakeRepo) addEmp(e *domain.EmployeeContext) {
	f.emps[e.EmployeeID] = e
	if e.UserID != nil {
		f.empByUser[*e.UserID] = e
	}
}

func (f *fakeRepo) WithTx(_ context.Context, fn func(domain.Repository) error) error { return fn(f) }
func (f *fakeRepo) LogAudit(_ context.Context, e audit.Entry) error {
	f.audits = append(f.audits, e)
	return nil
}
func (f *fakeRepo) WithAdvisoryLock(_ context.Context, _ int64, fn func(context.Context) error) (bool, error) {
	return true, fn(context.Background())
}
func (f *fakeRepo) LockEmployeeTx(context.Context, uuid.UUID) error { return nil }
func (f *fakeRepo) GetEmployeeContextByUser(_ context.Context, uid uuid.UUID) (*domain.EmployeeContext, error) {
	if e, ok := f.empByUser[uid]; ok {
		return e, nil
	}
	return nil, domain.ErrEmployeeNotFound
}
func (f *fakeRepo) GetEmployeeContextByID(_ context.Context, id uuid.UUID) (*domain.EmployeeContext, error) {
	if e, ok := f.emps[id]; ok {
		return e, nil
	}
	return nil, domain.ErrEmployeeNotFound
}
func (f *fakeRepo) ListActiveEmployeesForBalance(context.Context) ([]domain.EmployeeContext, error) {
	var out []domain.EmployeeContext
	for _, e := range f.emps {
		out = append(out, *e)
	}
	return out, nil
}
func (f *fakeRepo) GetDefaultWorkDays(context.Context) ([]int16, error) {
	return []int16{1, 2, 3, 4, 5}, nil
}
func (f *fakeRepo) ListHolidayDatesBetween(context.Context, string, string) (map[string]bool, error) {
	out := map[string]bool{}
	for _, h := range f.holidays {
		out[h.HolidayDate] = true
	}
	return out, nil
}
func (f *fakeRepo) ListHolidaysBetween(_ context.Context, from, to string) ([]domain.CalendarHoliday, error) {
	var out []domain.CalendarHoliday
	for _, h := range f.holidays {
		if h.HolidayDate >= from && h.HolidayDate <= to {
			out = append(out, domain.CalendarHoliday{
				ID: h.ID, HolidayDate: h.HolidayDate, Name: h.Name,
				HolidayType: h.HolidayType, DeductsAnnualLeave: h.DeductsAnnualLeave,
			})
		}
	}
	return out, nil
}
func (f *fakeRepo) GetHolidayByID(_ context.Context, id uuid.UUID) (*domain.HolidaySummary, error) {
	if h, ok := f.holidays[id]; ok {
		return h, nil
	}
	return nil, domain.ErrNotFound
}
func (f *fakeRepo) ListHRRecipients(context.Context) ([]domain.HRRecipient, error) {
	return f.hrUsers, nil
}
func (f *fakeRepo) ListLeaveTypes(context.Context, bool) ([]domain.LeaveType, error) {
	var out []domain.LeaveType
	for _, lt := range f.leaveTypes {
		out = append(out, *lt)
	}
	return out, nil
}
func (f *fakeRepo) GetLeaveTypeByID(_ context.Context, id uuid.UUID) (*domain.LeaveType, error) {
	if lt, ok := f.leaveTypes[id]; ok {
		return lt, nil
	}
	return nil, domain.ErrNotFound
}
func (f *fakeRepo) GetLeaveTypeByCode(_ context.Context, code string) (*domain.LeaveType, error) {
	for _, lt := range f.leaveTypes {
		if lt.Code == code {
			return lt, nil
		}
	}
	return nil, domain.ErrNotFound
}
func (f *fakeRepo) CreateLeaveType(_ context.Context, in domain.LeaveTypeInput) (*domain.LeaveType, error) {
	lt := &domain.LeaveType{ID: uuid.New(), Code: in.Code, Name: in.Name, IsActive: true}
	f.leaveTypes[lt.ID] = lt
	return lt, nil
}
func (f *fakeRepo) UpdateLeaveType(_ context.Context, id uuid.UUID, in domain.LeaveTypeInput) (*domain.LeaveType, error) {
	lt, ok := f.leaveTypes[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	lt.Name = in.Name
	return lt, nil
}
func (f *fakeRepo) GetOrCreateBalanceForUpdate(_ context.Context, empID, ltID uuid.UUID, year int, initialEntitled float64, createdBy *uuid.UUID, notes string) (*domain.LeaveBalance, error) {
	for _, b := range f.balances {
		if b.EmployeeID == empID && b.LeaveTypeID == ltID && b.Year == year {
			cp := *b
			return &cp, nil
		}
	}
	lt := f.leaveTypes[ltID]
	b := &domain.LeaveBalance{
		ID: uuid.New(), EmployeeID: empID, LeaveTypeID: ltID, LeaveTypeCode: lt.Code, LeaveTypeName: lt.Name,
		Year: year, EntitledDays: initialEntitled, RemainingDays: initialEntitled,
	}
	f.balances[b.ID] = b
	if initialEntitled > 0 {
		f.ledger = append(f.ledger, domain.LeaveLedgerEntry{
			ID: uuid.New(), LeaveBalanceID: b.ID, EntryType: domain.LedgerAccrual, DeltaDays: initialEntitled, Notes: notes, CreatedBy: createdBy,
		})
	}
	cp := *b
	return &cp, nil
}
func (f *fakeRepo) GetBalanceByIDScoped(_ context.Context, _ rbac.ResolvedScope, id uuid.UUID) (*domain.LeaveBalance, error) {
	if b, ok := f.balances[id]; ok {
		cp := *b
		return &cp, nil
	}
	return nil, domain.ErrNotFound
}
func (f *fakeRepo) UpdateBalanceTotals(_ context.Context, id uuid.UUID, entitled, used, pending, expired float64) (*domain.LeaveBalance, error) {
	b, ok := f.balances[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	b.EntitledDays = entitled
	b.UsedDays = used
	b.PendingDays = pending
	b.ExpiredDays = expired
	b.RemainingDays = domain.Round2(entitled - used - pending - expired)
	cp := *b
	return &cp, nil
}
func (f *fakeRepo) AppendLedger(_ context.Context, balanceID uuid.UUID, reqID, holID *uuid.UUID, entryType string, deltaDays float64, notes string, createdBy *uuid.UUID) (*domain.LeaveLedgerEntry, error) {
	e := domain.LeaveLedgerEntry{
		ID: uuid.New(), LeaveBalanceID: balanceID, LeaveRequestID: reqID, HolidayID: holID,
		EntryType: entryType, DeltaDays: deltaDays, Notes: notes, CreatedBy: createdBy, CreatedAt: time.Now(),
	}
	f.ledger = append(f.ledger, e)
	return &e, nil
}
func (f *fakeRepo) HasJointLeaveLedger(_ context.Context, balanceID, holidayID uuid.UUID) (bool, error) {
	for _, e := range f.ledger {
		if e.LeaveBalanceID == balanceID && e.HolidayID != nil && *e.HolidayID == holidayID && e.EntryType == domain.LedgerJointLeave {
			return true, nil
		}
	}
	return false, nil
}
func (f *fakeRepo) HasManualOrAccrualLedger(_ context.Context, balanceID uuid.UUID) (bool, error) {
	for _, e := range f.ledger {
		if e.LeaveBalanceID == balanceID && (e.EntryType == domain.LedgerAccrual || e.EntryType == domain.LedgerManualAdjustment || e.EntryType == domain.LedgerExpired) {
			return true, nil
		}
	}
	return false, nil
}
func (f *fakeRepo) ListMissingBalanceEmployees(_ context.Context, _ rbac.ResolvedScope, empID *uuid.UUID, ltID uuid.UUID, year int) ([]domain.EmployeeContext, error) {
	has := map[uuid.UUID]bool{}
	for _, b := range f.balances {
		if b.LeaveTypeID == ltID && b.Year == year {
			has[b.EmployeeID] = true
		}
	}
	var out []domain.EmployeeContext
	for _, e := range f.emps {
		if empID != nil && e.EmployeeID != *empID {
			continue
		}
		if !has[e.EmployeeID] {
			out = append(out, *e)
		}
	}
	return out, nil
}
func (f *fakeRepo) HasPendingBalanceInYear(_ context.Context, year int) (bool, error) {
	for _, b := range f.balances {
		if b.Year == year && b.PendingDays > 0 {
			return true, nil
		}
	}
	return false, nil
}
func (f *fakeRepo) ListBalances(_ context.Context, _ rbac.ResolvedScope, flt domain.BalanceFilter) ([]domain.LeaveBalance, error) {
	var out []domain.LeaveBalance
	for _, b := range f.balances {
		if b.Year == flt.Year && (flt.EmployeeID == nil || b.EmployeeID == *flt.EmployeeID) {
			out = append(out, *b)
		}
	}
	return out, nil
}
func (f *fakeRepo) ListLedgerByBalance(_ context.Context, balanceID uuid.UUID) ([]domain.LeaveLedgerEntry, error) {
	var out []domain.LeaveLedgerEntry
	for _, e := range f.ledger {
		if e.LeaveBalanceID == balanceID {
			out = append(out, e)
		}
	}
	return out, nil
}
func (f *fakeRepo) ListBalancesToExpire(_ context.Context, year int) ([]domain.LeaveBalance, error) {
	var out []domain.LeaveBalance
	for _, b := range f.balances {
		if b.Year == year && b.RemainingDays > 0 {
			out = append(out, *b)
		}
	}
	return out, nil
}
func (f *fakeRepo) HasOverlappingLeave(_ context.Context, empID uuid.UUID, st, en string, excludeID *uuid.UUID) (bool, error) {
	for _, r := range f.requests {
		if r.EmployeeID != empID {
			continue
		}
		if excludeID != nil && r.ID == *excludeID {
			continue
		}
		if r.Status == domain.StatusRejected || r.Status == domain.StatusCancelled {
			continue
		}
		if r.StartDate <= en && r.EndDate >= st {
			return true, nil
		}
	}
	return false, nil
}
func (f *fakeRepo) IsEmployeeOnApprovedLeave(_ context.Context, empID uuid.UUID, date string) (bool, error) {
	for _, r := range f.requests {
		if r.EmployeeID == empID && r.Status == domain.StatusApproved && r.StartDate <= date && r.EndDate >= date {
			return true, nil
		}
	}
	return false, nil
}
func (f *fakeRepo) CreateLeaveRequest(_ context.Context, req *domain.LeaveRequest) (*domain.LeaveRequest, error) {
	cp := *req
	cp.ID = uuid.New()
	lt := f.leaveTypes[req.LeaveTypeID]
	cp.LeaveTypeCode = lt.Code
	cp.LeaveTypeName = lt.Name
	cp.DeductsAnnual = lt.DeductsAnnualBalance
	cp.AttendanceStatus = lt.AttendanceStatus
	cp.IsPaid = lt.IsPaid
	f.requests[cp.ID] = &cp
	out := cp
	return &out, nil
}
func (f *fakeRepo) GetLeaveRequestByID(_ context.Context, id uuid.UUID) (*domain.LeaveRequest, error) {
	r, ok := f.requests[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *r
	cp.Steps, _ = f.ListApprovalSteps(context.Background(), domain.ReqTypeLeave, id)
	return &cp, nil
}
func (f *fakeRepo) GetLeaveRequestByIDForUpdate(ctx context.Context, id uuid.UUID) (*domain.LeaveRequest, error) {
	return f.GetLeaveRequestByID(ctx, id)
}
func (f *fakeRepo) GetLeaveRequestByIDScoped(ctx context.Context, _ rbac.ResolvedScope, _ uuid.UUID, id uuid.UUID) (*domain.LeaveRequest, error) {
	return f.GetLeaveRequestByID(ctx, id)
}
func (f *fakeRepo) ListLeaveRequests(context.Context, rbac.ResolvedScope, uuid.UUID, domain.LeaveRequestFilter, httpx.PageRequest) ([]domain.LeaveRequest, int, error) {
	return nil, 0, nil
}
func (f *fakeRepo) UpdateLeaveRequestStatus(_ context.Context, id uuid.UUID, status, cancelReason string) (*domain.LeaveRequest, error) {
	r, ok := f.requests[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	r.Status = status
	if cancelReason != "" {
		r.CancellationReason = cancelReason
	}
	return f.GetLeaveRequestByID(context.Background(), id)
}
func (f *fakeRepo) UpdateLeaveRequestStatusIf(_ context.Context, id uuid.UUID, expectedStatus, newStatus, cancelReason string) (*domain.LeaveRequest, error) {
	r, ok := f.requests[id]
	if !ok || r.Status != expectedStatus {
		return nil, domain.ErrAlreadyDecided
	}
	r.Status = newStatus
	if cancelReason != "" {
		r.CancellationReason = cancelReason
	}
	return f.GetLeaveRequestByID(context.Background(), id)
}
func (f *fakeRepo) CreateApprovalStep(_ context.Context, step *domain.ApprovalStep) (*domain.ApprovalStep, error) {
	cp := *step
	cp.ID = uuid.New()
	f.steps = append(f.steps, &cp)
	out := cp
	return &out, nil
}
func (f *fakeRepo) ListApprovalSteps(_ context.Context, reqType string, reqID uuid.UUID) ([]domain.ApprovalStep, error) {
	var out []domain.ApprovalStep
	for _, s := range f.steps {
		if s.RequestType == reqType && s.RequestID == reqID {
			out = append(out, *s)
		}
	}
	return out, nil
}
func (f *fakeRepo) GetPendingStep(_ context.Context, reqType string, reqID uuid.UUID) (*domain.ApprovalStep, error) {
	for _, s := range f.steps {
		if s.RequestType == reqType && s.RequestID == reqID && s.Decision == domain.StepPending {
			cp := *s
			return &cp, nil
		}
	}
	return nil, domain.ErrNotFound
}
func (f *fakeRepo) UpdateApprovalStepDecision(_ context.Context, stepID uuid.UUID, decision string, actedBy *uuid.UUID, notes string, escalated bool) error {
	for _, s := range f.steps {
		if s.ID == stepID {
			if s.Decision != domain.StepPending {
				return domain.ErrAlreadyDecided
			}
			s.Decision = decision
			s.ActedByUserID = actedBy
			if notes != "" {
				s.Notes = notes
			}
			s.IsEscalated = s.IsEscalated || escalated
			return nil
		}
	}
	return domain.ErrNotFound
}
func (f *fakeRepo) MarkAndListSLAReminders(_ context.Context, now time.Time, threshold time.Duration) ([]domain.ReminderStepNotice, error) {
	var out []domain.ReminderStepNotice
	cutoff := now.Add(threshold)
	for _, s := range f.steps {
		if s.RequestType == domain.ReqTypeLeave && s.ApproverRole == domain.RoleManager && s.Decision == domain.StepPending &&
			s.SLADueAt != nil && s.SLADueAt.After(now) && !s.SLADueAt.After(cutoff) {
			req := f.requests[s.RequestID]
			if req == nil || req.Status != domain.StatusPendingManager {
				continue
			}
			emp := f.emps[req.EmployeeID]
			out = append(out, domain.ReminderStepNotice{
				RequestID: req.ID, EmployeeName: emp.FullName, LeaveTypeName: req.LeaveTypeName,
				StartDate: req.StartDate, EndDate: req.EndDate, ApproverEmail: emp.ManagerEmail, ApproverName: emp.ManagerName, SLADueAt: *s.SLADueAt,
			})
		}
	}
	return out, nil
}
func (f *fakeRepo) EscalateOverdueManagerSteps(_ context.Context, now time.Time) ([]domain.EscalatedStepNotice, error) {
	var out []domain.EscalatedStepNotice
	for _, s := range f.steps {
		if s.RequestType == domain.ReqTypeLeave && s.ApproverRole == domain.RoleManager && s.Decision == domain.StepPending &&
			s.SLADueAt != nil && !s.SLADueAt.After(now) {
			req := f.requests[s.RequestID]
			if req == nil || req.Status != domain.StatusPendingManager {
				continue
			}
			s.Decision = domain.StepSkipped
			s.IsEscalated = true
			req.Status = domain.StatusPendingHR
			for _, s2 := range f.steps {
				if s2.RequestID == s.RequestID && s2.ApproverRole == domain.RoleHR {
					s2.IsEscalated = true
				}
			}
			emp := f.emps[req.EmployeeID]
			out = append(out, domain.EscalatedStepNotice{
				RequestID: req.ID, EmployeeName: emp.FullName, LeaveTypeName: req.LeaveTypeName,
				StartDate: req.StartDate, EndDate: req.EndDate, ManagerEmail: emp.ManagerEmail, ManagerName: emp.ManagerName,
			})
		}
	}
	return out, nil
}
func (f *fakeRepo) SyncApprovedLeaveAttendance(_ context.Context, empID uuid.UUID, dates []string, status, _ string) error {
	for _, d := range dates {
		f.syncedAtt[empID.String()+"|"+d] = status
	}
	return nil
}
func (f *fakeRepo) ClearSyncedLeaveAttendance(_ context.Context, empID uuid.UUID, dates []string) error {
	for _, d := range dates {
		delete(f.syncedAtt, empID.String()+"|"+d)
	}
	return nil
}
func (f *fakeRepo) GetActiveDelegation(_ context.Context, delegatorID uuid.UUID, onDate string) (*domain.ApprovalDelegation, error) {
	for _, d := range f.delegations {
		if d.DelegatorEmployeeID == delegatorID && d.IsActive && d.StartDate <= onDate && d.EndDate >= onDate {
			cp := *d
			return &cp, nil
		}
	}
	return nil, domain.ErrNotFound
}
func (f *fakeRepo) HasOverlappingDelegation(_ context.Context, delegatorID uuid.UUID, st, en string) (bool, error) {
	for _, d := range f.delegations {
		if d.DelegatorEmployeeID == delegatorID && d.IsActive && d.StartDate <= en && d.EndDate >= st {
			return true, nil
		}
	}
	return false, nil
}
func (f *fakeRepo) ReassignPendingStepsToDelegatee(context.Context, uuid.UUID, uuid.UUID, string, string, string) error {
	return nil
}
func (f *fakeRepo) ReclaimDelegatedPendingSteps(context.Context, uuid.UUID, uuid.UUID) error {
	return nil
}
func (f *fakeRepo) HasActiveDelegationForUser(context.Context, uuid.UUID, string) (bool, error) {
	return false, nil
}
func (f *fakeRepo) CreateDelegation(_ context.Context, delegatorID, delegateeID uuid.UUID, st, en, reason string, _ uuid.UUID) (*domain.ApprovalDelegation, error) {
	del := f.emps[delegateeID]
	d := &domain.ApprovalDelegation{
		ID: uuid.New(), DelegatorEmployeeID: delegatorID, DelegatorName: f.emps[delegatorID].FullName,
		DelegateeEmployeeID: delegateeID, DelegateeName: del.FullName, DelegateeUserID: del.UserID, DelegateeEmail: del.Email,
		StartDate: st, EndDate: en, Reason: reason, IsActive: true,
	}
	f.delegations[d.ID] = d
	return d, nil
}
func (f *fakeRepo) ListDelegations(context.Context, rbac.ResolvedScope) ([]domain.ApprovalDelegation, error) {
	return nil, nil
}
func (f *fakeRepo) DeactivateDelegation(context.Context, rbac.ResolvedScope, uuid.UUID) (*domain.ApprovalDelegation, error) {
	return nil, domain.ErrNotFound
}
func (f *fakeRepo) ListInboxLeave(context.Context, uuid.UUID, bool, bool) ([]domain.InboxItem, error) {
	return nil, nil
}
func (f *fakeRepo) ListInboxCorrections(context.Context, rbac.ResolvedScope, *uuid.UUID) ([]domain.InboxItem, error) {
	return nil, nil
}
func (f *fakeRepo) ListInboxOvertime(context.Context, rbac.ResolvedScope, *uuid.UUID) ([]domain.InboxItem, error) {
	return nil, nil
}
func (f *fakeRepo) ListCalendarEvents(_ context.Context, _ rbac.ResolvedScope, from, to string, _ *uuid.UUID) ([]domain.CalendarEvent, error) {
	var out []domain.CalendarEvent
	for _, r := range f.requests {
		if r.EndDate >= from && r.StartDate <= to && (r.Status == domain.StatusApproved || r.Status == domain.StatusPendingManager || r.Status == domain.StatusPendingHR) {
			emp := f.emps[r.EmployeeID]
			name, code := "", ""
			if emp != nil {
				name, code = emp.FullName, emp.EmployeeCode
			}
			out = append(out, domain.CalendarEvent{
				RequestID: r.ID, EmployeeID: r.EmployeeID, EmployeeCode: code, EmployeeName: name,
				LeaveTypeCode: r.LeaveTypeCode, LeaveTypeName: r.LeaveTypeName, AttendanceStatus: r.AttendanceStatus,
				StartDate: r.StartDate, EndDate: r.EndDate, DayPortion: r.DayPortion,
				TotalWorkingDays: r.TotalWorkingDays, Status: r.Status,
			})
		}
	}
	return out, nil
}
func (f *fakeRepo) LeaveReport(context.Context, rbac.ResolvedScope, domain.LeaveReportFilter, int) ([]domain.LeaveReportRow, error) {
	return nil, nil
}

func TestLeaveWorkflowDelegationRefundAndSLAEscalation(t *testing.T) {
	repo := newFakeRepo()
	notif := &fakeNotifier{}
	empUID, mgrUID, delUID, hrUID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	empID, mgrID, delID := uuid.New(), uuid.New(), uuid.New()

	repo.hrUsers = []domain.HRRecipient{{UserID: hrUID, Email: "hr@ranah.id", FullName: "Nadia HR"}}
	repo.addEmp(&domain.EmployeeContext{
		EmployeeID: mgrID, UserID: &mgrUID, Email: "mgr@ranah.id", EmployeeCode: "EMP00001", FullName: "Raka Mgr",
		JoinDate: time.Date(2023, 1, 1, 0, 0, 0, 0, time.UTC), Status: "ACTIVE",
	})
	repo.addEmp(&domain.EmployeeContext{
		EmployeeID: delID, UserID: &delUID, Email: "del@ranah.id", EmployeeCode: "EMP00002", FullName: "Siti Delegasi",
		JoinDate: time.Date(2023, 1, 1, 0, 0, 0, 0, time.UTC), Status: "ACTIVE",
	})
	repo.addEmp(&domain.EmployeeContext{
		EmployeeID: empID, UserID: &empUID, Email: "budi@ranah.id", EmployeeCode: "EMP00003", FullName: "Budi",
		JoinDate: time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), Status: "ACTIVE",
		ManagerEmployeeID: &mgrID, ManagerUserID: &mgrUID, ManagerName: "Raka Mgr", ManagerEmail: "mgr@ranah.id", ManagerStatus: "ACTIVE",
	})

	loc := time.FixedZone("WIB", 7*3600)
	now := time.Date(2026, 6, 1, 9, 0, 0, 0, loc) // Senin
	svc := service.NewWithNotifier(repo, nil, notif, "https://ranah.id", func() time.Time { return now })

	// 1. Cuti sakit 2 hari tanpa lampiran -> wajib ditolak 400
	_, err := svc.CreateRequest(context.Background(), empUID, domain.LeaveRequestInput{
		LeaveTypeID: repo.sickType().ID, StartDate: "2026-06-08", EndDate: "2026-06-09", Reason: "Demam tinggi istirahat",
	}, nil, "")
	var apiErr *httpx.APIError
	if !errors.As(err, &apiErr) || apiErr.Status != 400 {
		t.Fatalf("cuti sakit >1 hari tanpa lampiran harus 400, dapat %v", err)
	}

	// 2. Manager mendelegasikan wewenang ke Siti Delegasi
	mgrPrincipal := &rbac.Principal{UserID: mgrUID, FullName: "Raka Mgr", EmployeeID: &mgrID, Perms: map[string]rbac.Scope{"approval.delegate": rbac.ScopeSelf}}
	if _, err := svc.CreateDelegation(context.Background(), mgrPrincipal, rbac.ResolvedScope{Type: rbac.ScopeSelf, EmployeeID: &mgrID}, domain.DelegationInput{
		DelegateeEmployeeID: delID, StartDate: "2026-06-01", EndDate: "2026-06-05", Reason: "Dinas luar kota",
	}); err != nil {
		t.Fatalf("CreateDelegation: %v", err)
	}

	// 3. Budi mengajukan Cuti Tahunan 2 hari (8–9 Juni) -> diarahkan ke Siti Delegasi (is_delegated = true), pending_days = 2
	req, err := svc.CreateRequest(context.Background(), empUID, domain.LeaveRequestInput{
		LeaveTypeID: repo.annualType().ID, StartDate: "2026-06-08", EndDate: "2026-06-09", Reason: "Acara keluarga di luar kota",
	}, nil, "")
	if err != nil {
		t.Fatalf("CreateRequest: %v", err)
	}
	if req.Status != domain.StatusPendingManager || req.TotalWorkingDays != 2 || len(req.Steps) != 2 || !req.Steps[0].IsDelegated {
		t.Fatalf("pengajuan harus PENDING_MANAGER & terdelegasi: %+v", req)
	}

	// Anti self-approval oleh Budi ditolak 403
	empPrincipal := &rbac.Principal{UserID: empUID, FullName: "Budi", EmployeeID: &empID, Perms: map[string]rbac.Scope{"leave.create": rbac.ScopeSelf}}
	_, err = svc.DecideRequest(context.Background(), empPrincipal, req.ID, domain.DecisionInput{Decision: "APPROVED"})
	if !errors.As(err, &apiErr) || apiErr.Status != 403 {
		t.Fatalf("self-approval harus 403, dapat %v", err)
	}

	// 4. Siti Delegasi (tanpa permission leave.approve.manager!) menyetujui Step 1 -> status PENDING_HR
	delPrincipal := &rbac.Principal{UserID: delUID, FullName: "Siti Delegasi", EmployeeID: &delID, Perms: map[string]rbac.Scope{}}
	afterL1, err := svc.DecideRequest(context.Background(), delPrincipal, req.ID, domain.DecisionInput{Decision: "APPROVED", Notes: "OK delegasi"})
	if err != nil || afterL1.Status != domain.StatusPendingHR {
		t.Fatalf("approval L1 oleh delegatee gagal: status=%v err=%v", afterL1, err)
	}

	// 5. HR menyetujui Step 2 -> status APPROVED, saldo terpotong 2 (sisa 10), attendance_records tersinkronisasi 2 tanggal!
	hrPrincipal := &rbac.Principal{UserID: hrUID, FullName: "Nadia HR", Perms: map[string]rbac.Scope{"leave.approve.hr": rbac.ScopeAll, "leave.manage": rbac.ScopeAll}}
	afterHR, err := svc.DecideRequest(context.Background(), hrPrincipal, req.ID, domain.DecisionInput{Decision: "APPROVED", Notes: "Disetujui HR"})
	if err != nil || afterHR.Status != domain.StatusApproved {
		t.Fatalf("approval HR gagal: %v", err)
	}
	if repo.syncedAtt[empID.String()+"|2026-06-08"] != domain.AttStatusLeave || repo.syncedAtt[empID.String()+"|2026-06-09"] != domain.AttStatusLeave {
		t.Fatalf("sinkronisasi attendance_records tidak sesuai: %+v", repo.syncedAtt)
	}
	bals, _ := repo.ListBalances(context.Background(), rbac.ResolvedScope{Type: rbac.ScopeAll}, domain.BalanceFilter{Year: 2026})
	if len(bals) != 1 || bals[0].UsedDays != 2 || bals[0].PendingDays != 0 || bals[0].RemainingDays != 10 {
		t.Fatalf("saldo setelah approve tidak sesuai: %+v", bals)
	}

	// 6. Karyawan mengajukan permintaan pembatalan -> HR menyetujui -> REFUND saldo (kembali ke 12) & hapus sinkronisasi absensi!
	cancelReq, err := svc.CancelRequest(context.Background(), empPrincipal, req.ID, domain.CancelInput{Reason: "Acara keluarga dijadwal ulang"})
	if err != nil || cancelReq.Status != domain.StatusCancelRequested {
		t.Fatalf("cancel request harus CANCEL_REQUESTED, dapat %+v err=%v", cancelReq, err)
	}
	refunded, err := svc.DecideRequest(context.Background(), hrPrincipal, req.ID, domain.DecisionInput{Decision: "APPROVED", Notes: "Pembatalan dikonfirmasi"})
	if err != nil || refunded.Status != domain.StatusCancelled {
		t.Fatalf("konfirmasi cancel HR gagal: %v", err)
	}
	bals, _ = repo.ListBalances(context.Background(), rbac.ResolvedScope{Type: rbac.ScopeAll}, domain.BalanceFilter{Year: 2026})
	if bals[0].UsedDays != 0 || bals[0].RemainingDays != 12 {
		t.Fatalf("saldo setelah refund harus 12, dapat %+v", bals[0])
	}
	if len(repo.syncedAtt) != 0 {
		t.Fatalf("attendance_records hasil sinkronisasi harus bersih setelah batal: %+v", repo.syncedAtt)
	}

	// 7. Uji SLA 48 jam kerja -> eskalasi otomatis ke HR + notifikasi email
	repo.delegations = map[uuid.UUID]*domain.ApprovalDelegation{}
	req2, err := svc.CreateRequest(context.Background(), empUID, domain.LeaveRequestInput{
		LeaveTypeID: repo.annualType().ID, StartDate: "2026-06-15", EndDate: "2026-06-15", DayPortion: domain.DayPortionHalfAM, Reason: "Keperluan administrasi bank",
	}, nil, "")
	if err != nil || req2.TotalWorkingDays != 0.5 || req2.Status != domain.StatusPendingManager {
		t.Fatalf("pengajuan half-day gagal: %+v err=%v", req2, err)
	}
	// Lompat 3 hari kerja (lewat SLA 48 jam kerja)
	now = now.AddDate(0, 0, 4)
	escalatedCount, err := svc.EscalateOverdueSteps(context.Background())
	if err != nil || escalatedCount != 1 {
		t.Fatalf("EscalateOverdueSteps = (%d, %v), want (1, nil)", escalatedCount, err)
	}
	got2, _ := repo.GetLeaveRequestByID(context.Background(), req2.ID)
	if got2.Status != domain.StatusPendingHR {
		t.Fatalf("status setelah eskalasi = %s, want PENDING_HR", got2.Status)
	}
	foundEscMail := false
	for _, m := range notif.sent {
		if m.to == "hr@ranah.id" && strings.Contains(m.subject, "Eskalasi SLA") {
			foundEscMail = true
		}
	}
	if !foundEscMail {
		t.Fatalf("email notifikasi eskalasi ke HR tidak terkirim")
	}

	// 8. Uji Cuti Bersama idempoten & Tutup Tahun (no carry-over)
	holID := uuid.New()
	repo.holidays[holID] = &domain.HolidaySummary{ID: holID, HolidayDate: "2026-12-24", Name: "Cuti Bersama Natal", HolidayType: "JOINT_LEAVE", DeductsAnnualLeave: true}
	jl1, err := svc.ApplyJointLeave(context.Background(), hrUID, domain.ApplyJointLeaveInput{HolidayID: holID, ExcludedEmployeeIDs: []uuid.UUID{mgrID}})
	if err != nil || jl1.DeductedCount != 2 || jl1.SkippedCount != 1 {
		t.Fatalf("ApplyJointLeave run 1 = %+v err=%v, want deducted=2 skipped=1", jl1, err)
	}
	jl2, err := svc.ApplyJointLeave(context.Background(), hrUID, domain.ApplyJointLeaveInput{HolidayID: holID})
	if err != nil || jl2.DeductedCount != 1 { // hanya mgrID yang sebelumnya dikecualikan, 2 lainnya idempoten skip!
		t.Fatalf("ApplyJointLeave run 2 tidak idempoten: %+v err=%v", jl2, err)
	}

	// Tutup tahun 2026 -> 2027: ditolak dulu jika masih ada pending_days (req2), setelah dibatalkan harus lulus!
	if _, err := svc.RunYearEnd(context.Background(), &hrUID, 2027); !errors.As(err, &apiErr) || apiErr.Status != 409 {
		t.Fatalf("RunYearEnd saat masih ada pending_days harus 409, dapat %v", err)
	}
	if _, err := svc.CancelRequest(context.Background(), empPrincipal, req2.ID, domain.CancelInput{Reason: "Batal sebelum tutup tahun"}); err != nil {
		t.Fatalf("CancelRequest req2: %v", err)
	}
	ye, err := svc.RunYearEnd(context.Background(), &hrUID, 2027)
	if err != nil || ye.ExpiredBalances != 3 || ye.AccruedBalances != 3 {
		t.Fatalf("RunYearEnd = %+v err=%v, want expired=3 accrued=3", ye, err)
	}
	for _, b := range repo.balances {
		if b.Year == 2026 && math.Abs(b.RemainingDays) > 0.001 {
			t.Fatalf("saldo 2026 harus 0 (hangus), dapat %+v", b)
		}
	}
}

func TestPhase3AuditHardeningGuards(t *testing.T) {
	repo := newFakeRepo()
	notif := &fakeNotifier{}
	hrUID, otherHRUID, newEmpUID := uuid.New(), uuid.New(), uuid.New()
	hrEmpID, newEmpID := uuid.New(), uuid.New()

	repo.addEmp(&domain.EmployeeContext{
		EmployeeID: hrEmpID, UserID: &hrUID, Email: "hr@ranah.id", EmployeeCode: "EMP00010", FullName: "Nadia HR",
		JoinDate: time.Date(2023, 1, 1, 0, 0, 0, 0, time.UTC), Status: "ACTIVE",
	})
	repo.addEmp(&domain.EmployeeContext{
		EmployeeID: newEmpID, UserID: &newEmpUID, Email: "baru@ranah.id", EmployeeCode: "EMP00011", FullName: "Karyawan Baru",
		JoinDate: time.Date(2025, 7, 1, 0, 0, 0, 0, time.UTC), Status: "ACTIVE",
	})

	loc := time.FixedZone("WIB", 7*3600)
	now := time.Date(2026, 6, 1, 9, 0, 0, 0, loc) // newEmp masih 11 bulan masa kerja (< 12 bln)
	svc := service.NewWithNotifier(repo, nil, notif, "https://ranah.id", func() time.Time { return now })

	var apiErr *httpx.APIError

	// 1. Cuti tahunan lintas tahun (2026 -> 2027) ditolak 400
	_, err := svc.CreateRequest(context.Background(), hrUID, domain.LeaveRequestInput{
		LeaveTypeID: repo.annualType().ID, StartDate: "2026-12-30", EndDate: "2027-01-04", Reason: "Libur akhir tahun lintas tahun",
	}, nil, "")
	if !errors.As(err, &apiErr) || apiErr.Status != 400 {
		t.Fatalf("cuti tahunan lintas tahun harus 400, dapat %v", err)
	}

	// 2. Cuti khusus berbayar (MARRIAGE maks 3 hari) diajukan 5 hari -> ditolak 400
	_, err = svc.CreateRequest(context.Background(), hrUID, domain.LeaveRequestInput{
		LeaveTypeID: repo.marriageType().ID, StartDate: "2026-06-08", EndDate: "2026-06-12", Reason: "Acara pernikahan 5 hari",
	}, nil, "")
	if !errors.As(err, &apiErr) || apiErr.Status != 400 {
		t.Fatalf("MARRIAGE > 3 hari harus 400, dapat %v", err)
	}

	// 3. ANNUAL tidak boleh dilepas deducts_annual_balance atau is_paid
	_, err = svc.UpdateLeaveType(context.Background(), hrUID, repo.annualType().ID, domain.LeaveTypeInput{
		Name: "Cuti Tahunan", DefaultAnnualQuota: 12, DeductsAnnualBalance: false, IsPaid: true, AttendanceStatus: "LEAVE",
	})
	if !errors.As(err, &apiErr) || apiErr.Status != 400 {
		t.Fatalf("melepas deducts_annual_balance pada ANNUAL harus 400, dapat %v", err)
	}

	// 4. HR tidak boleh self-adjust saldo miliknya sendiri (403)
	hrPrincipal := &rbac.Principal{UserID: hrUID, RoleCode: "HR", EmployeeID: &hrEmpID, Perms: map[string]rbac.Scope{"leave.manage": rbac.ScopeAll, "leave.approve.hr": rbac.ScopeAll}}
	_, err = svc.AdjustBalance(context.Background(), hrPrincipal, domain.AdjustBalanceInput{
		EmployeeID: hrEmpID, Year: 2026, DeltaDays: 5, Notes: "Self adjust coba",
	})
	if !errors.As(err, &apiErr) || apiErr.Status != 403 {
		t.Fatalf("HR self-adjust harus 403, dapat %v", err)
	}

	// 5. HR tidak boleh langsung self-cancel & self-refund cuti APPROVED miliknya sendiri -> harus masuk CANCEL_REQUESTED!
	reqHR, err := svc.CreateRequest(context.Background(), hrUID, domain.LeaveRequestInput{
		LeaveTypeID: repo.annualType().ID, StartDate: "2026-06-22", EndDate: "2026-06-23", Reason: "Cuti pribadi HR",
	}, nil, "")
	if err != nil {
		t.Fatalf("CreateRequest HR: %v", err)
	}
	otherHRPrincipal := &rbac.Principal{UserID: otherHRUID, RoleCode: "HR", Perms: map[string]rbac.Scope{"leave.approve.hr": rbac.ScopeAll, "leave.manage": rbac.ScopeAll}}
	if _, err := svc.DecideRequest(context.Background(), otherHRPrincipal, reqHR.ID, domain.DecisionInput{Decision: "APPROVED"}); err != nil {
		t.Fatalf("approve reqHR: %v", err)
	}
	canceledHR, err := svc.CancelRequest(context.Background(), hrPrincipal, reqHR.ID, domain.CancelInput{Reason: "Batal rencana cuti"})
	if err != nil || canceledHR.Status != domain.StatusCancelRequested {
		t.Fatalf("HR self-cancel APPROVED tidak boleh langsung refund (harus CANCEL_REQUESTED), dapat %+v err=%v", canceledHR, err)
	}

	// 6. Re-evaluasi akrual otomatis: karyawan 11 bulan dapat 0, lalu saat genap 12 bulan otomatis dapat 12!
	balsBefore, err := svc.ListBalances(context.Background(), rbac.ResolvedScope{Type: rbac.ScopeSelf, EmployeeID: &newEmpID}, domain.BalanceFilter{Year: 2026, EmployeeID: &newEmpID})
	if err != nil || len(balsBefore) != 1 || balsBefore[0].EntitledDays != 0 {
		t.Fatalf("karyawan 11 bln harus 0 entitled, dapat %+v err=%v", balsBefore, err)
	}
	// Maju ke 5 Juli 2026 (sudah genap 12 bulan sejak 1 Juli 2025)
	now = time.Date(2026, 7, 5, 9, 0, 0, 0, loc)
	// Ajukan cuti 1 hari -> ensureEmployeeAnnualBalance otomatis mengakrual 12 hari!
	reqNew, err := svc.CreateRequest(context.Background(), newEmpUID, domain.LeaveRequestInput{
		LeaveTypeID: repo.annualType().ID, StartDate: "2026-07-10", EndDate: "2026-07-10", Reason: "Cuti pertama setelah 1 tahun",
	}, nil, "")
	if err != nil || reqNew.TotalWorkingDays != 1 {
		t.Fatalf("karyawan yang baru genap 12 bulan seharusnya otomatis mendapat 12 hari & bisa mengajukan cuti: err=%v", err)
	}
}

func TestExportCalendarICS(t *testing.T) {
	repo := newFakeRepo()
	holID := uuid.New()
	repo.holidays[holID] = &domain.HolidaySummary{
		ID: holID, HolidayDate: "2026-08-17", Name: "Hari Kemerdekaan RI", HolidayType: "NATIONAL",
	}
	empID := uuid.New()
	repo.addEmp(&domain.EmployeeContext{EmployeeID: empID, EmployeeCode: "EMP00010", FullName: "Budi Santoso", Status: "ACTIVE"})
	reqID := uuid.New()
	repo.requests[reqID] = &domain.LeaveRequest{
		ID: reqID, EmployeeID: empID, LeaveTypeCode: "ANNUAL", LeaveTypeName: "Cuti Tahunan",
		AttendanceStatus: "LEAVE", StartDate: "2026-08-18", EndDate: "2026-08-19",
		DayPortion: "FULL", TotalWorkingDays: 2, Status: domain.StatusApproved,
	}

	svc := service.New(repo, nil, func() time.Time { return time.Date(2026, 8, 1, 9, 0, 0, 0, time.UTC) })
	file, err := svc.ExportCalendarICS(context.Background(), rbac.ResolvedScope{Type: rbac.ScopeAll}, 2026, 8, nil)
	if err != nil {
		t.Fatalf("ExportCalendarICS: %v", err)
	}
	if file.FileName != "kalender-cuti-2026-08.ics" || !strings.HasPrefix(file.ContentType, "text/calendar") {
		t.Fatalf("metadata file ICS salah: %+v", file)
	}
	ics := string(file.Data)
	for _, want := range []string{
		"BEGIN:VCALENDAR",
		"DTSTART;VALUE=DATE:20260817",
		"DTEND;VALUE=DATE:20260818",
		"SUMMARY:[Libur Nasional] Hari Kemerdekaan RI",
		"DTSTART;VALUE=DATE:20260818",
		"DTEND;VALUE=DATE:20260820", // eksklusif +1 hari dari end_date 2026-08-19
		"SUMMARY:Budi Santoso - Cuti Tahunan",
		"END:VCALENDAR",
	} {
		if !strings.Contains(ics, want) {
			t.Fatalf("ICS tidak memuat %q:\n%s", want, ics)
		}
	}
}
