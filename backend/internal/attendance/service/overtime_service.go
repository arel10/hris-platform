package service

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"hris/internal/attendance/domain"
	"hris/internal/audit"
	"hris/internal/httpx"
	"hris/internal/rbac"
)

func (s *Service) CreateOvertime(ctx context.Context, actorUserID uuid.UUID, in domain.OvertimeInput) (*domain.OvertimeRequest, error) {
	in.OvertimeDate = strings.TrimSpace(in.OvertimeDate)
	in.Reason = strings.TrimSpace(in.Reason)

	var details []httpx.Detail
	parsedDate, err := time.Parse("2006-01-02", in.OvertimeDate)
	if err != nil {
		details = append(details, httpx.Detail{Field: "overtime_date", Issue: "Format tanggal harus YYYY-MM-DD"})
	}
	if in.PlannedStartAt.IsZero() || in.PlannedEndAt.IsZero() || !in.PlannedEndAt.After(in.PlannedStartAt) {
		details = append(details, httpx.Detail{Field: "planned_end_at", Issue: "Waktu selesai lembur harus setelah waktu mulai"})
	}
	plannedMinutes := int(in.PlannedEndAt.Sub(in.PlannedStartAt).Minutes())
	if in.PlannedEndAt.After(in.PlannedStartAt) && (plannedMinutes < 15 || plannedMinutes > 12*60) {
		details = append(details, httpx.Detail{Field: "planned_end_at", Issue: "Durasi lembur harus antara 15 menit hingga 12 jam"})
	}
	if n := utf8.RuneCountInString(in.Reason); n < 5 || n > 500 {
		details = append(details, httpx.Detail{Field: "reason", Issue: "Alasan lembur (SPL) harus 5–500 karakter"})
	}
	if len(details) > 0 {
		return nil, httpx.Validation(details...)
	}

	emp, err := s.repo.GetEmployeeContextByUser(ctx, actorUserID)
	if err != nil {
		return nil, mapRepoErr(err, "")
	}

	sched, err := s.repo.GetDefaultSchedule(ctx)
	if err != nil && !errors.Is(err, domain.ErrNoDefaultSchedule) {
		return nil, err
	}
	holiday, err := s.repo.GetHolidayByDate(ctx, in.OvertimeDate)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return nil, err
	}

	dayType := domain.DayTypeWorkday
	if holiday != nil || (sched != nil && !domain.IsWorkDay(sched.WorkDays, parsedDate.Weekday())) {
		dayType = domain.DayTypeRestOrHoliday
	}

	// Cek peringatan batas PP 35/2021: 4 jam/hari dan 18 jam/minggu (Senin–Minggu ISO).
	weekStart, weekEnd := isoWeekBounds(parsedDate)
	existingWeekMin, err := s.repo.SumEmployeeOvertimeMinutes(ctx, emp.EmployeeID, weekStart, weekEnd, nil)
	if err != nil {
		return nil, err
	}
	exceedsDaily := plannedMinutes > domain.OvertimeDailyLimitMinutes
	exceedsWeekly := (existingWeekMin + plannedMinutes) > domain.OvertimeWeeklyLimitMinutes
	estMult := domain.CalculatePP35Multiplier(dayType, plannedMinutes)

	req := &domain.OvertimeRequest{
		EmployeeID:                emp.EmployeeID,
		OvertimeDate:              in.OvertimeDate,
		DayType:                   dayType,
		PlannedStartAt:            in.PlannedStartAt.UTC(),
		PlannedEndAt:              in.PlannedEndAt.UTC(),
		PlannedMinutes:            plannedMinutes,
		ApprovedMinutes:           0,
		CalculatedMultiplierHours: estMult,
		ExceedsDailyLimit:         exceedsDaily,
		ExceedsWeeklyLimit:        exceedsWeekly,
		Reason:                    in.Reason,
	}

	var created *domain.OvertimeRequest
	err = s.repo.WithTx(ctx, func(tx domain.Repository) error {
		var err error
		created, err = tx.CreateOvertime(ctx, req)
		if err != nil {
			return err
		}
		return tx.LogAudit(ctx, audit.Entry{
			ActorUserID: &actorUserID, Action: "OVERTIME_REQUEST_CREATED",
			EntityType: "OVERTIME", EntityID: &created.ID,
			NewValues: map[string]any{
				"overtime_date": created.OvertimeDate, "day_type": created.DayType,
				"planned_minutes": created.PlannedMinutes, "est_multiplier_hours": created.CalculatedMultiplierHours,
				"exceeds_daily_limit": created.ExceedsDailyLimit, "exceeds_weekly_limit": created.ExceedsWeeklyLimit,
			},
		})
	})
	return created, err
}

func (s *Service) ListOvertime(ctx context.Context, scope rbac.ResolvedScope, f domain.OvertimeFilter, p httpx.PageRequest) ([]domain.OvertimeRequest, int, error) {
	if err := validateOptionalDateRange(f.From, f.To); err != nil {
		return nil, 0, err
	}
	return s.repo.ListOvertime(ctx, scope, f, p)
}

func (s *Service) CancelOvertime(ctx context.Context, actorUserID, id uuid.UUID) (*domain.OvertimeRequest, error) {
	emp, err := s.repo.GetEmployeeContextByUser(ctx, actorUserID)
	if err != nil {
		return nil, mapRepoErr(err, "")
	}
	var updated *domain.OvertimeRequest
	err = s.repo.WithTx(ctx, func(tx domain.Repository) error {
		o, err := tx.GetOvertimeByID(ctx, id)
		if err != nil {
			return mapRepoErr(err, "")
		}
		if o.EmployeeID != emp.EmployeeID {
			return httpx.ErrForbidden
		}
		if o.Status != domain.ReqPending {
			return mapRepoErr(domain.ErrCannotCancel, "")
		}
		updated, err = tx.UpdateOvertimeDecision(ctx, id, domain.ReqCancelled, &actorUserID, "Dibatalkan oleh pemohon", 0, 0)
		if err != nil {
			return mapRepoErr(err, "")
		}
		return tx.LogAudit(ctx, audit.Entry{
			ActorUserID: &actorUserID, Action: "OVERTIME_REQUEST_CANCELLED",
			EntityType: "OVERTIME", EntityID: &updated.ID,
		})
	})
	return updated, err
}

func (s *Service) DecideOvertime(ctx context.Context, actorUserID uuid.UUID, actorEmployeeID *uuid.UUID, scope rbac.ResolvedScope, id uuid.UUID, in domain.DecisionInput) (*domain.OvertimeRequest, error) {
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

	var updated *domain.OvertimeRequest
	err := s.repo.WithTx(ctx, func(tx domain.Repository) error {
		o, err := tx.GetOvertimeForDecision(ctx, scope, id)
		if err != nil {
			return mapRepoErr(err, "")
		}
		if actorEmployeeID != nil && o.EmployeeID == *actorEmployeeID {
			return mapRepoErr(domain.ErrSelfApproval, "")
		}
		if o.Status != domain.ReqPending {
			return mapRepoErr(domain.ErrAlreadyDecided, "")
		}

		approvedMin := 0
		multHours := 0.0
		if in.Decision == domain.ReqApproved {
			approvedMin = o.PlannedMinutes
			if in.ApprovedMinutes != nil {
				if *in.ApprovedMinutes < 15 || *in.ApprovedMinutes > o.PlannedMinutes {
					return httpx.Validation(httpx.Detail{Field: "approved_minutes", Issue: "Durasi disetujui harus antara 15 menit hingga durasi pengajuan"})
				}
				approvedMin = *in.ApprovedMinutes
			}
			// Bila karyawan sudah memiliki check-in & check-out aktual pada tanggal lembur tersebut,
			// validasi durasi dibayar = min(durasi disetujui, durasi lembur aktual) sesuai SRS PP 35/2021.
			if rec, err := tx.GetRecordByEmployeeDate(ctx, o.EmployeeID, o.OvertimeDate); err == nil && rec.CheckInAt != nil && rec.CheckOutAt != nil {
				if actualCap, ok := actualOvertimeMinutes(o, rec); ok && actualCap < approvedMin {
					approvedMin = actualCap
				}
			}
			multHours = domain.CalculatePP35Multiplier(o.DayType, approvedMin)
		}

		updated, err = tx.UpdateOvertimeDecision(ctx, id, in.Decision, &actorUserID, in.Notes, approvedMin, multHours)
		if err != nil {
			return mapRepoErr(err, "")
		}
		action := "OVERTIME_REQUEST_REJECTED"
		if in.Decision == domain.ReqApproved {
			action = "OVERTIME_REQUEST_APPROVED"
		}
		return tx.LogAudit(ctx, audit.Entry{
			ActorUserID: &actorUserID, Action: action,
			EntityType: "OVERTIME", EntityID: &updated.ID,
			NewValues: map[string]any{
				"overtime_date": o.OvertimeDate, "employee_id": o.EmployeeID.String(),
				"approved_minutes": approvedMin, "calculated_multiplier_hours": multHours, "notes": in.Notes,
			},
		})
	})
	return updated, err
}

func actualOvertimeMinutes(o *domain.OvertimeRequest, rec *domain.AttendanceRecord) (int, bool) {
	if rec.CheckInAt == nil || rec.CheckOutAt == nil {
		return 0, false
	}
	if o.DayType == domain.DayTypeRestOrHoliday {
		dur := int(rec.CheckOutAt.Sub(*rec.CheckInAt).Minutes())
		if dur < 0 {
			dur = 0
		}
		return dur, true
	}
	// Pada hari kerja biasa: hitung irisan antara [planned_start_at, planned_end_at] dan [check_in_at, check_out_at].
	start := o.PlannedStartAt
	if rec.CheckInAt.After(start) {
		start = *rec.CheckInAt
	}
	end := o.PlannedEndAt
	if rec.CheckOutAt.Before(end) {
		end = *rec.CheckOutAt
	}
	if !end.After(start) {
		return 0, true
	}
	return int(end.Sub(start).Minutes()), true
}

func isoWeekBounds(d time.Time) (string, string) {
	wd := int(domain.ISOWeekday(d.Weekday())) // 1=Mon..7=Sun
	monday := d.AddDate(0, 0, -(wd - 1))
	sunday := monday.AddDate(0, 0, 6)
	return monday.Format("2006-01-02"), sunday.Format("2006-01-02")
}
