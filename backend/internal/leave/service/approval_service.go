package service

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"hris/internal/audit"
	"hris/internal/httpx"
	"hris/internal/leave/domain"
	"hris/internal/rbac"
)

type DelegationCandidate struct {
	EmployeeID     uuid.UUID `json:"employee_id"`
	EmployeeCode   string    `json:"employee_code"`
	FullName       string    `json:"full_name"`
	DepartmentName string    `json:"department_name"`
}

func (s *Service) ListDelegationCandidates(ctx context.Context) ([]DelegationCandidate, error) {
	emps, err := s.repo.ListActiveEmployeesForBalance(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]DelegationCandidate, 0, len(emps))
	for _, e := range emps {
		if e.UserID == nil || (e.Status != "ACTIVE" && e.Status != "PROBATION") {
			continue
		}
		out = append(out, DelegationCandidate{
			EmployeeID:     e.EmployeeID,
			EmployeeCode:   e.EmployeeCode,
			FullName:       e.FullName,
			DepartmentName: e.DepartmentName,
		})
	}
	return out, nil
}

// --- Approval Delegations ---

func (s *Service) ListDelegations(ctx context.Context, scope rbac.ResolvedScope) ([]domain.ApprovalDelegation, error) {
	return s.repo.ListDelegations(ctx, scope)
}

func (s *Service) CreateDelegation(ctx context.Context, principal *rbac.Principal, scope rbac.ResolvedScope, in domain.DelegationInput) (*domain.ApprovalDelegation, error) {
	_, _, d := domain.ValidateDelegationInput(&in)
	if len(d) > 0 {
		return nil, httpx.Validation(d...)
	}

	var delegatorEmpID uuid.UUID
	if scope.Type == rbac.ScopeAll && in.DelegatorEmployeeID != nil && *in.DelegatorEmployeeID != uuid.Nil {
		delegatorEmpID = *in.DelegatorEmployeeID
	} else if scope.EmployeeID != nil {
		delegatorEmpID = *scope.EmployeeID
	} else {
		emp, err := s.repo.GetEmployeeContextByUser(ctx, principal.UserID)
		if err != nil {
			return nil, mapRepoErr(err, "")
		}
		delegatorEmpID = emp.EmployeeID
	}

	if delegatorEmpID == in.DelegateeEmployeeID {
		return nil, httpx.Validation(httpx.Detail{Field: "delegatee_employee_id", Issue: "Anda tidak dapat mendelegasikan wewenang kepada diri sendiri"})
	}
	todayStr := s.nowWIB().Format("2006-01-02")
	if in.EndDate < todayStr {
		return nil, httpx.Validation(httpx.Detail{Field: "end_date", Issue: "Tanggal selesai delegasi tidak boleh di masa lalu"})
	}

	var created *domain.ApprovalDelegation
	err := s.repo.WithTx(ctx, func(tx domain.Repository) error {
		delegatorEmp, err := tx.GetEmployeeContextByID(ctx, delegatorEmpID)
		if err != nil {
			return mapRepoErr(err, "")
		}
		delEmp, err := tx.GetEmployeeContextByID(ctx, in.DelegateeEmployeeID)
		if err != nil {
			return mapRepoErr(err, "")
		}
		if delEmp.Status != "ACTIVE" && delEmp.Status != "PROBATION" {
			return httpx.Validation(httpx.Detail{Field: "delegatee_employee_id", Issue: "Penerima delegasi harus karyawan berstatus aktif"})
		}
		if delEmp.UserID == nil {
			return httpx.Validation(httpx.Detail{Field: "delegatee_employee_id", Issue: "Penerima delegasi belum memiliki akun login aktif"})
		}
		overlap, err := tx.HasOverlappingDelegation(ctx, delegatorEmpID, in.StartDate, in.EndDate)
		if err != nil {
			return err
		}
		if overlap {
			return httpx.NewError(409, "OVERLAPPING_DELEGATION", "Sudah terdapat delegasi aktif pada rentang tanggal yang bertumpuk")
		}
		created, err = tx.CreateDelegation(ctx, delegatorEmpID, in.DelegateeEmployeeID, in.StartDate, in.EndDate, in.Reason, principal.UserID)
		if err != nil {
			return err
		}
		// Jika delegasi aktif hari ini, langsung alihkan pengajuan PENDING_MANAGER yang sudah masuk ke delegatee.
		if in.StartDate <= todayStr && in.EndDate >= todayStr && delegatorEmp.UserID != nil && delEmp.UserID != nil {
			if err := tx.ReassignPendingStepsToDelegatee(ctx, *delegatorEmp.UserID, *delEmp.UserID, delegatorEmp.FullName, in.StartDate, in.EndDate); err != nil {
				return err
			}
		}
		return tx.LogAudit(ctx, audit.Entry{
			ActorUserID: &principal.UserID, Action: "APPROVAL_DELEGATION_CREATED",
			EntityType: "APPROVAL_DELEGATION", EntityID: &created.ID,
			NewValues: map[string]any{
				"delegator": created.DelegatorName, "delegatee": created.DelegateeName,
				"start_date": created.StartDate, "end_date": created.EndDate, "reason": created.Reason,
			},
		})
	})
	if err != nil {
		return nil, err
	}
	if created.DelegateeEmail != "" {
		s.notify(
			created.DelegateeEmail,
			fmt.Sprintf("Penunjukan Delegasi Approval dari %s", created.DelegatorName),
			fmt.Sprintf("Halo %s,\n\n%s mendelegasikan wewenang persetujuan kepada Anda pada periode %s s.d. %s.\nAlasan: %s\n\nPengajuan yang masuk akan tampil di Approval Inbox:\n%s\n\nRanah HRIS\n",
				created.DelegateeName, created.DelegatorName, created.StartDate, created.EndDate, created.Reason, s.appLink("/approvals")),
		)
	}
	return created, nil
}

func (s *Service) DeactivateDelegation(ctx context.Context, actor uuid.UUID, scope rbac.ResolvedScope, id uuid.UUID) (*domain.ApprovalDelegation, error) {
	var updated *domain.ApprovalDelegation
	err := s.repo.WithTx(ctx, func(tx domain.Repository) error {
		var err error
		updated, err = tx.DeactivateDelegation(ctx, scope, id)
		if err != nil {
			return mapRepoErr(err, "")
		}
		// Kembalikan step PENDING_MANAGER yang terdelegasi ke atasan asal.
		if delegatorEmp, err := tx.GetEmployeeContextByID(ctx, updated.DelegatorEmployeeID); err == nil &&
			delegatorEmp.UserID != nil && updated.DelegateeUserID != nil {
			if err := tx.ReclaimDelegatedPendingSteps(ctx, *delegatorEmp.UserID, *updated.DelegateeUserID); err != nil {
				return err
			}
		}
		return tx.LogAudit(ctx, audit.Entry{
			ActorUserID: &actor, Action: "APPROVAL_DELEGATION_DEACTIVATED",
			EntityType: "APPROVAL_DELEGATION", EntityID: &updated.ID,
			NewValues: map[string]any{"delegator": updated.DelegatorName, "delegatee": updated.DelegateeName},
		})
	})
	return updated, err
}

// InboxProbe menyediakan info ringan akses & jumlah item Approval Inbox untuk GET /auth/me.
func (s *Service) InboxProbe(ctx context.Context, p *rbac.Principal) (bool, int) {
	has, err := s.HasInboxAccess(ctx, p)
	if err != nil || !has {
		return false, 0
	}
	res, err := s.Inbox(ctx, p, "")
	if err != nil || res == nil {
		return true, 0
	}
	return true, res.Counts.Total
}

// --- Unified Approval Inbox ---

func (s *Service) HasInboxAccess(ctx context.Context, p *rbac.Principal) (bool, error) {
	if p == nil {
		return false, nil
	}
	if p.Can("approval.inbox") || p.Can("leave.approve.manager") || p.Can("leave.approve.hr") ||
		p.Can("attendance.correction.approve") || p.Can("overtime.approve") {
		return true, nil
	}
	return s.repo.HasActiveDelegationForUser(ctx, p.UserID, s.nowWIB().Format("2006-01-02"))
}

func (s *Service) Inbox(ctx context.Context, p *rbac.Principal, filterType string) (*domain.InboxResponse, error) {
	filterType = strings.ToUpper(strings.TrimSpace(filterType))
	canAllManager := p.ScopeFor("leave.approve.manager") == rbac.ScopeAll
	canHR := p.Can("leave.approve.hr") || p.Can("leave.manage")

	leaveItems, err := s.repo.ListInboxLeave(ctx, p.UserID, canAllManager, canHR)
	if err != nil {
		return nil, err
	}

	var corrItems []domain.InboxItem
	if sc := p.ScopeFor("attendance.correction.approve"); sc != rbac.ScopeNone {
		corrItems, err = s.repo.ListInboxCorrections(ctx, rbac.ResolvedScope{
			Type: sc, EmployeeID: p.EmployeeID, DepartmentID: p.DepartmentID,
		}, p.EmployeeID)
		if err != nil {
			return nil, err
		}
	}

	var otItems []domain.InboxItem
	if sc := p.ScopeFor("overtime.approve"); sc != rbac.ScopeNone {
		otItems, err = s.repo.ListInboxOvertime(ctx, rbac.ResolvedScope{
			Type: sc, EmployeeID: p.EmployeeID, DepartmentID: p.DepartmentID,
		}, p.EmployeeID)
		if err != nil {
			return nil, err
		}
	}

	counts := domain.InboxCounts{}
	all := make([]domain.InboxItem, 0, len(leaveItems)+len(corrItems)+len(otItems))
	for _, it := range leaveItems {
		if it.RequestType == domain.ReqTypeLeaveCancel {
			counts.LeaveCancel++
		} else {
			counts.Leave++
		}
		all = append(all, it)
	}
	counts.Correction = len(corrItems)
	counts.Overtime = len(otItems)
	all = append(all, corrItems...)
	all = append(all, otItems...)
	counts.Total = len(all)

	// Urutkan berdasarkan urgensi (eskalasi & SLA terdekat dulu, lalu waktu pengajuan terlama).
	sort.SliceStable(all, func(i, j int) bool {
		if all[i].IsEscalated != all[j].IsEscalated {
			return all[i].IsEscalated
		}
		if all[i].SLADueAt != nil && all[j].SLADueAt != nil && !all[i].SLADueAt.Equal(*all[j].SLADueAt) {
			return all[i].SLADueAt.Before(*all[j].SLADueAt)
		}
		return all[i].CreatedAt.Before(all[j].CreatedAt)
	})

	if filterType != "" && filterType != "ALL" {
		filtered := make([]domain.InboxItem, 0, len(all))
		for _, it := range all {
			if filterType == "LEAVE" && (it.RequestType == domain.ReqTypeLeave || it.RequestType == domain.ReqTypeLeaveCancel) {
				filtered = append(filtered, it)
			} else if it.RequestType == filterType {
				filtered = append(filtered, it)
			}
		}
		all = filtered
	}

	return &domain.InboxResponse{Counts: counts, Items: all}, nil
}

// --- Kalender Cuti ---

func (s *Service) Calendar(ctx context.Context, scope rbac.ResolvedScope, year, month int, departmentID *uuid.UUID) (*domain.CalendarResponse, error) {
	now := s.nowWIB()
	if year == 0 {
		year = now.Year()
	}
	if month == 0 {
		month = int(now.Month())
	}
	if year < 2000 || year > 2100 || month < 1 || month > 12 {
		return nil, httpx.Validation(httpx.Detail{Field: "month", Issue: "Parameter tahun/bulan tidak valid"})
	}
	first := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.UTC)
	last := first.AddDate(0, 1, -1)
	from, to := first.Format("2006-01-02"), last.Format("2006-01-02")

	holidays, err := s.repo.ListHolidaysBetween(ctx, from, to)
	if err != nil {
		return nil, err
	}
	events, err := s.repo.ListCalendarEvents(ctx, scope, from, to, departmentID)
	if err != nil {
		return nil, err
	}
	return &domain.CalendarResponse{
		Year:     year,
		Month:    month,
		From:     from,
		To:       to,
		Holidays: holidays,
		Events:   events,
	}, nil
}
