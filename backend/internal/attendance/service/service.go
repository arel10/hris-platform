package service

import (
	"context"
	"errors"
	"log/slog"
	"time"
	_ "time/tzdata"

	"github.com/google/uuid"

	"hris/internal/attendance/domain"
	"hris/internal/audit"
	"hris/internal/httpx"
	"hris/internal/storage"
)

const incompleteJobLockID int64 = 727274201

type Service struct {
	repo        domain.Repository
	selfieStore storage.ObjectStore
	docStore    storage.ObjectStore
	now         domain.Clock
	exportSem   chan struct{}
}

func New(repo domain.Repository, selfieStore, docStore storage.ObjectStore, clock domain.Clock) *Service {
	if selfieStore == nil {
		selfieStore = storage.Unavailable{}
	}
	if docStore == nil {
		docStore = storage.Unavailable{}
	}
	if clock == nil {
		clock = time.Now
	}
	return &Service{
		repo:        repo,
		selfieStore: selfieStore,
		docStore:    docStore,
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

func officeTimezone(emp *domain.EmployeeContext) string {
	if emp != nil && emp.Office != nil && emp.Office.Timezone != "" {
		return emp.Office.Timezone
	}
	return "Asia/Jakarta"
}

// --- Work Schedules & Holidays ---

func (s *Service) ListSchedules(ctx context.Context, activeOnly bool) ([]domain.WorkSchedule, error) {
	return s.repo.ListSchedules(ctx, activeOnly)
}

func (s *Service) CreateSchedule(ctx context.Context, actor uuid.UUID, in domain.ScheduleInput) (*domain.WorkSchedule, error) {
	if d := domain.ValidateScheduleInput(&in); len(d) > 0 {
		return nil, httpx.Validation(d...)
	}
	var created *domain.WorkSchedule
	err := s.repo.WithTx(ctx, func(tx domain.Repository) error {
		var err error
		created, err = tx.CreateSchedule(ctx, in)
		if err != nil {
			return mapRepoErr(err, "Nama jadwal kerja sudah digunakan")
		}
		return tx.LogAudit(ctx, audit.Entry{
			ActorUserID: &actor, Action: "WORK_SCHEDULE_CREATED",
			EntityType: "WORK_SCHEDULE", EntityID: &created.ID,
			NewValues: map[string]any{"name": created.Name, "start_time": created.StartTime, "end_time": created.EndTime, "is_default": created.IsDefault},
		})
	})
	return created, err
}

func (s *Service) UpdateSchedule(ctx context.Context, actor, id uuid.UUID, in domain.ScheduleInput) (*domain.WorkSchedule, error) {
	if d := domain.ValidateScheduleInput(&in); len(d) > 0 {
		return nil, httpx.Validation(d...)
	}
	var updated *domain.WorkSchedule
	err := s.repo.WithTx(ctx, func(tx domain.Repository) error {
		old, err := tx.GetSchedule(ctx, id)
		if err != nil {
			return mapRepoErr(err, "")
		}
		if old.IsDefault && !in.IsDefault {
			return httpx.Validation(httpx.Detail{Field: "is_default", Issue: "Tetapkan jadwal lain sebagai default sebelum mencabut status default jadwal ini"})
		}
		if old.IsDefault && in.IsActive != nil && !*in.IsActive {
			return httpx.Validation(httpx.Detail{Field: "is_active", Issue: "Jadwal kerja default tidak dapat dinonaktifkan"})
		}
		updated, err = tx.UpdateSchedule(ctx, id, in)
		if err != nil {
			return mapRepoErr(err, "Nama jadwal kerja sudah digunakan")
		}
		return tx.LogAudit(ctx, audit.Entry{
			ActorUserID: &actor, Action: "WORK_SCHEDULE_UPDATED",
			EntityType: "WORK_SCHEDULE", EntityID: &updated.ID,
			OldValues: map[string]any{"name": old.Name, "start_time": old.StartTime, "end_time": old.EndTime, "late_tolerance_minutes": old.LateToleranceMinutes},
			NewValues: map[string]any{"name": updated.Name, "start_time": updated.StartTime, "end_time": updated.EndTime, "late_tolerance_minutes": updated.LateToleranceMinutes, "is_default": updated.IsDefault},
		})
	})
	return updated, err
}

func (s *Service) ListHolidays(ctx context.Context, year int) ([]domain.Holiday, error) {
	return s.repo.ListHolidays(ctx, year)
}

func (s *Service) CreateHoliday(ctx context.Context, actor uuid.UUID, in domain.HolidayInput) (*domain.Holiday, error) {
	if d := domain.ValidateHolidayInput(&in); len(d) > 0 {
		return nil, httpx.Validation(d...)
	}
	var created *domain.Holiday
	err := s.repo.WithTx(ctx, func(tx domain.Repository) error {
		var err error
		created, err = tx.CreateHoliday(ctx, in)
		if err != nil {
			return mapRepoErr(err, "Hari libur pada tanggal tersebut sudah terdaftar")
		}
		return tx.LogAudit(ctx, audit.Entry{
			ActorUserID: &actor, Action: "HOLIDAY_CREATED",
			EntityType: "HOLIDAY", EntityID: &created.ID,
			NewValues: map[string]any{"holiday_date": created.HolidayDate, "name": created.Name, "holiday_type": created.HolidayType, "deducts_annual_leave": created.DeductsAnnualLeave},
		})
	})
	return created, err
}

func (s *Service) DeleteHoliday(ctx context.Context, actor, id uuid.UUID) error {
	return s.repo.WithTx(ctx, func(tx domain.Repository) error {
		deleted, err := tx.DeleteHoliday(ctx, id)
		if err != nil {
			return mapRepoErr(err, "")
		}
		return tx.LogAudit(ctx, audit.Entry{
			ActorUserID: &actor, Action: "HOLIDAY_DELETED",
			EntityType: "HOLIDAY", EntityID: &deleted.ID,
			OldValues: map[string]any{"holiday_date": deleted.HolidayDate, "name": deleted.Name},
		})
	})
}

// MarkIncompletePreviousDays menandai record hari sebelum hari ini (WIB) yang belum check-out menjadi INCOMPLETE.
func (s *Service) MarkIncompletePreviousDays(ctx context.Context) (int64, error) {
	today := s.now().In(loadLocation("Asia/Jakarta")).Format("2006-01-02")
	var affected int64
	locked, err := s.repo.WithAdvisoryLock(ctx, incompleteJobLockID, func(c context.Context) error {
		n, err := s.repo.MarkIncompleteBefore(c, today)
		if err != nil {
			return err
		}
		affected = n
		return nil
	})
	if err != nil {
		return 0, err
	}
	if locked && affected > 0 {
		slog.Info("menandai absensi tanpa check-out sebagai INCOMPLETE", "before_date", today, "count", affected)
	}
	return affected, nil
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
	case errors.Is(err, domain.ErrAlreadyCheckedIn):
		return httpx.NewError(409, "ALREADY_CHECKED_IN", err.Error())
	case errors.Is(err, domain.ErrNotCheckedIn):
		return httpx.NewError(409, "NOT_CHECKED_IN", err.Error())
	case errors.Is(err, domain.ErrAlreadyCheckedOut):
		return httpx.NewError(409, "ALREADY_CHECKED_OUT", err.Error())
	case errors.Is(err, domain.ErrAlreadyDecided):
		return httpx.NewError(409, "ALREADY_DECIDED", err.Error())
	case errors.Is(err, domain.ErrSelfApproval):
		return httpx.NewError(403, "SELF_APPROVAL_FORBIDDEN", err.Error())
	case errors.Is(err, domain.ErrCannotCancel):
		return httpx.NewError(409, "CANNOT_CANCEL", err.Error())
	case errors.Is(err, domain.ErrFileNotFound):
		return httpx.ErrNotFound
	default:
		return err
	}
}
