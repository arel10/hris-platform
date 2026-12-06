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

	"hris/internal/attendance/domain"
	"hris/internal/audit"
	"hris/internal/httpx"
	"hris/internal/rbac"
	"hris/internal/storage"
)

func (s *Service) Today(ctx context.Context, actorUserID uuid.UUID) (*domain.TodayStatus, error) {
	emp, err := s.repo.GetEmployeeContextByUser(ctx, actorUserID)
	if err != nil {
		return nil, mapRepoErr(err, "")
	}
	tz := officeTimezone(emp)
	loc := loadLocation(tz)
	now := s.now().In(loc)
	todayStr := now.Format("2006-01-02")

	sched, err := s.repo.GetDefaultSchedule(ctx)
	if err != nil && !errors.Is(err, domain.ErrNoDefaultSchedule) {
		return nil, err
	}
	holiday, err := s.repo.GetHolidayByDate(ctx, todayStr)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return nil, err
	}
	rec, err := s.repo.GetRecordByEmployeeDate(ctx, emp.EmployeeID, todayStr)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return nil, err
	}

	isWorkday := holiday == nil && (sched == nil || domain.IsWorkDay(sched.WorkDays, now.Weekday()))
	return &domain.TodayStatus{
		AttendanceDate: todayStr,
		ServerTime:     now,
		Timezone:       tz,
		IsWorkday:      isWorkday,
		Holiday:        holiday,
		Schedule:       sched,
		Office:         emp.Office,
		Record:         rec,
	}, nil
}

func (s *Service) CheckIn(ctx context.Context, actorUserID uuid.UUID, in domain.CheckInInput, selfieData []byte, selfieName, clientIP, ua string) (*domain.AttendanceRecord, error) {
	in.WorkMode = strings.ToUpper(strings.TrimSpace(in.WorkMode))
	in.Notes = strings.TrimSpace(in.Notes)
	var details []httpx.Detail
	if !domain.ValidateWorkMode(in.WorkMode) {
		details = append(details, httpx.Detail{Field: "work_mode", Issue: "Pilih OFFICE, FIELD, atau WFH"})
	}
	details = append(details, domain.ValidateCoords(in.Latitude, in.Longitude, true)...)
	if utf8.RuneCountInString(in.Notes) > 500 {
		details = append(details, httpx.Detail{Field: "notes", Issue: "Catatan maksimal 500 karakter"})
	}
	if (in.WorkMode == domain.WorkModeField || in.WorkMode == domain.WorkModeWFH) && in.Notes == "" && len(selfieData) == 0 {
		details = append(details, httpx.Detail{Field: "notes", Issue: "Mode Lapangan atau WFH wajib menyertakan catatan singkat atau foto selfie"})
	}
	var selfieMime string
	if len(selfieData) > 0 {
		if len(selfieData) > domain.MaxUploadBytes {
			details = append(details, httpx.Detail{Field: "selfie", Issue: "Ukuran foto selfie maksimal 5 MB"})
		} else if mime, ok := domain.DetectImageMime(selfieData); !ok {
			details = append(details, httpx.Detail{Field: "selfie", Issue: "Format selfie harus JPG atau PNG yang valid"})
		} else {
			selfieMime = mime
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
		return nil, httpx.NewError(403, "EMPLOYEE_INACTIVE", "Status kepegawaian Anda tidak aktif untuk absensi")
	}

	tz := officeTimezone(emp)
	loc := loadLocation(tz)
	nowLocal := s.now().In(loc)
	todayStr := nowLocal.Format("2006-01-02")

	// Cek cepat sebelum upload selfie agar tidak mengunggah file sia-sia bila sudah check-in/selesai hari ini.
	// Catatan: baris hasil sinkronisasi cuti setengah hari (check_in_at IS NULL) tetap diperbolehkan check-in.
	if existing, err := s.repo.GetRecordByEmployeeDate(ctx, emp.EmployeeID, todayStr); err == nil {
		if existing.CheckOutAt != nil {
			return nil, httpx.NewError(409, "ATTENDANCE_ALREADY_COMPLETED", "Absensi hari ini sudah selesai (check-in & check-out telah tercatat). Gunakan menu Koreksi Absensi bila perlu penyesuaian.")
		}
		if existing.CheckInAt != nil {
			return nil, mapRepoErr(domain.ErrAlreadyCheckedIn, "")
		}
	} else if !errors.Is(err, domain.ErrNotFound) {
		return nil, err
	}

	sched, err := s.repo.GetDefaultSchedule(ctx)
	if err != nil && !errors.Is(err, domain.ErrNoDefaultSchedule) {
		return nil, err
	}
	holiday, err := s.repo.GetHolidayByDate(ctx, todayStr)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return nil, err
	}

	var distPtr *float64
	var officeID *uuid.UUID
	outsideGeofence := false
	lowGPSAccuracy := in.GPSAccuracyMeters != nil && *in.GPSAccuracyMeters > domain.LowGPSAccuracyThresholdM
	requiresReview := lowGPSAccuracy
	if emp.Office != nil {
		id := emp.Office.ID
		officeID = &id
		d := domain.HaversineMeters(*in.Latitude, *in.Longitude, emp.Office.Latitude, emp.Office.Longitude)
		distPtr = &d
		if in.WorkMode == domain.WorkModeOffice && d > float64(emp.Office.GeofenceRadiusMeters) {
			outsideGeofence = true
			requiresReview = true
		}
	}

	lateMinutes, status := computeCheckInStatus(nowLocal, sched, holiday != nil)

	var selfieKey *string
	if len(selfieData) > 0 {
		key, err := s.uploadSelfie(ctx, emp.EmployeeID, todayStr, "in", selfieData, selfieMime, selfieName)
		if err != nil {
			return nil, err
		}
		selfieKey = &key
	}

	nowUTC := nowLocal.UTC()
	var schedID *uuid.UUID
	if sched != nil {
		id := sched.ID
		schedID = &id
	}
	if len(ua) > 512 {
		ua = ua[:512]
	}

	rec := &domain.AttendanceRecord{
		EmployeeID:        emp.EmployeeID,
		AttendanceDate:    todayStr,
		WorkScheduleID:    schedID,
		WorkMode:          in.WorkMode,
		CheckInAt:         &nowUTC,
		CheckInLat:        in.Latitude,
		CheckInLng:        in.Longitude,
		CheckInAccuracyM:  in.GPSAccuracyMeters,
		CheckInSelfieKey:  selfieKey,
		CheckInNotes:      in.Notes,
		OfficeLocationID:  officeID,
		DistanceMeters:    distPtr,
		IsOutsideGeofence: outsideGeofence,
		RequiresReview:    requiresReview,
		LateMinutes:       lateMinutes,
		Status:            status,
		ClientIP:          clientIP,
		UserAgent:         ua,
	}

	var saved *domain.AttendanceRecord
	err = s.repo.WithTx(ctx, func(tx domain.Repository) error {
		var err error
		saved, err = tx.InsertCheckIn(ctx, rec)
		if err != nil {
			return mapRepoErr(err, "")
		}
		sev := audit.SeverityInfo
		if outsideGeofence || lowGPSAccuracy {
			sev = audit.SeverityHigh
		}
		return tx.LogAudit(ctx, audit.Entry{
			ActorUserID: &actorUserID, Action: "ATTENDANCE_CHECK_IN",
			EntityType: "ATTENDANCE", EntityID: &saved.ID, Severity: sev,
			NewValues: map[string]any{
				"date": saved.AttendanceDate, "work_mode": saved.WorkMode,
				"status": saved.Status, "late_minutes": saved.LateMinutes,
				"is_outside_geofence": saved.IsOutsideGeofence,
				"low_gps_accuracy":    lowGPSAccuracy,
			},
		})
	})
	if err != nil {
		if selfieKey != nil {
			s.cleanupObject(ctx, s.selfieStore, *selfieKey)
		}
		return nil, err
	}
	return saved, nil
}

func (s *Service) CheckOut(ctx context.Context, actorUserID uuid.UUID, in domain.CheckOutInput, selfieData []byte, selfieName string) (*domain.AttendanceRecord, error) {
	in.Notes = strings.TrimSpace(in.Notes)
	var details []httpx.Detail
	details = append(details, domain.ValidateCoords(in.Latitude, in.Longitude, true)...)
	if utf8.RuneCountInString(in.Notes) > 500 {
		details = append(details, httpx.Detail{Field: "notes", Issue: "Catatan maksimal 500 karakter"})
	}
	var selfieMime string
	if len(selfieData) > 0 {
		if len(selfieData) > domain.MaxUploadBytes {
			details = append(details, httpx.Detail{Field: "selfie", Issue: "Ukuran foto selfie maksimal 5 MB"})
		} else if mime, ok := domain.DetectImageMime(selfieData); !ok {
			details = append(details, httpx.Detail{Field: "selfie", Issue: "Format selfie harus JPG atau PNG yang valid"})
		} else {
			selfieMime = mime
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
	nowLocal := s.now().In(loc)
	todayStr := nowLocal.Format("2006-01-02")

	rec, err := s.repo.GetRecordByEmployeeDate(ctx, emp.EmployeeID, todayStr)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, mapRepoErr(domain.ErrNotCheckedIn, "")
	}
	if err != nil {
		return nil, err
	}
	if rec.CheckOutAt != nil {
		return nil, mapRepoErr(domain.ErrAlreadyCheckedOut, "")
	}
	if rec.CheckInAt == nil {
		return nil, mapRepoErr(domain.ErrNotCheckedIn, "")
	}

	var sched *domain.WorkSchedule
	if rec.WorkScheduleID != nil {
		sched, _ = s.repo.GetSchedule(ctx, *rec.WorkScheduleID)
	}
	if sched == nil {
		sched, _ = s.repo.GetDefaultSchedule(ctx)
	}

	var selfieKey *string
	if len(selfieData) > 0 {
		key, err := s.uploadSelfie(ctx, emp.EmployeeID, todayStr, "out", selfieData, selfieMime, selfieName)
		if err != nil {
			return nil, err
		}
		selfieKey = &key
	}

	nowUTC := nowLocal.UTC()
	durationMin := computeWorkDuration(*rec.CheckInAt, nowUTC, sched)
	status := rec.Status
	if status == domain.StatusIncomplete {
		if rec.LateMinutes > 0 {
			status = domain.StatusLate
		} else {
			status = domain.StatusPresent
		}
	}

	rec.CheckOutAt = &nowUTC
	rec.CheckOutLat = in.Latitude
	rec.CheckOutLng = in.Longitude
	rec.CheckOutAccuracyM = in.GPSAccuracyMeters
	rec.CheckOutSelfieKey = selfieKey
	rec.CheckOutNotes = in.Notes
	rec.WorkDurationMinutes = durationMin
	rec.Status = status
	lowGPSAccuracy := in.GPSAccuracyMeters != nil && *in.GPSAccuracyMeters > domain.LowGPSAccuracyThresholdM
	if lowGPSAccuracy {
		rec.RequiresReview = true
	}

	var saved *domain.AttendanceRecord
	err = s.repo.WithTx(ctx, func(tx domain.Repository) error {
		var err error
		saved, err = tx.UpdateCheckOut(ctx, rec)
		if err != nil {
			return mapRepoErr(err, "")
		}
		// Rekonsiliasi SPL yang sudah APPROVED lebih dulu di tanggal ini terhadap durasi aktual check-out (PP 35/2021).
		if ots, err := tx.ListApprovedOvertimeByEmployeeDate(ctx, emp.EmployeeID, todayStr); err == nil {
			for i := range ots {
				o := ots[i]
				if actualCap, ok := actualOvertimeMinutes(&o, saved); ok && actualCap < o.ApprovedMinutes {
					newMult := domain.CalculatePP35Multiplier(o.DayType, actualCap)
					if err := tx.ReconcileOvertimeMinutes(ctx, o.ID, actualCap, newMult); err != nil {
						return err
					}
					if err := tx.LogAudit(ctx, audit.Entry{
						ActorUserID: &actorUserID, Action: "OVERTIME_RECONCILED_ON_CHECKOUT",
						EntityType: "OVERTIME", EntityID: &o.ID,
						OldValues: map[string]any{"approved_minutes": o.ApprovedMinutes, "calculated_multiplier_hours": o.CalculatedMultiplierHours},
						NewValues: map[string]any{"approved_minutes": actualCap, "calculated_multiplier_hours": newMult},
					}); err != nil {
						return err
					}
				}
			}
		}
		sev := audit.SeverityInfo
		if lowGPSAccuracy {
			sev = audit.SeverityHigh
		}
		return tx.LogAudit(ctx, audit.Entry{
			ActorUserID: &actorUserID, Action: "ATTENDANCE_CHECK_OUT",
			EntityType: "ATTENDANCE", EntityID: &saved.ID, Severity: sev,
			NewValues: map[string]any{
				"date": saved.AttendanceDate, "work_duration_minutes": saved.WorkDurationMinutes,
				"status": saved.Status, "low_gps_accuracy": lowGPSAccuracy,
			},
		})
	})
	if err != nil {
		if selfieKey != nil {
			s.cleanupObject(ctx, s.selfieStore, *selfieKey)
		}
		return nil, err
	}
	return saved, nil
}

func (s *Service) ListRecords(ctx context.Context, scope rbac.ResolvedScope, f domain.RecordFilter, p httpx.PageRequest) ([]domain.AttendanceRecord, int, error) {
	if err := validateOptionalDateRange(f.From, f.To); err != nil {
		return nil, 0, err
	}
	if len(f.Search) > 100 {
		f.Search = f.Search[:100]
	}
	return s.repo.ListRecords(ctx, scope, f, p)
}

func validateOptionalDateRange(from, to string) error {
	var d []httpx.Detail
	if from != "" {
		if _, err := time.Parse("2006-01-02", from); err != nil {
			d = append(d, httpx.Detail{Field: "from", Issue: "Format tanggal harus YYYY-MM-DD"})
		}
	}
	if to != "" {
		if _, err := time.Parse("2006-01-02", to); err != nil {
			d = append(d, httpx.Detail{Field: "to", Issue: "Format tanggal harus YYYY-MM-DD"})
		}
	}
	if len(d) > 0 {
		return httpx.Validation(d...)
	}
	return nil
}

func (s *Service) ReviewRecord(ctx context.Context, actorUserID, id uuid.UUID, in domain.ReviewInput) (*domain.AttendanceRecord, error) {
	in.Notes = strings.TrimSpace(in.Notes)
	if utf8.RuneCountInString(in.Notes) > 500 {
		return nil, httpx.Validation(httpx.Detail{Field: "notes", Issue: "Catatan peninjauan maksimal 500 karakter"})
	}
	var updated *domain.AttendanceRecord
	err := s.repo.WithTx(ctx, func(tx domain.Repository) error {
		var err error
		updated, err = tx.MarkReviewed(ctx, id, actorUserID, in.Notes)
		if err != nil {
			return mapRepoErr(err, "")
		}
		return tx.LogAudit(ctx, audit.Entry{
			ActorUserID: &actorUserID, Action: "ATTENDANCE_ANOMALY_REVIEWED",
			EntityType: "ATTENDANCE", EntityID: &updated.ID,
			NewValues: map[string]any{"date": updated.AttendanceDate, "notes": in.Notes},
		})
	})
	return updated, err
}

func (s *Service) GetSelfieURL(ctx context.Context, actorUserID uuid.UUID, scope rbac.ResolvedScope, id uuid.UUID, kind string) (string, error) {
	rec, err := s.repo.GetRecordByIDScoped(ctx, scope, id)
	if err != nil {
		return "", mapRepoErr(err, "")
	}
	var key *string
	if kind == "out" {
		key = rec.CheckOutSelfieKey
	} else {
		kind = "in"
		key = rec.CheckInSelfieKey
	}
	if key == nil || *key == "" {
		return "", httpx.ErrNotFound
	}
	name := fmt.Sprintf("selfie-%s-%s-%s%s", rec.EmployeeCode, rec.AttendanceDate, kind, filepath.Ext(*key))
	url, err := s.selfieStore.PresignGet(ctx, *key, name, 3*time.Minute)
	if errors.Is(err, storage.ErrNotConfigured) {
		return "", httpx.NewError(503, "STORAGE_UNAVAILABLE", "Object storage untuk foto selfie belum aktif")
	}
	if err != nil {
		return "", err
	}
	if err := s.repo.LogAudit(ctx, audit.Entry{
		ActorUserID: &actorUserID, Action: "ATTENDANCE_SELFIE_VIEWED",
		EntityType: "ATTENDANCE", EntityID: &rec.ID,
		NewValues: map[string]any{"kind": kind, "date": rec.AttendanceDate},
	}); err != nil {
		slog.Error("gagal mencatat audit ATTENDANCE_SELFIE_VIEWED", "err", err)
	}
	return url, nil
}

func (s *Service) uploadSelfie(ctx context.Context, empID uuid.UUID, date, kind string, data []byte, mime, origName string) (string, error) {
	ext := ".jpg"
	if mime == "image/png" {
		ext = ".png"
	}
	objID, err := uuid.NewV7()
	if err != nil {
		return "", err
	}
	key := fmt.Sprintf("selfies/%s/%s/%s-%s%s", empID, date, kind, objID, ext)
	if err := s.selfieStore.Put(ctx, key, data, mime); err != nil {
		if errors.Is(err, storage.ErrNotConfigured) {
			return "", httpx.NewError(503, "STORAGE_UNAVAILABLE", "Layanan penyimpanan foto selfie belum aktif; coba absen tanpa selfie")
		}
		return "", err
	}
	_ = origName
	return key, nil
}

func (s *Service) cleanupObject(ctx context.Context, store storage.ObjectStore, key string) {
	cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := store.Delete(cleanCtx, key); err != nil {
		slog.Warn("gagal menghapus orphan object", "key", key, "err", err)
	}
}

func computeCheckInStatus(checkInLocal time.Time, sched *domain.WorkSchedule, isHoliday bool) (lateMinutes int, status string) {
	if sched == nil || isHoliday || !domain.IsWorkDay(sched.WorkDays, checkInLocal.Weekday()) {
		return 0, domain.StatusPresent
	}
	t, err := time.Parse("15:04", sched.StartTime)
	if err != nil {
		return 0, domain.StatusPresent
	}
	scheduledStart := time.Date(checkInLocal.Year(), checkInLocal.Month(), checkInLocal.Day(), t.Hour(), t.Minute(), 0, 0, checkInLocal.Location())
	deadline := scheduledStart.Add(time.Duration(sched.LateToleranceMinutes) * time.Minute)
	if checkInLocal.After(deadline) {
		late := int(checkInLocal.Sub(scheduledStart).Minutes())
		if late < 1 {
			late = 1
		}
		return late, domain.StatusLate
	}
	return 0, domain.StatusPresent
}

func computeWorkDuration(checkIn, checkOut time.Time, sched *domain.WorkSchedule) int {
	if checkOut.Before(checkIn) {
		return 0
	}
	raw := int(checkOut.Sub(checkIn).Minutes())
	if sched != nil && sched.BreakMinutes > 0 && raw >= 300 {
		raw -= sched.BreakMinutes
	}
	if raw < 0 {
		return 0
	}
	return raw
}
