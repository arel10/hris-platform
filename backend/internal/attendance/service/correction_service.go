package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"hris/internal/attendance/domain"
	"hris/internal/audit"
	"hris/internal/httpx"
	"hris/internal/rbac"
	"hris/internal/storage"
)

func (s *Service) CreateCorrection(ctx context.Context, actorUserID uuid.UUID, in domain.CorrectionInput, attachData []byte, attachName string) (*domain.AttendanceCorrection, error) {
	in.AttendanceDate = strings.TrimSpace(in.AttendanceDate)
	in.Reason = strings.TrimSpace(in.Reason)

	var details []httpx.Detail
	parsedDate, err := time.Parse("2006-01-02", in.AttendanceDate)
	if err != nil {
		details = append(details, httpx.Detail{Field: "attendance_date", Issue: "Format tanggal harus YYYY-MM-DD"})
	}
	if in.RequestedCheckIn == nil && in.RequestedCheckOut == nil {
		details = append(details, httpx.Detail{Field: "requested_check_in", Issue: "Isi minimal jam masuk atau jam pulang usulan"})
	}
	if in.RequestedCheckIn != nil && in.RequestedCheckOut != nil && in.RequestedCheckOut.Before(*in.RequestedCheckIn) {
		details = append(details, httpx.Detail{Field: "requested_check_out", Issue: "Jam pulang usulan harus setelah jam masuk"})
	}
	if n := utf8.RuneCountInString(in.Reason); n < 5 || n > 500 {
		details = append(details, httpx.Detail{Field: "reason", Issue: "Alasan koreksi harus 5–500 karakter"})
	}
	var attachMime string
	if len(attachData) > 0 {
		if len(attachData) > domain.MaxUploadBytes {
			details = append(details, httpx.Detail{Field: "attachment", Issue: "Ukuran lampiran maksimal 5 MB"})
		} else if m, ok := domain.DetectAttachmentMime(attachData); !ok {
			details = append(details, httpx.Detail{Field: "attachment", Issue: "Format lampiran harus PDF, JPG, atau PNG"})
		} else {
			attachMime = m
		}
	}
	if len(details) > 0 {
		return nil, httpx.Validation(details...)
	}

	emp, err := s.repo.GetEmployeeContextByUser(ctx, actorUserID)
	if err != nil {
		return nil, mapRepoErr(err, "")
	}
	loc := loadLocation(officeTimezone(emp))
	today := s.now().In(loc).Format("2006-01-02")
	if parsedDate.Format("2006-01-02") > today {
		return nil, httpx.Validation(httpx.Detail{Field: "attendance_date", Issue: "Tanggal koreksi tidak boleh di masa depan"})
	}

	var existingRecID *uuid.UUID
	if rec, err := s.repo.GetRecordByEmployeeDate(ctx, emp.EmployeeID, in.AttendanceDate); err == nil {
		id := rec.ID
		existingRecID = &id
	} else if !errors.Is(err, domain.ErrNotFound) {
		return nil, err
	}

	var attachKey *string
	cleanName := ""
	if len(attachData) > 0 {
		objID, err := uuid.NewV7()
		if err != nil {
			return nil, err
		}
		ext := ".bin"
		switch attachMime {
		case "application/pdf":
			ext = ".pdf"
		case "image/jpeg":
			ext = ".jpg"
		case "image/png":
			ext = ".png"
		}
		key := fmt.Sprintf("attendance-corrections/%s/%s-%s%s", emp.EmployeeID, in.AttendanceDate, objID, ext)
		if err := s.docStore.Put(ctx, key, attachData, attachMime); err != nil {
			if errors.Is(err, storage.ErrNotConfigured) {
				return nil, httpx.NewError(503, "STORAGE_UNAVAILABLE", "Object storage belum aktif; coba kirim tanpa lampiran")
			}
			return nil, err
		}
		attachKey = &key
		cleanName = domain.SanitizeName(attachName)
	}

	c := &domain.AttendanceCorrection{
		EmployeeID:         emp.EmployeeID,
		AttendanceRecordID: existingRecID,
		AttendanceDate:     in.AttendanceDate,
		RequestedCheckIn:   in.RequestedCheckIn,
		RequestedCheckOut:  in.RequestedCheckOut,
		Reason:             in.Reason,
		AttachmentKey:      attachKey,
		AttachmentName:     cleanName,
	}

	var created *domain.AttendanceCorrection
	err = s.repo.WithTx(ctx, func(tx domain.Repository) error {
		var err error
		created, err = tx.CreateCorrection(ctx, c)
		if err != nil {
			return err
		}
		return tx.LogAudit(ctx, audit.Entry{
			ActorUserID: &actorUserID, Action: "ATTENDANCE_CORRECTION_CREATED",
			EntityType: "ATTENDANCE_CORRECTION", EntityID: &created.ID,
			NewValues: map[string]any{"attendance_date": created.AttendanceDate, "has_attachment": created.HasAttachment},
		})
	})
	if err != nil {
		if attachKey != nil {
			s.cleanupObject(ctx, s.docStore, *attachKey)
		}
		return nil, err
	}
	return created, nil
}

func (s *Service) ListCorrections(ctx context.Context, scope rbac.ResolvedScope, f domain.CorrectionFilter, p httpx.PageRequest) ([]domain.AttendanceCorrection, int, error) {
	if err := validateOptionalDateRange(f.From, f.To); err != nil {
		return nil, 0, err
	}
	return s.repo.ListCorrections(ctx, scope, f, p)
}

func (s *Service) CancelCorrection(ctx context.Context, actorUserID uuid.UUID, id uuid.UUID) (*domain.AttendanceCorrection, error) {
	emp, err := s.repo.GetEmployeeContextByUser(ctx, actorUserID)
	if err != nil {
		return nil, mapRepoErr(err, "")
	}
	var updated *domain.AttendanceCorrection
	err = s.repo.WithTx(ctx, func(tx domain.Repository) error {
		c, err := tx.GetCorrectionByID(ctx, id)
		if err != nil {
			return mapRepoErr(err, "")
		}
		if c.EmployeeID != emp.EmployeeID {
			return httpx.ErrForbidden
		}
		if c.Status != domain.ReqPending {
			return mapRepoErr(domain.ErrCannotCancel, "")
		}
		updated, err = tx.UpdateCorrectionDecision(ctx, id, domain.ReqCancelled, &actorUserID, "Dibatalkan oleh pemohon")
		if err != nil {
			return mapRepoErr(err, "")
		}
		return tx.LogAudit(ctx, audit.Entry{
			ActorUserID: &actorUserID, Action: "ATTENDANCE_CORRECTION_CANCELLED",
			EntityType: "ATTENDANCE_CORRECTION", EntityID: &updated.ID,
		})
	})
	return updated, err
}

func (s *Service) DecideCorrection(ctx context.Context, actorUserID uuid.UUID, actorEmployeeID *uuid.UUID, scope rbac.ResolvedScope, id uuid.UUID, in domain.DecisionInput) (*domain.AttendanceCorrection, error) {
	in.Decision = strings.ToUpper(strings.TrimSpace(in.Decision))
	in.Notes = strings.TrimSpace(in.Notes)
	var details []httpx.Detail
	if in.Decision != domain.ReqApproved && in.Decision != domain.ReqRejected {
		details = append(details, httpx.Detail{Field: "decision", Issue: "Keputusan harus APPROVED atau REJECTED"})
	}
	if in.Decision == domain.ReqRejected && utf8.RuneCountInString(in.Notes) < 3 {
		details = append(details, httpx.Detail{Field: "notes", Issue: "Catatan penolakan minimal 3 karakter"})
	}
	if utf8.RuneCountInString(in.Notes) > 500 {
		details = append(details, httpx.Detail{Field: "notes", Issue: "Catatan maksimal 500 karakter"})
	}
	if len(details) > 0 {
		return nil, httpx.Validation(details...)
	}

	var updated *domain.AttendanceCorrection
	err := s.repo.WithTx(ctx, func(tx domain.Repository) error {
		c, err := tx.GetCorrectionForDecision(ctx, scope, id)
		if err != nil {
			return mapRepoErr(err, "")
		}
		if actorEmployeeID != nil && c.EmployeeID == *actorEmployeeID {
			return mapRepoErr(domain.ErrSelfApproval, "")
		}
		if c.Status != domain.ReqPending {
			return mapRepoErr(domain.ErrAlreadyDecided, "")
		}
		updated, err = tx.UpdateCorrectionDecision(ctx, id, in.Decision, &actorUserID, in.Notes)
		if err != nil {
			return mapRepoErr(err, "")
		}
		if in.Decision == domain.ReqApproved {
			if err := s.applyApprovedCorrection(ctx, tx, c, in.Notes); err != nil {
				return err
			}
		}
		action := "ATTENDANCE_CORRECTION_REJECTED"
		if in.Decision == domain.ReqApproved {
			action = "ATTENDANCE_CORRECTION_APPROVED"
		}
		return tx.LogAudit(ctx, audit.Entry{
			ActorUserID: &actorUserID, Action: action,
			EntityType: "ATTENDANCE_CORRECTION", EntityID: &updated.ID,
			NewValues: map[string]any{"attendance_date": c.AttendanceDate, "employee_id": c.EmployeeID.String(), "notes": in.Notes},
		})
	})
	return updated, err
}

func (s *Service) applyApprovedCorrection(ctx context.Context, tx domain.Repository, c *domain.AttendanceCorrection, decisionNotes string) error {
	emp, err := tx.GetEmployeeContextByID(ctx, c.EmployeeID)
	if err != nil {
		return err
	}
	loc := loadLocation(officeTimezone(emp))
	sched, _ := tx.GetDefaultSchedule(ctx)
	holiday, err := tx.GetHolidayByDate(ctx, c.AttendanceDate)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return err
	}

	existing, err := tx.GetRecordByEmployeeDate(ctx, c.EmployeeID, c.AttendanceDate)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return err
	}

	checkIn := c.RequestedCheckIn
	checkOut := c.RequestedCheckOut
	workMode := domain.WorkModeOffice
	var officeID *uuid.UUID
	if emp.Office != nil {
		id := emp.Office.ID
		officeID = &id
	}
	if existing != nil {
		if checkIn == nil {
			checkIn = existing.CheckInAt
		}
		if checkOut == nil {
			checkOut = existing.CheckOutAt
		}
		workMode = existing.WorkMode
		if existing.OfficeLocationID != nil {
			officeID = existing.OfficeLocationID
		}
	}

	var lateMin int
	status := domain.StatusIncomplete
	if checkIn != nil {
		lateMin, status = computeCheckInStatus(checkIn.In(loc), sched, holiday != nil)
		if checkOut == nil {
			status = domain.StatusIncomplete
		}
	}
	var durationMin int
	if checkIn != nil && checkOut != nil {
		if checkOut.Before(*checkIn) {
			return httpx.Validation(httpx.Detail{Field: "requested_check_out", Issue: "Jam pulang gabungan tidak boleh sebelum jam masuk"})
		}
		durationMin = computeWorkDuration(*checkIn, *checkOut, sched)
	}

	var schedID *uuid.UUID
	if sched != nil {
		id := sched.ID
		schedID = &id
	}
	note := "Koreksi disetujui"
	if decisionNotes != "" {
		note = "Koreksi disetujui: " + decisionNotes
	}

	_, err = tx.UpsertRecordFromCorrection(ctx, &domain.AttendanceRecord{
		EmployeeID:          c.EmployeeID,
		AttendanceDate:      c.AttendanceDate,
		WorkScheduleID:      schedID,
		WorkMode:            workMode,
		CheckInAt:           checkIn,
		CheckOutAt:          checkOut,
		OfficeLocationID:    officeID,
		LateMinutes:         lateMin,
		WorkDurationMinutes: durationMin,
		Status:              status,
		ReviewNotes:         note,
	})
	return err
}

func (s *Service) GetCorrectionAttachmentURL(ctx context.Context, actorUserID uuid.UUID, scope rbac.ResolvedScope, id uuid.UUID) (string, error) {
	c, err := s.repo.GetCorrectionByID(ctx, id)
	if err != nil {
		return "", mapRepoErr(err, "")
	}
	// Verifikasi cakupan akses (SELF / DIRECT_REPORTS / ALL)
	if scope.Type != rbac.ScopeAll {
		list, _, err := s.repo.ListCorrections(ctx, scope, domain.CorrectionFilter{EmployeeID: &c.EmployeeID}, httpx.PageRequest{Page: 1, PerPage: 1})
		if err != nil {
			return "", err
		}
		if len(list) == 0 {
			return "", httpx.ErrNotFound
		}
	}
	if c.AttachmentKey == nil || *c.AttachmentKey == "" {
		return "", httpx.ErrNotFound
	}
	name := c.AttachmentName
	if name == "" {
		name = "bukti-koreksi"
	}
	url, err := s.docStore.PresignGet(ctx, *c.AttachmentKey, name, 3*time.Minute)
	if errors.Is(err, storage.ErrNotConfigured) {
		return "", httpx.NewError(503, "STORAGE_UNAVAILABLE", "Object storage belum aktif")
	}
	if err != nil {
		return "", err
	}
	if err := s.repo.LogAudit(ctx, audit.Entry{
		ActorUserID: &actorUserID, Action: "ATTENDANCE_CORRECTION_ATTACHMENT_VIEWED",
		EntityType: "ATTENDANCE_CORRECTION", EntityID: &c.ID,
	}); err != nil {
		slog.Error("gagal mencatat audit ATTENDANCE_CORRECTION_ATTACHMENT_VIEWED", "err", err)
	}
	return url, nil
}
