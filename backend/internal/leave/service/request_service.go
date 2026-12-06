package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"hris/internal/audit"
	"hris/internal/httpx"
	"hris/internal/leave/domain"
	"hris/internal/rbac"
	"hris/internal/storage"
)

func (s *Service) CreateRequest(
	ctx context.Context, actorUserID uuid.UUID, in domain.LeaveRequestInput, attachData []byte, attachName string,
) (*domain.LeaveRequest, error) {
	return s.createRequestInternal(ctx, actorUserID, in, attachData, attachName, nil, nil, "")
}

func (s *Service) ReviseRequest(
	ctx context.Context, actorUserID, oldID uuid.UUID, in domain.LeaveRequestInput, attachData []byte, attachName string,
) (*domain.LeaveRequest, error) {
	oldReq, err := s.repo.GetLeaveRequestByID(ctx, oldID)
	if err != nil {
		return nil, mapRepoErr(err, "")
	}
	emp, err := s.repo.GetEmployeeContextByUser(ctx, actorUserID)
	if err != nil {
		return nil, mapRepoErr(err, "")
	}
	if oldReq.EmployeeID != emp.EmployeeID {
		return nil, httpx.ErrForbidden
	}
	if oldReq.Status != domain.StatusPendingManager && oldReq.Status != domain.StatusPendingHR {
		return nil, mapRepoErr(domain.ErrCannotRevise, "")
	}
	return s.createRequestInternal(ctx, actorUserID, in, attachData, attachName, oldReq, oldReq.AttachmentKey, oldReq.AttachmentName)
}

func (s *Service) createRequestInternal(
	ctx context.Context,
	actorUserID uuid.UUID,
	in domain.LeaveRequestInput,
	attachData []byte,
	attachName string,
	revisingOld *domain.LeaveRequest,
	reuseKey *string,
	reuseName string,
) (*domain.LeaveRequest, error) {
	st, en, details := domain.ValidateLeaveRequestInput(&in)
	var attachMime string
	if len(attachData) > 0 {
		if len(attachData) > domain.MaxUploadBytes {
			details = append(details, httpx.Detail{Field: "attachment", Issue: "Ukuran lampiran maksimal 5 MB"})
		} else if mime, ok := domain.DetectDocumentMime(attachData); !ok {
			details = append(details, httpx.Detail{Field: "attachment", Issue: "Format lampiran harus PDF, JPG, atau PNG yang valid"})
		} else {
			attachMime = mime
		}
	}
	if len(details) > 0 {
		return nil, httpx.Validation(details...)
	}

	emp, err := s.repo.GetEmployeeContextByUser(ctx, actorUserID)
	if err != nil {
		return nil, mapRepoErr(err, "")
	}
	if emp.Status == "RESIGNED" || emp.Status == "TERMINATED" || emp.Status == "RETIRED" {
		return nil, httpx.NewError(403, "EMPLOYEE_INACTIVE", "Status kepegawaian Anda tidak aktif untuk mengajukan cuti")
	}

	lt, err := s.repo.GetLeaveTypeByID(ctx, in.LeaveTypeID)
	if err != nil {
		return nil, mapRepoErr(err, "")
	}
	if !lt.IsActive {
		return nil, mapRepoErr(domain.ErrLeaveTypeInactive, "")
	}
	if in.DayPortion != domain.DayPortionFull && !lt.AllowHalfDay {
		return nil, httpx.Validation(httpx.Detail{Field: "day_portion", Issue: fmt.Sprintf("Jenis cuti %s tidak mendukung pengajuan setengah hari", lt.Name)})
	}
	if lt.DeductsAnnualBalance && st.Year() != en.Year() {
		return nil, httpx.Validation(httpx.Detail{Field: "end_date", Issue: "Pengajuan cuti tahunan lintas tahun harap dipisah menjadi dua pengajuan per tahun buku"})
	}

	workDays, err := s.repo.GetDefaultWorkDays(ctx)
	if err != nil {
		return nil, err
	}
	holidays, err := s.repo.ListHolidayDatesBetween(ctx, in.StartDate, in.EndDate)
	if err != nil {
		return nil, err
	}
	totalDays, _ := domain.CalculateLeaveDays(st, en, in.DayPortion, lt.CountCalendarDays, workDays, holidays)
	if totalDays <= 0 {
		return nil, httpx.Validation(httpx.Detail{Field: "start_date", Issue: "Rentang tanggal yang dipilih tidak mengandung hari kerja aktif (hari libur / akhir pekan)"})
	}
	if !lt.DeductsAnnualBalance && lt.DefaultAnnualQuota > 0 && totalDays > lt.DefaultAnnualQuota {
		return nil, httpx.Validation(httpx.Detail{
			Field: "end_date",
			Issue: fmt.Sprintf("Durasi maksimal untuk %s adalah %.0f hari (pengajuan Anda %.1f hari)", lt.Name, lt.DefaultAnnualQuota, totalDays),
		})
	}
	if lt.RequiresAttachment && totalDays > float64(lt.AttachmentAfterDays) && len(attachData) == 0 && (reuseKey == nil || *reuseKey == "") {
		if lt.AttachmentAfterDays > 0 {
			return nil, httpx.Validation(httpx.Detail{
				Field: "attachment",
				Issue: fmt.Sprintf("%s lebih dari %d hari wajib melampirkan bukti pendukung (PDF/JPG/PNG)", lt.Name, lt.AttachmentAfterDays),
			})
		}
		return nil, httpx.Validation(httpx.Detail{
			Field: "attachment",
			Issue: fmt.Sprintf("%s wajib melampirkan bukti pendukung (PDF/JPG/PNG)", lt.Name),
		})
	}

	var excludeID *uuid.UUID
	if revisingOld != nil {
		id := revisingOld.ID
		excludeID = &id
	}
	overlap, err := s.repo.HasOverlappingLeave(ctx, emp.EmployeeID, in.StartDate, in.EndDate, excludeID)
	if err != nil {
		return nil, err
	}
	if overlap {
		return nil, mapRepoErr(domain.ErrOverlappingLeave, "")
	}

	var uploadedKey *string
	finalKey := reuseKey
	finalName := reuseName
	if len(attachData) > 0 {
		key, err := s.uploadAttachment(ctx, emp.EmployeeID, attachData, attachMime)
		if err != nil {
			return nil, err
		}
		uploadedKey = &key
		finalKey = &key
		finalName = sanitizeFileName(attachName)
	}

	nowLocal := s.nowWIB()
	todayStr := nowLocal.Format("2006-01-02")
	slaHolidays, err := s.repo.ListHolidayDatesBetween(ctx, todayStr, nowLocal.AddDate(0, 0, 14).Format("2006-01-02"))
	if err != nil {
		slaHolidays = map[string]bool{}
	}

	var (
		created        *domain.LeaveRequest
		notifyToEmail  string
		notifyToName   string
		notifyHR       bool
		delegatedLabel string
	)

	err = s.repo.WithTx(ctx, func(tx domain.Repository) error {
		// Kunci transaksi per karyawan agar cek overlap & revisi ganda benar-benar serial dan bebas race condition.
		if err := tx.LockEmployeeTx(ctx, emp.EmployeeID); err != nil {
			return err
		}

		// Jika sedang merevisi pengajuan lama, kunci & verifikasi ulang status pengajuan lama di dalam transaksi.
		if revisingOld != nil {
			lockedOld, err := tx.GetLeaveRequestByIDForUpdate(ctx, revisingOld.ID)
			if err != nil {
				return mapRepoErr(err, "")
			}
			if lockedOld.EmployeeID != emp.EmployeeID {
				return httpx.ErrForbidden
			}
			if lockedOld.Status != domain.StatusPendingManager && lockedOld.Status != domain.StatusPendingHR {
				return mapRepoErr(domain.ErrCannotRevise, "")
			}
			if err := s.cancelPendingInTx(ctx, tx, lockedOld, actorUserID, "Direvisi oleh pemohon"); err != nil {
				return err
			}
		}

		// Cek overlap secara atomik di dalam transaksi setelah lock karyawan diperoleh.
		overlapTx, err := tx.HasOverlappingLeave(ctx, emp.EmployeeID, in.StartDate, in.EndDate, excludeID)
		if err != nil {
			return err
		}
		if overlapTx {
			return mapRepoErr(domain.ErrOverlappingLeave, "")
		}

		// Kunci & reservasi pending_days untuk jenis cuti yang memotong saldo tahunan.
		if lt.DeductsAnnualBalance {
			annualType, err := tx.GetLeaveTypeByCode(ctx, domain.AnnualLeaveCode)
			if err != nil {
				return mapRepoErr(err, "")
			}
			bal, err := s.ensureEmployeeAnnualBalance(ctx, tx, emp, annualType, st.Year(), &actorUserID)
			if err != nil {
				return err
			}
			avail := domain.Round2(bal.EntitledDays - bal.UsedDays - bal.PendingDays - bal.ExpiredDays)
			if avail < totalDays {
				return httpx.NewError(409, "INSUFFICIENT_LEAVE_BALANCE",
					fmt.Sprintf("Saldo cuti tahunan tersisa %.2f hari, tidak cukup untuk pengajuan %.2f hari", avail, totalDays))
			}
			if _, err := tx.UpdateBalanceTotals(ctx, bal.ID, bal.EntitledDays, bal.UsedDays, domain.Round2(bal.PendingDays+totalDays), bal.ExpiredDays); err != nil {
				return err
			}
		}

		// Tentukan routing Approval Level 1 (Manager / Delegasi / Eskalasi) -> Level 2 (HR).
		status := domain.StatusPendingHR
		step1 := &domain.ApprovalStep{
			RequestType:  domain.ReqTypeLeave,
			StepOrder:    1,
			ApproverRole: domain.RoleManager,
			Decision:     domain.StepSkipped,
			Notes:        "Pemohon tidak memiliki atasan langsung",
		}
		step2 := &domain.ApprovalStep{
			RequestType:  domain.ReqTypeLeave,
			StepOrder:    2,
			ApproverRole: domain.RoleHR,
			Decision:     domain.StepPending,
		}

		if emp.ManagerEmployeeID != nil && emp.ManagerUserID != nil && (emp.ManagerStatus == "ACTIVE" || emp.ManagerStatus == "PROBATION") && *emp.ManagerEmployeeID != emp.EmployeeID {
			origMgrUID := *emp.ManagerUserID
			step1.OriginalApproverID = &origMgrUID
			slaDue := domain.ComputeSLADueAt(s.now(), domain.SLAWorkingHours, workDays, slaHolidays)

			del, delErr := tx.GetActiveDelegation(ctx, *emp.ManagerEmployeeID, todayStr)
			if delErr == nil && del != nil && del.DelegateeUserID != nil && del.DelegateeEmployeeID != emp.EmployeeID {
				// Ada delegasi aktif -> arahkan Step 1 ke delegatee dengan label delegasi.
				delUID := *del.DelegateeUserID
				status = domain.StatusPendingManager
				step1.AssignedApproverID = &delUID
				step1.IsDelegated = true
				step1.Decision = domain.StepPending
				step1.Notes = fmt.Sprintf("Atas nama %s (Delegasi aktif %s s.d. %s)", emp.ManagerName, del.StartDate, del.EndDate)
				step1.SLADueAt = &slaDue
				notifyToEmail = del.DelegateeEmail
				notifyToName = del.DelegateeName
				delegatedLabel = fmt.Sprintf(" (Atas Nama %s)", emp.ManagerName)
			} else {
				mgrOnLeave, _ := tx.IsEmployeeOnApprovedLeave(ctx, *emp.ManagerEmployeeID, todayStr)
				if mgrOnLeave {
					// Atasan sedang cuti tanpa delegasi -> langsung eskalasi ke HR agar tidak macet.
					status = domain.StatusPendingHR
					nowT := s.now()
					step1.AssignedApproverID = &origMgrUID
					step1.IsEscalated = true
					step1.Decision = domain.StepSkipped
					step1.Notes = "Atasan sedang cuti tanpa delegasi aktif; langsung dieskalasikan ke HR"
					step1.ActedAt = &nowT
					step2.IsEscalated = true
					notifyHR = true
				} else {
					status = domain.StatusPendingManager
					step1.AssignedApproverID = &origMgrUID
					step1.Decision = domain.StepPending
					step1.Notes = ""
					step1.SLADueAt = &slaDue
					notifyToEmail = emp.ManagerEmail
					notifyToName = emp.ManagerName
				}
			}
		} else {
			nowT := s.now()
			step1.ActedAt = &nowT
			notifyHR = true
		}

		req := &domain.LeaveRequest{
			EmployeeID:       emp.EmployeeID,
			LeaveTypeID:      lt.ID,
			StartDate:        in.StartDate,
			EndDate:          in.EndDate,
			DayPortion:       in.DayPortion,
			TotalWorkingDays: totalDays,
			Reason:           in.Reason,
			AttachmentKey:    finalKey,
			AttachmentName:   finalName,
			Status:           status,
		}
		if revisingOld != nil {
			pid := revisingOld.ID
			req.ParentRequestID = &pid
		}

		created, err = tx.CreateLeaveRequest(ctx, req)
		if err != nil {
			return err
		}
		step1.RequestID = created.ID
		step2.RequestID = created.ID
		if _, err := tx.CreateApprovalStep(ctx, step1); err != nil {
			return err
		}
		if _, err := tx.CreateApprovalStep(ctx, step2); err != nil {
			return err
		}

		steps, err := tx.ListApprovalSteps(ctx, domain.ReqTypeLeave, created.ID)
		if err != nil {
			return err
		}
		created.Steps = steps

		action := "LEAVE_REQUEST_CREATED"
		if revisingOld != nil {
			action = "LEAVE_REQUEST_REVISED"
		}
		return tx.LogAudit(ctx, audit.Entry{
			ActorUserID: &actorUserID, Action: action,
			EntityType: "LEAVE", EntityID: &created.ID,
			NewValues: map[string]any{
				"leave_type": lt.Code, "start_date": created.StartDate, "end_date": created.EndDate,
				"total_working_days": created.TotalWorkingDays, "status": created.Status,
				"is_delegated": step1.IsDelegated, "is_escalated": step1.IsEscalated,
			},
		})
	})
	if err != nil {
		if uploadedKey != nil {
			s.cleanupObject(ctx, *uploadedKey)
		}
		return nil, err
	}

	inboxURL := s.appLink("/approvals")
	if notifyToEmail != "" {
		s.notify(
			notifyToEmail,
			fmt.Sprintf("Pengajuan Cuti Menunggu Persetujuan%s — %s", delegatedLabel, emp.FullName),
			fmt.Sprintf("Halo %s,\n\n%s mengajukan %s pada %s s.d. %s (%.2f hari).\nAlasan: %s\n\nSilakan tinjau melalui Approval Inbox:\n%s\n\nRanah HRIS\n",
				notifyToName, emp.FullName, lt.Name, created.StartDate, created.EndDate, created.TotalWorkingDays, created.Reason, inboxURL),
		)
	} else if notifyHR {
		s.notifyHRTeam(ctx,
			fmt.Sprintf("Pengajuan Cuti Menunggu HR — %s", emp.FullName),
			fmt.Sprintf("%s mengajukan %s pada %s s.d. %s (%.2f hari).\nSilakan tinjau melalui Approval Inbox:\n%s",
				emp.FullName, lt.Name, created.StartDate, created.EndDate, created.TotalWorkingDays, inboxURL),
		)
	}
	return created, nil
}

func (s *Service) ListRequests(ctx context.Context, scope rbac.ResolvedScope, actorUserID uuid.UUID, f domain.LeaveRequestFilter, p httpx.PageRequest) ([]domain.LeaveRequest, int, error) {
	if len(f.Search) > 100 {
		f.Search = f.Search[:100]
	}
	return s.repo.ListLeaveRequests(ctx, scope, actorUserID, f, p)
}

func (s *Service) GetRequest(ctx context.Context, scope rbac.ResolvedScope, actorUserID, id uuid.UUID) (*domain.LeaveRequest, error) {
	req, err := s.repo.GetLeaveRequestByIDScoped(ctx, scope, actorUserID, id)
	if err != nil {
		return nil, mapRepoErr(err, "")
	}
	return req, nil
}

func (s *Service) GetAttachmentURL(ctx context.Context, scope rbac.ResolvedScope, actorUserID, id uuid.UUID) (string, error) {
	req, err := s.repo.GetLeaveRequestByIDScoped(ctx, scope, actorUserID, id)
	if err != nil {
		return "", mapRepoErr(err, "")
	}
	if req.AttachmentKey == nil || *req.AttachmentKey == "" {
		return "", httpx.ErrNotFound
	}
	dlName := req.AttachmentName
	if dlName == "" {
		dlName = fmt.Sprintf("lampiran-cuti-%s%s", req.StartDate, filepath.Ext(*req.AttachmentKey))
	}
	url, err := s.docStore.PresignGet(ctx, *req.AttachmentKey, dlName, 3*time.Minute)
	if errors.Is(err, storage.ErrNotConfigured) {
		return "", httpx.NewError(503, "STORAGE_UNAVAILABLE", "Object storage lampiran cuti belum aktif")
	}
	if err != nil {
		return "", err
	}
	if err := s.repo.LogAudit(ctx, audit.Entry{
		ActorUserID: &actorUserID, Action: "LEAVE_ATTACHMENT_VIEWED",
		EntityType: "LEAVE", EntityID: &req.ID,
		NewValues: map[string]any{"employee_id": req.EmployeeID.String(), "start_date": req.StartDate},
	}); err != nil {
		slog.Error("gagal mencatat audit LEAVE_ATTACHMENT_VIEWED", "err", err)
	}
	return url, nil
}

func (s *Service) DecideRequest(ctx context.Context, principal *rbac.Principal, id uuid.UUID, in domain.DecisionInput) (*domain.LeaveRequest, error) {
	if d := domain.ValidateDecisionInput(&in); len(d) > 0 {
		return nil, httpx.Validation(d...)
	}
	req, err := s.repo.GetLeaveRequestByID(ctx, id)
	if err != nil {
		return nil, mapRepoErr(err, "")
	}
	emp, err := s.repo.GetEmployeeContextByID(ctx, req.EmployeeID)
	if err != nil {
		return nil, mapRepoErr(err, "")
	}
	// Anti Self-Approval absolut
	if emp.UserID != nil && *emp.UserID == principal.UserID {
		return nil, mapRepoErr(domain.ErrSelfApproval, "")
	}

	var updated *domain.LeaveRequest
	var notifyHR bool
	var notifyEmpSubject, notifyEmpBody string

	err = s.repo.WithTx(ctx, func(tx domain.Repository) error {
		cur, err := tx.GetLeaveRequestByIDForUpdate(ctx, id)
		if err != nil {
			return mapRepoErr(err, "")
		}

		switch cur.Status {
		case domain.StatusPendingManager:
			step, err := tx.GetPendingStep(ctx, domain.ReqTypeLeave, cur.ID)
			if err != nil {
				return mapRepoErr(domain.ErrAlreadyDecided, "")
			}
			if step.ApproverRole != domain.RoleManager {
				return mapRepoErr(domain.ErrNotAuthorizedStep, "")
			}
			authorized := false
			if step.AssignedApproverID != nil && *step.AssignedApproverID == principal.UserID {
				authorized = true
			} else if principal.ScopeFor("leave.approve.manager") == rbac.ScopeAll {
				authorized = true
			} else if principal.ScopeFor("leave.approve.manager") == rbac.ScopeDirectReports &&
				step.OriginalApproverID != nil && *step.OriginalApproverID == principal.UserID {
				authorized = true
			}
			if !authorized {
				return mapRepoErr(domain.ErrNotAuthorizedStep, "")
			}

			if err := tx.UpdateApprovalStepDecision(ctx, step.ID, in.Decision, &principal.UserID, in.Notes, false); err != nil {
				return mapRepoErr(err, "")
			}
			if in.Decision == domain.StepApproved {
				updated, err = tx.UpdateLeaveRequestStatusIf(ctx, cur.ID, domain.StatusPendingManager, domain.StatusPendingHR, "")
				if err != nil {
					return mapRepoErr(err, "")
				}
				notifyHR = true
				return tx.LogAudit(ctx, audit.Entry{
					ActorUserID: &principal.UserID, Action: "LEAVE_STEP_APPROVED",
					EntityType: "LEAVE", EntityID: &cur.ID,
					NewValues: map[string]any{"step": "MANAGER", "is_delegated": step.IsDelegated, "notes": in.Notes},
				})
			}
			// Rejected by Manager -> skip HR step, release pending_days
			if hrStep, err := tx.GetPendingStep(ctx, domain.ReqTypeLeave, cur.ID); err == nil {
				_ = tx.UpdateApprovalStepDecision(ctx, hrStep.ID, domain.StepSkipped, &principal.UserID, "Ditolak pada tahap atasan", false)
			}
			if cur.DeductsAnnual {
				if err := s.releasePendingInTx(ctx, tx, emp, cur); err != nil {
					return err
				}
			}
			updated, err = tx.UpdateLeaveRequestStatusIf(ctx, cur.ID, domain.StatusPendingManager, domain.StatusRejected, "")
			if err != nil {
				return mapRepoErr(err, "")
			}
			notifyEmpSubject = fmt.Sprintf("Pengajuan Cuti Ditolak (%s)", cur.StartDate)
			notifyEmpBody = fmt.Sprintf("Halo %s,\n\nPengajuan %s (%s s.d. %s) ditolak oleh %s.\nCatatan: %s\n\nRanah HRIS\n",
				emp.FullName, cur.LeaveTypeName, cur.StartDate, cur.EndDate, principal.FullName, in.Notes)
			return tx.LogAudit(ctx, audit.Entry{
				ActorUserID: &principal.UserID, Action: "LEAVE_REJECTED",
				EntityType: "LEAVE", EntityID: &cur.ID,
				NewValues: map[string]any{"step": "MANAGER", "notes": in.Notes},
			})

		case domain.StatusPendingHR:
			if !principal.Can("leave.approve.hr") {
				return mapRepoErr(domain.ErrNotAuthorizedStep, "")
			}
			step, err := tx.GetPendingStep(ctx, domain.ReqTypeLeave, cur.ID)
			if err != nil {
				return mapRepoErr(domain.ErrAlreadyDecided, "")
			}
			if err := tx.UpdateApprovalStepDecision(ctx, step.ID, in.Decision, &principal.UserID, in.Notes, false); err != nil {
				return mapRepoErr(err, "")
			}
			if in.Decision == domain.StepApproved {
				if cur.DeductsAnnual {
					if err := s.finalizeDeductionInTx(ctx, tx, emp, cur, principal.UserID); err != nil {
						return err
					}
				}
				syncDates, err := s.computeSyncDates(ctx, tx, cur)
				if err != nil {
					return err
				}
				note := fmt.Sprintf("Sinkronisasi otomatis: %s (%s s.d. %s)", cur.LeaveTypeName, cur.StartDate, cur.EndDate)
				if cur.DayPortion != domain.DayPortionFull {
					note += " (Setengah hari)"
				}
				if err := tx.SyncApprovedLeaveAttendance(ctx, cur.EmployeeID, syncDates, cur.AttendanceStatus, note); err != nil {
					return err
				}
				updated, err = tx.UpdateLeaveRequestStatusIf(ctx, cur.ID, domain.StatusPendingHR, domain.StatusApproved, "")
				if err != nil {
					return mapRepoErr(err, "")
				}
				notifyEmpSubject = fmt.Sprintf("Pengajuan Cuti Disetujui (%s)", cur.StartDate)
				notifyEmpBody = fmt.Sprintf("Halo %s,\n\nPengajuan %s (%s s.d. %s · %.2f hari) telah disetujui penuh oleh HR (%s) dan otomatis tercatat di kalender kehadiran.\n\nRanah HRIS\n",
					emp.FullName, cur.LeaveTypeName, cur.StartDate, cur.EndDate, cur.TotalWorkingDays, principal.FullName)
				return tx.LogAudit(ctx, audit.Entry{
					ActorUserID: &principal.UserID, Action: "LEAVE_APPROVED",
					EntityType: "LEAVE", EntityID: &cur.ID,
					NewValues: map[string]any{
						"employee_id": cur.EmployeeID.String(), "leave_type": cur.LeaveTypeCode,
						"total_working_days": cur.TotalWorkingDays, "synced_dates": len(syncDates), "notes": in.Notes,
					},
				})
			}
			// Rejected by HR -> release pending_days
			if cur.DeductsAnnual {
				if err := s.releasePendingInTx(ctx, tx, emp, cur); err != nil {
					return err
				}
			}
			updated, err = tx.UpdateLeaveRequestStatusIf(ctx, cur.ID, domain.StatusPendingHR, domain.StatusRejected, "")
			if err != nil {
				return mapRepoErr(err, "")
			}
			notifyEmpSubject = fmt.Sprintf("Pengajuan Cuti Ditolak HR (%s)", cur.StartDate)
			notifyEmpBody = fmt.Sprintf("Halo %s,\n\nPengajuan %s (%s s.d. %s) ditolak oleh HR (%s).\nCatatan: %s\n\nRanah HRIS\n",
				emp.FullName, cur.LeaveTypeName, cur.StartDate, cur.EndDate, principal.FullName, in.Notes)
			return tx.LogAudit(ctx, audit.Entry{
				ActorUserID: &principal.UserID, Action: "LEAVE_REJECTED",
				EntityType: "LEAVE", EntityID: &cur.ID,
				NewValues: map[string]any{"step": "HR", "notes": in.Notes},
			})

		case domain.StatusCancelRequested:
			if !principal.Can("leave.approve.hr") && !principal.Can("leave.manage") {
				return mapRepoErr(domain.ErrNotAuthorizedStep, "")
			}
			if in.Decision == domain.StepApproved {
				updated, err = tx.UpdateLeaveRequestStatusIf(ctx, cur.ID, domain.StatusCancelRequested, domain.StatusCancelled, "")
				if err != nil {
					return mapRepoErr(err, "")
				}
				if err := s.refundApprovedLeaveInTx(ctx, tx, emp, cur, principal.UserID, in.Notes); err != nil {
					return err
				}
				notifyEmpSubject = fmt.Sprintf("Pembatalan Cuti Disetujui (%s)", cur.StartDate)
				notifyEmpBody = fmt.Sprintf("Halo %s,\n\nPermintaan pembatalan %s (%s s.d. %s) telah disetujui HR. Saldo cuti telah dikembalikan.\n\nRanah HRIS\n",
					emp.FullName, cur.LeaveTypeName, cur.StartDate, cur.EndDate)
				return tx.LogAudit(ctx, audit.Entry{
					ActorUserID: &principal.UserID, Action: "LEAVE_CANCELLED",
					EntityType: "LEAVE", EntityID: &cur.ID,
					NewValues: map[string]any{"refunded_days": cur.TotalWorkingDays, "notes": in.Notes},
				})
			}
			// Reject cancellation -> keep APPROVED
			updated, err = tx.UpdateLeaveRequestStatusIf(ctx, cur.ID, domain.StatusCancelRequested, domain.StatusApproved, "")
			if err != nil {
				return mapRepoErr(err, "")
			}
			return tx.LogAudit(ctx, audit.Entry{
				ActorUserID: &principal.UserID, Action: "LEAVE_CANCEL_REJECTED",
				EntityType: "LEAVE", EntityID: &cur.ID,
				NewValues: map[string]any{"notes": in.Notes},
			})

		default:
			return mapRepoErr(domain.ErrAlreadyDecided, "")
		}
	})
	if err != nil {
		return nil, err
	}

	if notifyHR {
		s.notifyHRTeam(ctx,
			fmt.Sprintf("Pengajuan Cuti Menunggu Finalisasi HR — %s", emp.FullName),
			fmt.Sprintf("%s mengajukan %s (%s s.d. %s · %.2f hari) dan telah disetujui atasan.\nTinjau di Approval Inbox:\n%s",
				emp.FullName, updated.LeaveTypeName, updated.StartDate, updated.EndDate, updated.TotalWorkingDays, s.appLink("/approvals")),
		)
	}
	if notifyEmpSubject != "" && emp.Email != "" {
		s.notify(emp.Email, notifyEmpSubject, notifyEmpBody)
	}
	return updated, nil
}

func (s *Service) CancelRequest(ctx context.Context, principal *rbac.Principal, id uuid.UUID, in domain.CancelInput) (*domain.LeaveRequest, error) {
	in.Reason = strings.TrimSpace(in.Reason)
	if utf8.RuneCountInString(in.Reason) > 500 {
		return nil, httpx.Validation(httpx.Detail{Field: "reason", Issue: "Alasan pembatalan maksimal 500 karakter"})
	}

	req, err := s.repo.GetLeaveRequestByID(ctx, id)
	if err != nil {
		return nil, mapRepoErr(err, "")
	}
	emp, err := s.repo.GetEmployeeContextByID(ctx, req.EmployeeID)
	if err != nil {
		return nil, mapRepoErr(err, "")
	}
	isOwner := emp.UserID != nil && *emp.UserID == principal.UserID
	isManagerHR := principal.Can("leave.manage")
	if !isOwner && !isManagerHR {
		return nil, httpx.ErrForbidden
	}

	var updated *domain.LeaveRequest
	var notifyHR bool

	err = s.repo.WithTx(ctx, func(tx domain.Repository) error {
		cur, err := tx.GetLeaveRequestByIDForUpdate(ctx, id)
		if err != nil {
			return mapRepoErr(err, "")
		}
		switch cur.Status {
		case domain.StatusPendingManager, domain.StatusPendingHR:
			if err := s.cancelPendingInTx(ctx, tx, cur, principal.UserID, in.Reason); err != nil {
				return err
			}
			updated, err = tx.GetLeaveRequestByID(ctx, cur.ID)
			if err != nil {
				return err
			}
			return tx.LogAudit(ctx, audit.Entry{
				ActorUserID: &principal.UserID, Action: "LEAVE_CANCELLED",
				EntityType: "LEAVE", EntityID: &cur.ID,
				NewValues: map[string]any{"previous_status": cur.Status, "reason": in.Reason},
			})

		case domain.StatusApproved:
			if utf8.RuneCountInString(in.Reason) < 3 {
				return httpx.Validation(httpx.Detail{Field: "reason", Issue: "Alasan pembatalan cuti yang sudah disetujui wajib diisi minimal 3 karakter"})
			}
			// Segregation of Duties: HR tidak dapat langsung self-cancel & self-refund cuti APPROVED miliknya sendiri!
			if isManagerHR && !isOwner {
				updated, err = tx.UpdateLeaveRequestStatusIf(ctx, cur.ID, domain.StatusApproved, domain.StatusCancelled, in.Reason)
				if err != nil {
					return mapRepoErr(err, "")
				}
				if err := s.refundApprovedLeaveInTx(ctx, tx, emp, cur, principal.UserID, in.Reason); err != nil {
					return err
				}
				return tx.LogAudit(ctx, audit.Entry{
					ActorUserID: &principal.UserID, Action: "LEAVE_CANCELLED",
					EntityType: "LEAVE", EntityID: &cur.ID, Severity: audit.SeverityHigh,
					NewValues: map[string]any{"previous_status": cur.Status, "refunded_days": cur.TotalWorkingDays, "reason": in.Reason},
				})
			}
			// Pemohon mengajukan permintaan pembatalan ke HR bila tanggal cuti belum lewat & belum melewati cut-off absensi tgl 20.
			nowWIB := s.nowWIB()
			todayStr := nowWIB.Format("2006-01-02")
			if cur.StartDate < todayStr {
				return httpx.NewError(409, "CANNOT_CANCEL_PAST_LEAVE", "Tanggal cuti sudah berlangsung atau lewat; hubungi HR untuk pembatalan manual")
			}
			// Periode cut-off aktif dimulai tgl 21 bulan lalu (bila hari ini <= 20) atau tgl 21 bulan ini (bila hari ini > 20).
			var cutoffStart time.Time
			if nowWIB.Day() <= 20 {
				cutoffStart = time.Date(nowWIB.Year(), nowWIB.Month()-1, 21, 0, 0, 0, 0, nowWIB.Location())
			} else {
				cutoffStart = time.Date(nowWIB.Year(), nowWIB.Month(), 21, 0, 0, 0, 0, nowWIB.Location())
			}
			if cur.StartDate < cutoffStart.Format("2006-01-02") {
				return httpx.NewError(409, "ATTENDANCE_PERIOD_CLOSED", "Tanggal cuti termasuk dalam periode cut-off absensi yang telah ditutup")
			}
			updated, err = tx.UpdateLeaveRequestStatusIf(ctx, cur.ID, domain.StatusApproved, domain.StatusCancelRequested, in.Reason)
			if err != nil {
				return mapRepoErr(err, "")
			}
			notifyHR = true
			return tx.LogAudit(ctx, audit.Entry{
				ActorUserID: &principal.UserID, Action: "LEAVE_CANCEL_REQUESTED",
				EntityType: "LEAVE", EntityID: &cur.ID,
				NewValues: map[string]any{"reason": in.Reason},
			})

		default:
			return mapRepoErr(domain.ErrCannotCancel, "")
		}
	})
	if err != nil {
		return nil, err
	}
	if notifyHR {
		s.notifyHRTeam(ctx,
			fmt.Sprintf("Permintaan Pembatalan Cuti — %s", emp.FullName),
			fmt.Sprintf("%s meminta pembatalan %s (%s s.d. %s).\nAlasan: %s\n\nKonfirmasi di Approval Inbox:\n%s",
				emp.FullName, updated.LeaveTypeName, updated.StartDate, updated.EndDate, in.Reason, s.appLink("/approvals")),
		)
	}
	return updated, nil
}

// --- Transaction Helpers ---

func (s *Service) cancelPendingInTx(ctx context.Context, tx domain.Repository, cur *domain.LeaveRequest, actor uuid.UUID, reason string) error {
	if _, err := tx.UpdateLeaveRequestStatusIf(ctx, cur.ID, cur.Status, domain.StatusCancelled, reason); err != nil {
		return mapRepoErr(err, "")
	}
	steps, err := tx.ListApprovalSteps(ctx, domain.ReqTypeLeave, cur.ID)
	if err != nil {
		return err
	}
	for _, st := range steps {
		if st.Decision == domain.StepPending {
			_ = tx.UpdateApprovalStepDecision(ctx, st.ID, domain.StepSkipped, &actor, "Dibatalkan", false)
		}
	}
	if cur.DeductsAnnual {
		emp, err := tx.GetEmployeeContextByID(ctx, cur.EmployeeID)
		if err != nil {
			return err
		}
		if err := s.releasePendingInTx(ctx, tx, emp, cur); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) releasePendingInTx(ctx context.Context, tx domain.Repository, emp *domain.EmployeeContext, cur *domain.LeaveRequest) error {
	st, err := time.Parse("2006-01-02", cur.StartDate)
	if err != nil {
		return err
	}
	annualType, err := tx.GetLeaveTypeByCode(ctx, domain.AnnualLeaveCode)
	if err != nil {
		return err
	}
	bal, err := s.ensureEmployeeAnnualBalance(ctx, tx, emp, annualType, st.Year(), nil)
	if err != nil {
		return err
	}
	newPending := domain.Round2(bal.PendingDays - cur.TotalWorkingDays)
	if newPending < 0 {
		newPending = 0
	}
	_, err = tx.UpdateBalanceTotals(ctx, bal.ID, bal.EntitledDays, bal.UsedDays, newPending, bal.ExpiredDays)
	return err
}

func (s *Service) finalizeDeductionInTx(ctx context.Context, tx domain.Repository, emp *domain.EmployeeContext, cur *domain.LeaveRequest, actor uuid.UUID) error {
	st, err := time.Parse("2006-01-02", cur.StartDate)
	if err != nil {
		return err
	}
	annualType, err := tx.GetLeaveTypeByCode(ctx, domain.AnnualLeaveCode)
	if err != nil {
		return err
	}
	bal, err := s.ensureEmployeeAnnualBalance(ctx, tx, emp, annualType, st.Year(), &actor)
	if err != nil {
		return err
	}
	newPending := domain.Round2(bal.PendingDays - cur.TotalWorkingDays)
	if newPending < 0 {
		newPending = 0
	}
	newUsed := domain.Round2(bal.UsedDays + cur.TotalWorkingDays)
	if _, err := tx.UpdateBalanceTotals(ctx, bal.ID, bal.EntitledDays, newUsed, newPending, bal.ExpiredDays); err != nil {
		return err
	}
	reqID := cur.ID
	note := fmt.Sprintf("Pemakaian %s (%s s.d. %s)", cur.LeaveTypeName, cur.StartDate, cur.EndDate)
	_, err = tx.AppendLedger(ctx, bal.ID, &reqID, nil, domain.LedgerDeduction, -cur.TotalWorkingDays, note, &actor)
	return err
}

func (s *Service) refundApprovedLeaveInTx(ctx context.Context, tx domain.Repository, emp *domain.EmployeeContext, cur *domain.LeaveRequest, actor uuid.UUID, reason string) error {
	if cur.DeductsAnnual {
		st, err := time.Parse("2006-01-02", cur.StartDate)
		if err != nil {
			return err
		}
		annualType, err := tx.GetLeaveTypeByCode(ctx, domain.AnnualLeaveCode)
		if err != nil {
			return err
		}
		bal, err := s.ensureEmployeeAnnualBalance(ctx, tx, emp, annualType, st.Year(), &actor)
		if err != nil {
			return err
		}
		newUsed := domain.Round2(bal.UsedDays - cur.TotalWorkingDays)
		if newUsed < 0 {
			newUsed = 0
		}
		if _, err := tx.UpdateBalanceTotals(ctx, bal.ID, bal.EntitledDays, newUsed, bal.PendingDays, bal.ExpiredDays); err != nil {
			return err
		}
		reqID := cur.ID
		note := fmt.Sprintf("Pengembalian saldo pembatalan %s (%s s.d. %s)", cur.LeaveTypeName, cur.StartDate, cur.EndDate)
		if reason != "" {
			note += " — " + reason
		}
		if _, err := tx.AppendLedger(ctx, bal.ID, &reqID, nil, domain.LedgerRefund, cur.TotalWorkingDays, note, &actor); err != nil {
			return err
		}
	}
	syncDates, err := s.computeSyncDates(ctx, tx, cur)
	if err != nil {
		return err
	}
	return tx.ClearSyncedLeaveAttendance(ctx, cur.EmployeeID, syncDates)
}

func (s *Service) computeSyncDates(ctx context.Context, tx domain.Repository, cur *domain.LeaveRequest) ([]string, error) {
	st, err := time.Parse("2006-01-02", cur.StartDate)
	if err != nil {
		return nil, err
	}
	en, err := time.Parse("2006-01-02", cur.EndDate)
	if err != nil {
		return nil, err
	}
	lt, err := tx.GetLeaveTypeByID(ctx, cur.LeaveTypeID)
	if err != nil {
		return nil, err
	}
	workDays, err := tx.GetDefaultWorkDays(ctx)
	if err != nil {
		return nil, err
	}
	holidays, err := tx.ListHolidayDatesBetween(ctx, cur.StartDate, cur.EndDate)
	if err != nil {
		return nil, err
	}
	_, dates := domain.CalculateLeaveDays(st, en, cur.DayPortion, lt.CountCalendarDays, workDays, holidays)
	return dates, nil
}

func (s *Service) notifyHRTeam(ctx context.Context, subject, body string) {
	hrList, err := s.repo.ListHRRecipients(ctx)
	if err != nil {
		return
	}
	for _, hr := range hrList {
		s.notify(hr.Email, subject, fmt.Sprintf("Halo %s,\n\n%s\n\nRanah HRIS\n", hr.FullName, body))
	}
}

func (s *Service) uploadAttachment(ctx context.Context, empID uuid.UUID, data []byte, mime string) (string, error) {
	ext := ".pdf"
	switch mime {
	case "image/jpeg":
		ext = ".jpg"
	case "image/png":
		ext = ".png"
	}
	objID, err := uuid.NewV7()
	if err != nil {
		return "", err
	}
	key := fmt.Sprintf("leave-attachments/%s/%s%s", empID, objID, ext)
	if err := s.docStore.Put(ctx, key, data, mime); err != nil {
		if errors.Is(err, storage.ErrNotConfigured) {
			return "", httpx.NewError(503, "STORAGE_UNAVAILABLE", "Layanan penyimpanan lampiran belum aktif")
		}
		return "", err
	}
	return key, nil
}

func (s *Service) cleanupObject(ctx context.Context, key string) {
	cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := s.docStore.Delete(cleanCtx, key); err != nil {
		slog.Warn("gagal menghapus orphan lampiran cuti", "key", key, "err", err)
	}
}

func sanitizeFileName(name string) string {
	base := filepath.Base(strings.TrimSpace(name))
	base = strings.NewReplacer(`"`, "", `;`, "", "\r", "", "\n", "", `\`, "").Replace(base)
	if base == "." || base == "/" || base == "" {
		return "lampiran"
	}
	if len(base) > 200 {
		base = base[:200]
	}
	return base
}
