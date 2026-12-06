package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/google/uuid"

	"hris/internal/audit"
	"hris/internal/httpx"
	"hris/internal/leave/domain"
	"hris/internal/storage"
)

const (
	slaEscalationLockID int64 = 727274301
	yearEndExpiryLockID int64 = 727274302
)

type Service struct {
	repo        domain.Repository
	docStore    storage.ObjectStore
	notifier    domain.Notifier
	frontendURL string
	now         domain.Clock
	exportSem   chan struct{}
}

func New(repo domain.Repository, docStore storage.ObjectStore, clock domain.Clock) *Service {
	return NewWithNotifier(repo, docStore, nil, "", clock)
}

func NewWithNotifier(repo domain.Repository, docStore storage.ObjectStore, notifier domain.Notifier, frontendURL string, clock domain.Clock) *Service {
	if docStore == nil {
		docStore = storage.Unavailable{}
	}
	if clock == nil {
		clock = time.Now
	}
	return &Service{
		repo:        repo,
		docStore:    docStore,
		notifier:    notifier,
		frontendURL: strings.TrimRight(strings.TrimSpace(frontendURL), "/"),
		now:         clock,
		exportSem:   make(chan struct{}, 4),
	}
}

func loadLocation(tz string) *time.Location {
	if tz != "" {
		if loc, err := time.LoadLocation(tz); err == nil {
			return loc
		}
	}
	if loc, err := time.LoadLocation("Asia/Jakarta"); err == nil {
		return loc
	}
	return time.FixedZone("WIB", 7*3600)
}

func (s *Service) nowWIB() time.Time {
	return s.now().In(loadLocation("Asia/Jakarta"))
}

func (s *Service) appLink(path string) string {
	if s.frontendURL == "" {
		return path
	}
	return s.frontendURL + path
}

func (s *Service) notify(to, subject, body string) {
	if s.notifier == nil || strings.TrimSpace(to) == "" {
		return
	}
	if err := s.notifier.Send(to, subject, body); err != nil {
		slog.Warn("gagal mengirim notifikasi email modul cuti", "to", to, "subject", subject, "err", err)
	}
}

// --- Master Jenis Cuti ---

func (s *Service) ListLeaveTypes(ctx context.Context, includeInactive bool) ([]domain.LeaveType, error) {
	return s.repo.ListLeaveTypes(ctx, includeInactive)
}

func (s *Service) CreateLeaveType(ctx context.Context, actor uuid.UUID, in domain.LeaveTypeInput) (*domain.LeaveType, error) {
	if d := domain.ValidateLeaveTypeInput(&in, true); len(d) > 0 {
		return nil, httpx.Validation(d...)
	}
	var created *domain.LeaveType
	err := s.repo.WithTx(ctx, func(tx domain.Repository) error {
		var err error
		created, err = tx.CreateLeaveType(ctx, in)
		if err != nil {
			return mapRepoErr(err, "Kode jenis cuti sudah digunakan")
		}
		return tx.LogAudit(ctx, audit.Entry{
			ActorUserID: &actor, Action: "LEAVE_TYPE_CREATED",
			EntityType: "LEAVE_TYPE", EntityID: &created.ID,
			NewValues: map[string]any{
				"code": created.Code, "name": created.Name, "default_annual_quota": created.DefaultAnnualQuota,
				"deducts_annual_balance": created.DeductsAnnualBalance, "is_paid": created.IsPaid,
			},
		})
	})
	return created, err
}

func (s *Service) UpdateLeaveType(ctx context.Context, actor, id uuid.UUID, in domain.LeaveTypeInput) (*domain.LeaveType, error) {
	if d := domain.ValidateLeaveTypeInput(&in, false); len(d) > 0 {
		return nil, httpx.Validation(d...)
	}
	var updated *domain.LeaveType
	err := s.repo.WithTx(ctx, func(tx domain.Repository) error {
		old, err := tx.GetLeaveTypeByID(ctx, id)
		if err != nil {
			return mapRepoErr(err, "")
		}
		if old.Code == domain.AnnualLeaveCode {
			if in.IsActive != nil && !*in.IsActive {
				return httpx.Validation(httpx.Detail{Field: "is_active", Issue: "Jenis cuti tahunan (ANNUAL) tidak dapat dinonaktifkan"})
			}
			if !in.DeductsAnnualBalance {
				return httpx.Validation(httpx.Detail{Field: "deducts_annual_balance", Issue: "Jenis cuti tahunan (ANNUAL) wajib memotong saldo cuti tahunan"})
			}
			if !in.IsPaid {
				return httpx.Validation(httpx.Detail{Field: "is_paid", Issue: "Jenis cuti tahunan (ANNUAL) wajib berstatus berbayar"})
			}
		}
		updated, err = tx.UpdateLeaveType(ctx, id, in)
		if err != nil {
			return mapRepoErr(err, "")
		}
		return tx.LogAudit(ctx, audit.Entry{
			ActorUserID: &actor, Action: "LEAVE_TYPE_UPDATED",
			EntityType: "LEAVE_TYPE", EntityID: &updated.ID,
			OldValues: map[string]any{
				"name": old.Name, "default_annual_quota": old.DefaultAnnualQuota,
				"deducts_annual_balance": old.DeductsAnnualBalance, "is_paid": old.IsPaid,
				"requires_attachment": old.RequiresAttachment, "attachment_after_days": old.AttachmentAfterDays,
				"allow_half_day": old.AllowHalfDay, "count_calendar_days": old.CountCalendarDays,
				"min_tenure_months": old.MinTenureMonths, "prorata_enabled": old.ProrataEnabled,
				"attendance_status": old.AttendanceStatus, "is_active": old.IsActive,
			},
			NewValues: map[string]any{
				"name": updated.Name, "default_annual_quota": updated.DefaultAnnualQuota,
				"deducts_annual_balance": updated.DeductsAnnualBalance, "is_paid": updated.IsPaid,
				"requires_attachment": updated.RequiresAttachment, "attachment_after_days": updated.AttachmentAfterDays,
				"allow_half_day": updated.AllowHalfDay, "count_calendar_days": updated.CountCalendarDays,
				"min_tenure_months": updated.MinTenureMonths, "prorata_enabled": updated.ProrataEnabled,
				"attendance_status": updated.AttendanceStatus, "is_active": updated.IsActive,
			},
		})
	})
	return updated, err
}

// --- Background Jobs: SLA Reminder (24h), SLA Escalation (48h) & Auto Year-End Expiry ---

func (s *Service) SendSLAReminders(ctx context.Context) (int, error) {
	var notices []domain.ReminderStepNotice
	locked, err := s.repo.WithAdvisoryLock(ctx, slaEscalationLockID+10, func(c context.Context) error {
		var err error
		notices, err = s.repo.MarkAndListSLAReminders(c, s.now(), 24*time.Hour)
		return err
	})
	if err != nil {
		return 0, err
	}
	if locked && len(notices) > 0 {
		inboxURL := s.appLink("/approvals")
		for _, n := range notices {
			if n.ApproverEmail == "" {
				continue
			}
			s.notify(
				n.ApproverEmail,
				fmt.Sprintf("[Pengingat SLA] Persetujuan Cuti — %s", n.EmployeeName),
				fmt.Sprintf("Halo %s,\n\nPengajuan %s oleh %s (%s s.d. %s) mendekati batas SLA 48 jam kerja (tenggat: %s) dan akan otomatis dieskalasikan ke HR bila belum diputuskan.\nSilakan tinjau melalui Approval Inbox:\n\n%s\n\nRanah HRIS\n",
					n.ApproverName, n.LeaveTypeName, n.EmployeeName, n.StartDate, n.EndDate, n.SLADueAt.In(loadLocation("Asia/Jakarta")).Format("2006-01-02 15:04 WIB"), inboxURL),
			)
		}
	}
	return len(notices), nil
}

func (s *Service) EscalateOverdueSteps(ctx context.Context) (int, error) {
	var notices []domain.EscalatedStepNotice
	locked, err := s.repo.WithAdvisoryLock(ctx, slaEscalationLockID, func(c context.Context) error {
		return s.repo.WithTx(c, func(tx domain.Repository) error {
			var err error
			notices, err = tx.EscalateOverdueManagerSteps(c, s.now())
			if err != nil {
				return err
			}
			for _, n := range notices {
				id := n.RequestID
				if err := tx.LogAudit(c, audit.Entry{
					Action: "LEAVE_ESCALATED_TO_HR", EntityType: "LEAVE", EntityID: &id,
					Severity: audit.SeverityHigh,
					NewValues: map[string]any{
						"employee_name": n.EmployeeName, "leave_type": n.LeaveTypeName,
						"start_date": n.StartDate, "end_date": n.EndDate,
						"reason": "SLA 48 jam kerja terlewati",
					},
				}); err != nil {
					return err
				}
			}
			return nil
		})
	})
	if err != nil {
		return 0, err
	}
	if locked && len(notices) > 0 {
		slog.Info("mengeskalasi pengajuan cuti melewati SLA ke HR", "count", len(notices))
		hrList, _ := s.repo.ListHRRecipients(ctx)
		inboxURL := s.appLink("/approvals")
		for _, n := range notices {
			if n.ManagerEmail != "" {
				s.notify(
					n.ManagerEmail,
					fmt.Sprintf("Eskalasi Otomatis Pengajuan Cuti — %s", n.EmployeeName),
					fmt.Sprintf("Halo %s,\n\nPengajuan %s oleh %s (%s s.d. %s) telah melewati batas SLA 48 jam kerja sehingga dieskalasikan otomatis ke HR.\n\nRanah HRIS\n",
						n.ManagerName, n.LeaveTypeName, n.EmployeeName, n.StartDate, n.EndDate),
				)
			}
			for _, hr := range hrList {
				s.notify(
					hr.Email,
					fmt.Sprintf("[Eskalasi SLA] Pengajuan Cuti Menunggu HR — %s", n.EmployeeName),
					fmt.Sprintf("Halo %s,\n\nPengajuan %s oleh %s (%s s.d. %s) telah dieskalasikan otomatis ke HR karena melewati batas SLA 48 jam kerja.\nSilakan tinjau melalui Approval Inbox:\n\n%s\n\nRanah HRIS\n",
						hr.FullName, n.LeaveTypeName, n.EmployeeName, n.StartDate, n.EndDate, inboxURL),
				)
			}
		}
	}
	return len(notices), nil
}

func (s *Service) RunScheduledYearEndIfNeeded(ctx context.Context) (*domain.YearEndResult, error) {
	now := s.nowWIB()
	if now.Month() != time.January || now.Day() > 3 {
		return nil, nil
	}
	var res *domain.YearEndResult
	_, err := s.repo.WithAdvisoryLock(ctx, yearEndExpiryLockID, func(c context.Context) error {
		var err error
		res, err = s.RunYearEnd(c, nil, now.Year())
		return err
	})
	return res, err
}

func mapRepoErr(err error, dupMsg string) error {
	switch {
	case errors.Is(err, domain.ErrNotFound):
		return httpx.ErrNotFound
	case errors.Is(err, domain.ErrEmployeeNotFound):
		return httpx.NewError(404, "EMPLOYEE_NOT_LINKED", err.Error())
	case errors.Is(err, domain.ErrDuplicate):
		if dupMsg == "" {
			dupMsg = "Data sudah terdaftar"
		}
		return httpx.NewError(409, "CONFLICT", dupMsg)
	case errors.Is(err, domain.ErrInsufficientBalance):
		return httpx.NewError(409, "INSUFFICIENT_LEAVE_BALANCE", err.Error())
	case errors.Is(err, domain.ErrOverlappingLeave):
		return httpx.NewError(409, "OVERLAPPING_LEAVE", err.Error())
	case errors.Is(err, domain.ErrSelfApproval):
		return httpx.NewError(403, "SELF_APPROVAL_FORBIDDEN", err.Error())
	case errors.Is(err, domain.ErrNotAuthorizedStep):
		return httpx.NewError(403, "STEP_NOT_AUTHORIZED", err.Error())
	case errors.Is(err, domain.ErrAlreadyDecided):
		return httpx.NewError(409, "ALREADY_DECIDED", err.Error())
	case errors.Is(err, domain.ErrCannotCancel):
		return httpx.NewError(409, "CANNOT_CANCEL", err.Error())
	case errors.Is(err, domain.ErrCannotRevise):
		return httpx.NewError(409, "CANNOT_REVISE", err.Error())
	case errors.Is(err, domain.ErrLeaveTypeInactive):
		return httpx.NewError(400, "LEAVE_TYPE_INACTIVE", err.Error())
	case errors.Is(err, domain.ErrJointLeaveNotDeductible):
		return httpx.NewError(400, "NOT_DEDUCTIBLE_JOINT_LEAVE", err.Error())
	case errors.Is(err, domain.ErrFileNotFound):
		return httpx.ErrNotFound
	default:
		return err
	}
}
