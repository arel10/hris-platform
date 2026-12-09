package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"
	_ "time/tzdata"

	"github.com/google/uuid"

	"hris/internal/attendance/domain"
	"hris/internal/audit"
	"hris/internal/httpx"
	"hris/internal/storage"
)

const (
	incompleteJobLockID int64 = 727274201
	refCacheTTL               = 30 * time.Second
)

type cachedSchedule struct {
	sched     *domain.WorkSchedule
	none      bool
	expiresAt time.Time
}

type cachedHoliday struct {
	holiday   *domain.Holiday
	expiresAt time.Time
}

type Service struct {
	repo           domain.Repository
	selfieStore    storage.ObjectStore
	docStore       storage.ObjectStore
	notifier       domain.Notifier
	frontendURL    string
	holidayFeedURL string
	httpClient     *http.Client
	now            domain.Clock
	exportSem      chan struct{}
	cacheMu        sync.RWMutex
	schedCache     *cachedSchedule
	holidayCache   map[string]cachedHoliday
}

func New(repo domain.Repository, selfieStore, docStore storage.ObjectStore, clock domain.Clock) *Service {
	return NewWithNotifier(repo, selfieStore, docStore, nil, "", clock)
}

func NewWithNotifier(repo domain.Repository, selfieStore, docStore storage.ObjectStore, notifier domain.Notifier, frontendURL string, clock domain.Clock) *Service {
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
		repo:           repo,
		selfieStore:    selfieStore,
		docStore:       docStore,
		notifier:       notifier,
		frontendURL:    strings.TrimRight(strings.TrimSpace(frontendURL), "/"),
		holidayFeedURL: domain.DefaultIndonesiaHolidayICSURL,
		httpClient:     &http.Client{Timeout: 20 * time.Second},
		now:            clock,
		exportSem:      make(chan struct{}, 4),
		holidayCache:   map[string]cachedHoliday{},
	}
}

func (s *Service) invalidateScheduleCache() {
	s.cacheMu.Lock()
	s.schedCache = nil
	s.cacheMu.Unlock()
}

func (s *Service) invalidateHolidayCache() {
	s.cacheMu.Lock()
	clear(s.holidayCache)
	s.cacheMu.Unlock()
}

func (s *Service) getDefaultScheduleCached(ctx context.Context) (*domain.WorkSchedule, error) {
	now := time.Now()
	s.cacheMu.RLock()
	if c := s.schedCache; c != nil && now.Before(c.expiresAt) {
		var cp *domain.WorkSchedule
		if c.sched != nil {
			v := *c.sched
			cp = &v
		}
		none := c.none
		s.cacheMu.RUnlock()
		if none {
			return nil, domain.ErrNoDefaultSchedule
		}
		return cp, nil
	}
	s.cacheMu.RUnlock()

	sched, err := s.repo.GetDefaultSchedule(ctx)
	if err != nil {
		if errors.Is(err, domain.ErrNoDefaultSchedule) {
			s.cacheMu.Lock()
			s.schedCache = &cachedSchedule{none: true, expiresAt: now.Add(refCacheTTL)}
			s.cacheMu.Unlock()
		}
		return nil, err
	}
	var stored *domain.WorkSchedule
	if sched != nil {
		v := *sched
		stored = &v
	}
	s.cacheMu.Lock()
	s.schedCache = &cachedSchedule{sched: stored, expiresAt: now.Add(refCacheTTL)}
	s.cacheMu.Unlock()
	return sched, nil
}

func (s *Service) getHolidayByDateCached(ctx context.Context, dateStr string) (*domain.Holiday, error) {
	now := time.Now()
	s.cacheMu.RLock()
	if c, ok := s.holidayCache[dateStr]; ok && now.Before(c.expiresAt) {
		var cp *domain.Holiday
		if c.holiday != nil {
			v := *c.holiday
			cp = &v
		}
		s.cacheMu.RUnlock()
		return cp, nil
	}
	s.cacheMu.RUnlock()

	hol, err := s.repo.GetHolidayByDate(ctx, dateStr)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return nil, err
	}
	var stored *domain.Holiday
	if hol != nil {
		v := *hol
		stored = &v
	}
	s.cacheMu.Lock()
	if len(s.holidayCache) >= 64 {
		clear(s.holidayCache)
	}
	s.holidayCache[dateStr] = cachedHoliday{holiday: stored, expiresAt: now.Add(refCacheTTL)}
	s.cacheMu.Unlock()
	return hol, nil
}

// SetHolidayFeed memungkinkan override sumber ICS & HTTP client untuk pengujian offline.
func (s *Service) SetHolidayFeed(url string, client *http.Client) {
	if strings.TrimSpace(url) != "" {
		s.holidayFeedURL = strings.TrimSpace(url)
	}
	if client != nil {
		s.httpClient = client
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
	if err == nil {
		s.invalidateScheduleCache()
	}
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
	if err == nil {
		s.invalidateScheduleCache()
	}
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
	if err == nil {
		s.invalidateHolidayCache()
	}
	return created, err
}

func (s *Service) DeleteHoliday(ctx context.Context, actor, id uuid.UUID) error {
	err := s.repo.WithTx(ctx, func(tx domain.Repository) error {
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
	if err == nil {
		s.invalidateHolidayCache()
	}
	return err
}

// SyncHolidaysFromGoogle mengambil kalender hari libur nasional & cuti bersama Indonesia dari feed publik Google Calendar (.ics)
// lalu menyimpannya secara idempoten ke tabel holidays.
func (s *Service) SyncHolidaysFromGoogle(ctx context.Context, actor uuid.UUID, in domain.SyncHolidaysRequest) (*domain.SyncHolidaysResult, error) {
	year := in.Year
	if year == 0 {
		year = s.now().In(loadLocation("Asia/Jakarta")).Year()
	}
	if year < 2020 || year > 2100 {
		return nil, httpx.Validation(httpx.Detail{Field: "year", Issue: "Tahun sinkronisasi harus antara 2020 dan 2100"})
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.holidayFeedURL, nil)
	if err != nil {
		return nil, fmt.Errorf("sync holiday request: %w", err)
	}
	req.Header.Set("User-Agent", "Ranah-HRIS/1.0")
	req.Header.Set("Accept", "text/calendar, text/plain;q=0.9, */*;q=0.1")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		slog.Warn("gagal mengunduh kalender libur Google", "err", err)
		return nil, httpx.NewError(http.StatusBadGateway, "HOLIDAY_FEED_UNAVAILABLE", "Gagal menghubungi kalender libur nasional Google. Periksa koneksi internet server atau tambahkan hari libur secara manual.")
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		slog.Warn("status tidak valid dari kalender libur Google", "status", resp.StatusCode)
		return nil, httpx.NewError(http.StatusBadGateway, "HOLIDAY_FEED_UNAVAILABLE", fmt.Sprintf("Kalender libur Google mengembalikan status %d.", resp.StatusCode))
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, domain.MaxHolidayICSBytes+1))
	if err != nil {
		return nil, httpx.NewError(http.StatusBadGateway, "HOLIDAY_FEED_UNAVAILABLE", "Gagal membaca data kalender libur Google.")
	}
	if len(body) > domain.MaxHolidayICSBytes {
		return nil, httpx.NewError(http.StatusBadGateway, "HOLIDAY_FEED_TOO_LARGE", "Ukuran data kalender libur melebihi batas aman.")
	}

	parsed, err := domain.ParseGoogleIndonesiaICS(body, year)
	if err != nil {
		return nil, httpx.NewError(http.StatusBadGateway, "HOLIDAY_FEED_INVALID", "Format kalender libur nasional tidak dikenali.")
	}

	res := &domain.SyncHolidaysResult{
		Year:    year,
		Source:  domain.HolidaySyncSourceGoogle,
		Fetched: len(parsed),
	}

	err = s.repo.WithTx(ctx, func(tx domain.Repository) error {
		for _, hol := range parsed {
			if d := domain.ValidateHolidayInput(&hol); len(d) > 0 {
				res.Skipped++
				continue
			}
			st, err := tx.UpsertSyncedHoliday(ctx, hol, in.OverwriteExisting)
			if err != nil {
				return err
			}
			switch st {
			case "created":
				res.Created++
			case "updated":
				res.Updated++
			default:
				res.Skipped++
			}
		}
		return tx.LogAudit(ctx, audit.Entry{
			ActorUserID: &actor,
			Action:      "HOLIDAYS_SYNCED_GOOGLE",
			EntityType:  "HOLIDAY",
			NewValues: map[string]any{
				"year":               year,
				"source":             res.Source,
				"fetched":            res.Fetched,
				"created":            res.Created,
				"updated":            res.Updated,
				"skipped":            res.Skipped,
				"overwrite_existing": in.OverwriteExisting,
			},
		})
	})
	if err != nil {
		return nil, err
	}
	s.invalidateHolidayCache()

	holidays, err := s.repo.ListHolidays(ctx, year)
	if err != nil {
		return nil, err
	}
	res.Holidays = holidays
	return res, nil
}

// MarkIncompletePreviousDays menandai record hari sebelum hari ini (WIB) yang belum check-out menjadi INCOMPLETE
// lalu mengirimkan email pengingat koreksi absensi kepada karyawan terdampak (best-effort).
func (s *Service) MarkIncompletePreviousDays(ctx context.Context) (int64, error) {
	today := s.now().In(loadLocation("Asia/Jakarta")).Format("2006-01-02")
	var notices []domain.IncompleteNotice
	locked, err := s.repo.WithAdvisoryLock(ctx, incompleteJobLockID, func(c context.Context) error {
		var err error
		notices, err = s.repo.MarkIncompleteBefore(c, today)
		return err
	})
	if err != nil {
		return 0, err
	}
	if locked && len(notices) > 0 {
		slog.Info("menandai absensi tanpa check-out sebagai INCOMPLETE", "before_date", today, "count", len(notices))
		if s.notifier != nil {
			link := s.frontendURL + "/attendance/requests"
			if s.frontendURL == "" {
				link = "/attendance/requests"
			}
			for _, n := range notices {
				if n.Email == "" {
					continue
				}
				body := fmt.Sprintf(
					"Halo %s,\n\nCatatan kehadiran Anda pada tanggal %s belum memiliki waktu check-out sehingga ditandai sebagai INCOMPLETE.\n"+
						"Silakan ajukan Koreksi Absensi sebelum cut-off tanggal 20 melalui tautan berikut:\n\n%s\n\nTerima kasih,\nRanah HRIS\n",
					n.EmployeeName, n.AttendanceDate, link,
				)
				if err := s.notifier.Send(n.Email, fmt.Sprintf("Pengingat Check-Out Belum Tercatat (%s)", n.AttendanceDate), body); err != nil {
					slog.Warn("gagal mengirim email pengingat INCOMPLETE", "email", n.Email, "date", n.AttendanceDate, "err", err)
				}
			}
		}
	}
	return int64(len(notices)), nil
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
