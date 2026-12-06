package service_test

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"hris/internal/attendance/domain"
	"hris/internal/attendance/service"
	"hris/internal/audit"
	"hris/internal/httpx"
	"hris/internal/rbac"
)

func TestHaversineAndPP35Multiplier(t *testing.T) {
	if d := domain.HaversineMeters(-6.2088, 106.8456, -6.2088, 106.8456); d != 0 {
		t.Fatalf("jarak titik sama harus 0, dapat %v", d)
	}
	// ~111 meter per 0.001 derajat lintang
	d := domain.HaversineMeters(-6.2088, 106.8456, -6.2078, 106.8456)
	if d < 105 || d > 118 {
		t.Fatalf("jarak 0.001 deg harus ~111m, dapat %v", d)
	}

	cases := []struct {
		dayType string
		min     int
		want    float64
	}{
		{domain.DayTypeWorkday, 60, 1.5},
		{domain.DayTypeWorkday, 90, 2.5},
		{domain.DayTypeWorkday, 120, 3.5},
		{domain.DayTypeWorkday, 240, 7.5},
		{domain.DayTypeRestOrHoliday, 480, 16.0},
		{domain.DayTypeRestOrHoliday, 540, 19.0},
		{domain.DayTypeRestOrHoliday, 600, 23.0},
		{domain.DayTypeRestOrHoliday, 720, 31.0},
	}
	for _, tc := range cases {
		got := domain.CalculatePP35Multiplier(tc.dayType, tc.min)
		if math.Abs(got-tc.want) > 0.001 {
			t.Errorf("PP35(%s, %d) = %.2f, want %.2f", tc.dayType, tc.min, got, tc.want)
		}
	}

	// DefaultCutoffRange: tgl 5 -> 21 bulan lalu s.d. 20 bulan ini; tgl 25 -> 21 bulan ini s.d. 20 bulan depan.
	loc := time.FixedZone("WIB", 7*3600)
	f1, t1 := domain.DefaultCutoffRange(time.Date(2026, 5, 5, 9, 0, 0, 0, loc))
	if f1 != "2026-04-21" || t1 != "2026-05-20" {
		t.Fatalf("cutoff 5 Mei salah: %s..%s", f1, t1)
	}
	f2, t2 := domain.DefaultCutoffRange(time.Date(2026, 5, 25, 9, 0, 0, 0, loc))
	if f2 != "2026-05-21" || t2 != "2026-06-20" {
		t.Fatalf("cutoff 25 Mei salah: %s..%s", f2, t2)
	}

	// CountWorkingDays: 1 minggu penuh (Senin 2026-05-04 s.d. Minggu 2026-05-10) dengan 1 hari libur -> 4 hari kerja.
	wd := domain.CountWorkingDays(
		time.Date(2026, 5, 4, 0, 0, 0, 0, loc),
		time.Date(2026, 5, 10, 0, 0, 0, 0, loc),
		[]int16{1, 2, 3, 4, 5},
		map[string]bool{"2026-05-06": true},
	)
	if wd != 4 {
		t.Fatalf("working days = %d, want 4", wd)
	}
}

type fakeRepo struct {
	empByUser   map[uuid.UUID]*domain.EmployeeContext
	empByID     map[uuid.UUID]*domain.EmployeeContext
	sched       *domain.WorkSchedule
	holidays    map[string]*domain.Holiday
	records     map[string]*domain.AttendanceRecord // key: empID|date
	corrections map[uuid.UUID]*domain.AttendanceCorrection
	overtimes   map[uuid.UUID]*domain.OvertimeRequest
	audits      []audit.Entry
}

func newFakeRepo() *fakeRepo {
	schedID := uuid.New()
	return &fakeRepo{
		empByUser: map[uuid.UUID]*domain.EmployeeContext{},
		empByID:   map[uuid.UUID]*domain.EmployeeContext{},
		sched: &domain.WorkSchedule{
			ID: schedID, Name: "Regular", WorkDays: []int16{1, 2, 3, 4, 5},
			StartTime: "08:00", EndTime: "17:00", BreakMinutes: 60, LateToleranceMinutes: 15,
			IsDefault: true, IsActive: true,
		},
		holidays:    map[string]*domain.Holiday{},
		records:     map[string]*domain.AttendanceRecord{},
		corrections: map[uuid.UUID]*domain.AttendanceCorrection{},
		overtimes:   map[uuid.UUID]*domain.OvertimeRequest{},
	}
}

func (f *fakeRepo) WithTx(_ context.Context, fn func(domain.Repository) error) error { return fn(f) }
func (f *fakeRepo) LogAudit(_ context.Context, e audit.Entry) error {
	f.audits = append(f.audits, e)
	return nil
}
func (f *fakeRepo) GetEmployeeContextByUser(_ context.Context, uid uuid.UUID) (*domain.EmployeeContext, error) {
	if e, ok := f.empByUser[uid]; ok {
		return e, nil
	}
	return nil, domain.ErrEmployeeNotFound
}
func (f *fakeRepo) GetEmployeeContextByID(_ context.Context, id uuid.UUID) (*domain.EmployeeContext, error) {
	if e, ok := f.empByID[id]; ok {
		return e, nil
	}
	return nil, domain.ErrEmployeeNotFound
}
func (f *fakeRepo) ListSchedules(context.Context, bool) ([]domain.WorkSchedule, error) {
	return []domain.WorkSchedule{*f.sched}, nil
}
func (f *fakeRepo) GetDefaultSchedule(context.Context) (*domain.WorkSchedule, error) {
	return f.sched, nil
}
func (f *fakeRepo) GetSchedule(_ context.Context, _ uuid.UUID) (*domain.WorkSchedule, error) {
	return f.sched, nil
}
func (f *fakeRepo) CreateSchedule(_ context.Context, in domain.ScheduleInput) (*domain.WorkSchedule, error) {
	return &domain.WorkSchedule{ID: uuid.New(), Name: in.Name, WorkDays: in.WorkDays, StartTime: in.StartTime, EndTime: in.EndTime}, nil
}
func (f *fakeRepo) UpdateSchedule(_ context.Context, id uuid.UUID, in domain.ScheduleInput) (*domain.WorkSchedule, error) {
	return &domain.WorkSchedule{ID: id, Name: in.Name, WorkDays: in.WorkDays, StartTime: in.StartTime, EndTime: in.EndTime, IsDefault: in.IsDefault}, nil
}
func (f *fakeRepo) ListHolidays(_ context.Context, year int) ([]domain.Holiday, error) {
	var out []domain.Holiday
	prefix := fmt.Sprintf("%04d-", year)
	for _, h := range f.holidays {
		if year == 0 || strings.HasPrefix(h.HolidayDate, prefix) {
			out = append(out, *h)
		}
	}
	return out, nil
}
func (f *fakeRepo) UpsertSyncedHoliday(_ context.Context, in domain.HolidayInput, overwrite bool) (string, error) {
	if cur, ok := f.holidays[in.HolidayDate]; ok {
		if !overwrite || cur.HolidayType == domain.HolidayCompany {
			return "skipped", nil
		}
		if cur.Name == in.Name && cur.HolidayType == in.HolidayType && cur.DeductsAnnualLeave == in.DeductsAnnualLeave {
			return "skipped", nil
		}
		cur.Name = in.Name
		cur.HolidayType = in.HolidayType
		cur.DeductsAnnualLeave = in.DeductsAnnualLeave
		return "updated", nil
	}
	f.holidays[in.HolidayDate] = &domain.Holiday{
		ID: uuid.New(), HolidayDate: in.HolidayDate, Name: in.Name,
		HolidayType: in.HolidayType, DeductsAnnualLeave: in.DeductsAnnualLeave,
	}
	return "created", nil
}
func (f *fakeRepo) GetHolidayByDate(_ context.Context, date string) (*domain.Holiday, error) {
	if h, ok := f.holidays[date]; ok {
		return h, nil
	}
	return nil, domain.ErrNotFound
}
func (f *fakeRepo) ListHolidayDatesBetween(context.Context, string, string) (map[string]bool, error) {
	out := map[string]bool{}
	for k := range f.holidays {
		out[k] = true
	}
	return out, nil
}
func (f *fakeRepo) CreateHoliday(_ context.Context, in domain.HolidayInput) (*domain.Holiday, error) {
	h := &domain.Holiday{ID: uuid.New(), HolidayDate: in.HolidayDate, Name: in.Name, HolidayType: in.HolidayType}
	f.holidays[in.HolidayDate] = h
	return h, nil
}
func (f *fakeRepo) DeleteHoliday(context.Context, uuid.UUID) (*domain.Holiday, error) {
	return nil, domain.ErrNotFound
}
func (f *fakeRepo) recKey(empID uuid.UUID, date string) string { return empID.String() + "|" + date }
func (f *fakeRepo) GetRecordByEmployeeDate(_ context.Context, empID uuid.UUID, date string) (*domain.AttendanceRecord, error) {
	if r, ok := f.records[f.recKey(empID, date)]; ok {
		cp := *r
		return &cp, nil
	}
	return nil, domain.ErrNotFound
}
func (f *fakeRepo) GetRecordByIDScoped(_ context.Context, _ rbac.ResolvedScope, id uuid.UUID) (*domain.AttendanceRecord, error) {
	for _, r := range f.records {
		if r.ID == id {
			cp := *r
			return &cp, nil
		}
	}
	return nil, domain.ErrNotFound
}
func (f *fakeRepo) InsertCheckIn(_ context.Context, rec *domain.AttendanceRecord) (*domain.AttendanceRecord, error) {
	k := f.recKey(rec.EmployeeID, rec.AttendanceDate)
	if _, exists := f.records[k]; exists {
		return nil, domain.ErrAlreadyCheckedIn
	}
	cp := *rec
	cp.ID = uuid.New()
	f.records[k] = &cp
	return &cp, nil
}
func (f *fakeRepo) UpdateCheckOut(_ context.Context, rec *domain.AttendanceRecord) (*domain.AttendanceRecord, error) {
	k := f.recKey(rec.EmployeeID, rec.AttendanceDate)
	cur, ok := f.records[k]
	if !ok || cur.CheckOutAt != nil {
		return nil, domain.ErrAlreadyCheckedOut
	}
	cp := *rec
	f.records[k] = &cp
	return &cp, nil
}
func (f *fakeRepo) ListRecords(context.Context, rbac.ResolvedScope, domain.RecordFilter, httpx.PageRequest) ([]domain.AttendanceRecord, int, error) {
	return nil, 0, nil
}
func (f *fakeRepo) MarkReviewed(context.Context, uuid.UUID, uuid.UUID, string) (*domain.AttendanceRecord, error) {
	return nil, domain.ErrNotFound
}
func (f *fakeRepo) MarkIncompleteBefore(_ context.Context, beforeDate string) ([]domain.IncompleteNotice, error) {
	var out []domain.IncompleteNotice
	for _, r := range f.records {
		if r.AttendanceDate < beforeDate && r.CheckInAt != nil && r.CheckOutAt == nil &&
			(r.Status == domain.StatusPresent || r.Status == domain.StatusLate) {
			r.Status = domain.StatusIncomplete
			name := "Karyawan"
			email := "emp@ranah.id"
			if emp, ok := f.empByID[r.EmployeeID]; ok {
				name = emp.FullName
				email = strings.ToLower(emp.EmployeeCode) + "@ranah.id"
			}
			out = append(out, domain.IncompleteNotice{
				EmployeeName:   name,
				Email:          email,
				AttendanceDate: r.AttendanceDate,
			})
		}
	}
	return out, nil
}
func (f *fakeRepo) CreateCorrection(_ context.Context, c *domain.AttendanceCorrection) (*domain.AttendanceCorrection, error) {
	cp := *c
	cp.ID = uuid.New()
	cp.Status = domain.ReqPending
	f.corrections[cp.ID] = &cp
	return &cp, nil
}
func (f *fakeRepo) ListCorrections(context.Context, rbac.ResolvedScope, domain.CorrectionFilter, httpx.PageRequest) ([]domain.AttendanceCorrection, int, error) {
	return nil, 0, nil
}
func (f *fakeRepo) GetCorrectionForDecision(_ context.Context, _ rbac.ResolvedScope, id uuid.UUID) (*domain.AttendanceCorrection, error) {
	if c, ok := f.corrections[id]; ok {
		cp := *c
		return &cp, nil
	}
	return nil, domain.ErrNotFound
}
func (f *fakeRepo) GetCorrectionByID(_ context.Context, id uuid.UUID) (*domain.AttendanceCorrection, error) {
	if c, ok := f.corrections[id]; ok {
		cp := *c
		return &cp, nil
	}
	return nil, domain.ErrNotFound
}
func (f *fakeRepo) UpdateCorrectionDecision(_ context.Context, id uuid.UUID, status string, deciderID *uuid.UUID, notes string) (*domain.AttendanceCorrection, error) {
	c, ok := f.corrections[id]
	if !ok || c.Status != domain.ReqPending {
		return nil, domain.ErrAlreadyDecided
	}
	c.Status = status
	c.DecidedBy = deciderID
	c.DecisionNotes = notes
	cp := *c
	return &cp, nil
}
func (f *fakeRepo) UpsertRecordFromCorrection(_ context.Context, rec *domain.AttendanceRecord) (*domain.AttendanceRecord, error) {
	k := f.recKey(rec.EmployeeID, rec.AttendanceDate)
	cp := *rec
	if cp.ID == uuid.Nil {
		cp.ID = uuid.New()
	}
	f.records[k] = &cp
	return &cp, nil
}
func (f *fakeRepo) CreateOvertime(_ context.Context, o *domain.OvertimeRequest) (*domain.OvertimeRequest, error) {
	cp := *o
	cp.ID = uuid.New()
	cp.Status = domain.ReqPending
	f.overtimes[cp.ID] = &cp
	return &cp, nil
}
func (f *fakeRepo) ListOvertime(context.Context, rbac.ResolvedScope, domain.OvertimeFilter, httpx.PageRequest) ([]domain.OvertimeRequest, int, error) {
	return nil, 0, nil
}
func (f *fakeRepo) GetOvertimeForDecision(_ context.Context, _ rbac.ResolvedScope, id uuid.UUID) (*domain.OvertimeRequest, error) {
	if o, ok := f.overtimes[id]; ok {
		cp := *o
		return &cp, nil
	}
	return nil, domain.ErrNotFound
}
func (f *fakeRepo) GetOvertimeByID(_ context.Context, id uuid.UUID) (*domain.OvertimeRequest, error) {
	if o, ok := f.overtimes[id]; ok {
		cp := *o
		return &cp, nil
	}
	return nil, domain.ErrNotFound
}
func (f *fakeRepo) UpdateOvertimeDecision(_ context.Context, id uuid.UUID, status string, deciderID *uuid.UUID, notes string, appMin int, mult float64) (*domain.OvertimeRequest, error) {
	o, ok := f.overtimes[id]
	if !ok || o.Status != domain.ReqPending {
		return nil, domain.ErrAlreadyDecided
	}
	o.Status = status
	o.DecidedBy = deciderID
	o.DecisionNotes = notes
	o.ApprovedMinutes = appMin
	o.CalculatedMultiplierHours = mult
	cp := *o
	return &cp, nil
}
func (f *fakeRepo) SumEmployeeOvertimeMinutes(_ context.Context, empID uuid.UUID, from, to string, _ *uuid.UUID) (int, error) {
	total := 0
	for _, o := range f.overtimes {
		if o.EmployeeID == empID && o.OvertimeDate >= from && o.OvertimeDate <= to && (o.Status == domain.ReqPending || o.Status == domain.ReqApproved) {
			if o.Status == domain.ReqApproved {
				total += o.ApprovedMinutes
			} else {
				total += o.PlannedMinutes
			}
		}
	}
	return total, nil
}
func (f *fakeRepo) ListApprovedOvertimeByEmployeeDate(_ context.Context, empID uuid.UUID, date string) ([]domain.OvertimeRequest, error) {
	var out []domain.OvertimeRequest
	for _, o := range f.overtimes {
		if o.EmployeeID == empID && o.OvertimeDate == date && o.Status == domain.ReqApproved {
			out = append(out, *o)
		}
	}
	return out, nil
}
func (f *fakeRepo) ReconcileOvertimeMinutes(_ context.Context, id uuid.UUID, appMin int, mult float64) error {
	o, ok := f.overtimes[id]
	if !ok {
		return domain.ErrNotFound
	}
	o.ApprovedMinutes = appMin
	o.CalculatedMultiplierHours = mult
	return nil
}
func (f *fakeRepo) Recap(context.Context, rbac.ResolvedScope, domain.RecapFilter, int, int, int) ([]domain.RecapRow, error) {
	return nil, nil
}
func (f *fakeRepo) WithAdvisoryLock(_ context.Context, _ int64, fn func(context.Context) error) (bool, error) {
	return true, fn(context.Background())
}

func TestCheckInOutGeofenceAndLateRules(t *testing.T) {
	repo := newFakeRepo()
	uid := uuid.New()
	empID := uuid.New()
	off := &domain.OfficeSummary{
		ID: uuid.New(), Code: "HQ", Name: "HQ Jakarta",
		Latitude: -6.2088, Longitude: 106.8456, GeofenceRadiusMeters: 100, Timezone: "Asia/Jakarta",
	}
	emp := &domain.EmployeeContext{EmployeeID: empID, UserID: &uid, EmployeeCode: "EMP00001", FullName: "Budi", Status: "ACTIVE", Office: off}
	repo.empByUser[uid] = emp
	repo.empByID[empID] = emp

	loc := time.FixedZone("WIB", 7*3600)
	// Senin 2026-05-04 jam 08:30 WIB (telat 30 menit > toleransi 15 menit)
	now := time.Date(2026, 5, 4, 8, 30, 0, 0, loc)
	svc := service.New(repo, nil, nil, func() time.Time { return now })

	// Check-in di luar geofence (~1.1 km dari kantor)
	lat, lng := -6.2188, 106.8456
	rec, err := svc.CheckIn(context.Background(), uid, domain.CheckInInput{
		WorkMode: domain.WorkModeOffice, Latitude: &lat, Longitude: &lng,
	}, nil, "", "127.0.0.1", "test")
	if err != nil {
		t.Fatalf("CheckIn gagal: %v", err)
	}
	if rec.Status != domain.StatusLate || rec.LateMinutes != 30 {
		t.Fatalf("status=%s late=%d, want LATE 30", rec.Status, rec.LateMinutes)
	}
	if !rec.IsOutsideGeofence || !rec.RequiresReview {
		t.Fatalf("harus ditandai outside geofence & requires_review")
	}

	// Double check-in harus ditolak 409
	_, err = svc.CheckIn(context.Background(), uid, domain.CheckInInput{
		WorkMode: domain.WorkModeOffice, Latitude: &lat, Longitude: &lng,
	}, nil, "", "127.0.0.1", "test")
	var apiErr *httpx.APIError
	if !errors.As(err, &apiErr) || apiErr.Status != 409 {
		t.Fatalf("double check-in harus 409, dapat %v", err)
	}

	// Check-out pukul 17:30 WIB -> 9 jam mentah - 1 jam istirahat = 480 menit
	now = time.Date(2026, 5, 4, 17, 30, 0, 0, loc)
	outRec, err := svc.CheckOut(context.Background(), uid, domain.CheckOutInput{Latitude: &lat, Longitude: &lng}, nil, "")
	if err != nil {
		t.Fatalf("CheckOut gagal: %v", err)
	}
	if outRec.WorkDurationMinutes != 480 {
		t.Fatalf("work_duration_minutes=%d, want 480", outRec.WorkDurationMinutes)
	}

	// Double check-out harus ditolak 409 ALREADY_CHECKED_OUT
	_, err = svc.CheckOut(context.Background(), uid, domain.CheckOutInput{Latitude: &lat, Longitude: &lng}, nil, "")
	if !errors.As(err, &apiErr) || apiErr.Status != 409 || apiErr.Code != "ALREADY_CHECKED_OUT" {
		t.Fatalf("double check-out harus 409 ALREADY_CHECKED_OUT, dapat %v", err)
	}

	// Check-in ulang setelah selesai check-out di hari yang sama harus ditolak 409 ATTENDANCE_ALREADY_COMPLETED
	_, err = svc.CheckIn(context.Background(), uid, domain.CheckInInput{
		WorkMode: domain.WorkModeOffice, Latitude: &lat, Longitude: &lng,
	}, nil, "", "127.0.0.1", "test")
	if !errors.As(err, &apiErr) || apiErr.Status != 409 || apiErr.Code != "ATTENDANCE_ALREADY_COMPLETED" {
		t.Fatalf("check-in ulang setelah check-out harus 409 ATTENDANCE_ALREADY_COMPLETED, dapat %v", err)
	}
}

func TestCorrectionAndOvertimeApprovalRules(t *testing.T) {
	repo := newFakeRepo()
	empUID, mgrUID := uuid.New(), uuid.New()
	empID, mgrID := uuid.New(), uuid.New()
	off := &domain.OfficeSummary{ID: uuid.New(), Code: "HQ", Name: "HQ", Latitude: -6.2, Longitude: 106.8, GeofenceRadiusMeters: 100, Timezone: "Asia/Jakarta"}
	emp := &domain.EmployeeContext{EmployeeID: empID, UserID: &empUID, EmployeeCode: "EMP00001", FullName: "Budi", Status: "ACTIVE", Office: off}
	repo.empByUser[empUID] = emp
	repo.empByID[empID] = emp

	loc := time.FixedZone("WIB", 7*3600)
	now := time.Date(2026, 5, 6, 10, 0, 0, 0, loc)
	svc := service.New(repo, nil, nil, func() time.Time { return now })

	// 1. Koreksi absensi untuk kemarin
	ci := time.Date(2026, 5, 5, 8, 5, 0, 0, loc)
	co := time.Date(2026, 5, 5, 17, 5, 0, 0, loc)
	corr, err := svc.CreateCorrection(context.Background(), empUID, domain.CorrectionInput{
		AttendanceDate: "2026-05-05", RequestedCheckIn: &ci, RequestedCheckOut: &co, Reason: "Lupa tekan check-in di ponsel",
	}, nil, "")
	if err != nil {
		t.Fatalf("CreateCorrection: %v", err)
	}

	// Self-approval ditolak 403
	_, err = svc.DecideCorrection(context.Background(), empUID, &empID, rbac.ResolvedScope{Type: rbac.ScopeAll}, corr.ID, domain.DecisionInput{Decision: "APPROVED"})
	var apiErr *httpx.APIError
	if !errors.As(err, &apiErr) || apiErr.Status != 403 {
		t.Fatalf("self-approval koreksi harus 403, dapat %v", err)
	}

	// Manager approve -> attendance_records terbuat otomatis dengan status PRESENT & durasi 480 mnt
	decided, err := svc.DecideCorrection(context.Background(), mgrUID, &mgrID, rbac.ResolvedScope{Type: rbac.ScopeAll}, corr.ID, domain.DecisionInput{Decision: "APPROVED", Notes: "Sesuai"})
	if err != nil || decided.Status != domain.ReqApproved {
		t.Fatalf("approve koreksi gagal: %v", err)
	}
	rec, err := repo.GetRecordByEmployeeDate(context.Background(), empID, "2026-05-05")
	if err != nil || rec.Status != domain.StatusPresent || rec.WorkDurationMinutes != 480 {
		t.Fatalf("record hasil koreksi tidak sesuai: %+v err=%v", rec, err)
	}

	// 2. Pengajuan lembur 5 jam (> 4 jam batas harian -> exceeds_daily_limit = true)
	otStart := time.Date(2026, 5, 6, 17, 0, 0, 0, loc)
	otEnd := time.Date(2026, 5, 6, 22, 0, 0, 0, loc)
	ot, err := svc.CreateOvertime(context.Background(), empUID, domain.OvertimeInput{
		OvertimeDate: "2026-05-06", PlannedStartAt: otStart, PlannedEndAt: otEnd, Reason: "Deployment rilis produksi",
	})
	if err != nil {
		t.Fatalf("CreateOvertime: %v", err)
	}
	if !ot.ExceedsDailyLimit || ot.DayType != domain.DayTypeWorkday || ot.CalculatedMultiplierHours != 9.5 {
		t.Fatalf("SPL 5 jam workday tidak sesuai: daily=%v type=%s mult=%.2f", ot.ExceedsDailyLimit, ot.DayType, ot.CalculatedMultiplierHours)
	}

	// Manager approve 120 menit -> pengali 1.5 + 2.0 = 3.5 jam
	appMin := 120
	otDec, err := svc.DecideOvertime(context.Background(), mgrUID, &mgrID, rbac.ResolvedScope{Type: rbac.ScopeAll}, ot.ID, domain.DecisionInput{
		Decision: "APPROVED", ApprovedMinutes: &appMin, Notes: "Disetujui 2 jam",
	})
	if err != nil {
		t.Fatalf("DecideOvertime: %v", err)
	}
	if otDec.ApprovedMinutes != 120 || otDec.CalculatedMultiplierHours != 3.5 {
		t.Fatalf("approved=%d mult=%.2f, want 120 / 3.5", otDec.ApprovedMinutes, otDec.CalculatedMultiplierHours)
	}
}

type sentMail struct {
	to, subject, body string
}

type fakeNotifier struct {
	sent []sentMail
}

func (n *fakeNotifier) Send(to, subject, body string) error {
	n.sent = append(n.sent, sentMail{to: to, subject: subject, body: body})
	return nil
}

func TestLowGPSAccuracyAndFieldWFHValidation(t *testing.T) {
	repo := newFakeRepo()
	uid := uuid.New()
	empID := uuid.New()
	off := &domain.OfficeSummary{
		ID: uuid.New(), Code: "HQ", Name: "HQ Jakarta",
		Latitude: -6.2088, Longitude: 106.8456, GeofenceRadiusMeters: 100, Timezone: "Asia/Jakarta",
	}
	emp := &domain.EmployeeContext{EmployeeID: empID, UserID: &uid, EmployeeCode: "EMP00002", FullName: "Siti", Status: "ACTIVE", Office: off}
	repo.empByUser[uid] = emp
	repo.empByID[empID] = emp

	loc := time.FixedZone("WIB", 7*3600)
	now := time.Date(2026, 5, 4, 8, 5, 0, 0, loc)
	svc := service.New(repo, nil, nil, func() time.Time { return now })

	lat, lng := -6.2088, 106.8456
	// 1. Mode FIELD tanpa catatan & tanpa selfie -> ditolak 400 VALIDATION_ERROR
	_, err := svc.CheckIn(context.Background(), uid, domain.CheckInInput{
		WorkMode: domain.WorkModeField, Latitude: &lat, Longitude: &lng,
	}, nil, "", "127.0.0.1", "test")
	var apiErr *httpx.APIError
	if !errors.As(err, &apiErr) || apiErr.Status != 400 {
		t.Fatalf("FIELD tanpa catatan/selfie harus 400, dapat %v", err)
	}

	// 2. Mode WFH tanpa catatan & tanpa selfie -> ditolak 400 VALIDATION_ERROR
	_, err = svc.CheckIn(context.Background(), uid, domain.CheckInInput{
		WorkMode: domain.WorkModeWFH, Latitude: &lat, Longitude: &lng,
	}, nil, "", "127.0.0.1", "test")
	if !errors.As(err, &apiErr) || apiErr.Status != 400 {
		t.Fatalf("WFH tanpa catatan/selfie harus 400, dapat %v", err)
	}

	// 3. Mode OFFICE di dalam geofence tetapi akurasi GPS 220m (> 150m) -> ditandai requires_review = true
	badAcc := 220.0
	rec, err := svc.CheckIn(context.Background(), uid, domain.CheckInInput{
		WorkMode: domain.WorkModeOffice, Latitude: &lat, Longitude: &lng, GPSAccuracyMeters: &badAcc,
	}, nil, "", "127.0.0.1", "test")
	if err != nil {
		t.Fatalf("CheckIn low GPS accuracy gagal: %v", err)
	}
	if rec.IsOutsideGeofence {
		t.Fatalf("jarak 0m tidak boleh outside geofence")
	}
	if !rec.RequiresReview {
		t.Fatalf("akurasi GPS 220m harus menandai requires_review = true")
	}

	// 4. Mode FIELD dengan catatan pada hari berikutnya -> berhasil, lalu check-out dengan GPS 250m -> requires_review = true
	now = time.Date(2026, 5, 5, 8, 5, 0, 0, loc)
	goodAcc := 25.0
	recField, err := svc.CheckIn(context.Background(), uid, domain.CheckInInput{
		WorkMode: domain.WorkModeField, Latitude: &lat, Longitude: &lng, GPSAccuracyMeters: &goodAcc, Notes: "Kunjungan klien",
	}, nil, "", "127.0.0.1", "test")
	if err != nil {
		t.Fatalf("CheckIn FIELD dengan catatan harus berhasil: %v", err)
	}
	if recField.RequiresReview {
		t.Fatalf("FIELD dengan akurasi GPS bagus tidak boleh requires_review")
	}

	now = time.Date(2026, 5, 5, 17, 10, 0, 0, loc)
	outBadAcc := 250.0
	outRec, err := svc.CheckOut(context.Background(), uid, domain.CheckOutInput{
		Latitude: &lat, Longitude: &lng, GPSAccuracyMeters: &outBadAcc,
	}, nil, "")
	if err != nil {
		t.Fatalf("CheckOut low GPS accuracy gagal: %v", err)
	}
	if !outRec.RequiresReview {
		t.Fatalf("CheckOut akurasi GPS 250m harus menandai requires_review = true")
	}
}

func TestOvertimeReconcileOnCheckOutAndIncompleteReminder(t *testing.T) {
	repo := newFakeRepo()
	notifier := &fakeNotifier{}
	empUID, mgrUID := uuid.New(), uuid.New()
	empID, mgrID := uuid.New(), uuid.New()
	off := &domain.OfficeSummary{
		ID: uuid.New(), Code: "HQ", Name: "HQ", Latitude: -6.2, Longitude: 106.8, GeofenceRadiusMeters: 100, Timezone: "Asia/Jakarta",
	}
	emp := &domain.EmployeeContext{EmployeeID: empID, UserID: &empUID, EmployeeCode: "EMP00003", FullName: "Andi", Status: "ACTIVE", Office: off}
	repo.empByUser[empUID] = emp
	repo.empByID[empID] = emp

	loc := time.FixedZone("WIB", 7*3600)
	now := time.Date(2026, 5, 6, 8, 0, 0, 0, loc)
	svc := service.NewWithNotifier(repo, nil, nil, notifier, "https://ranah.id", func() time.Time { return now })

	lat, lng := -6.2, 106.8
	if _, err := svc.CheckIn(context.Background(), empUID, domain.CheckInInput{
		WorkMode: domain.WorkModeOffice, Latitude: &lat, Longitude: &lng,
	}, nil, "", "127.0.0.1", "test"); err != nil {
		t.Fatalf("CheckIn: %v", err)
	}

	// Ajukan & setujui SPL 17:30-19:30 (120 menit) SEBELUM check-out
	ot, err := svc.CreateOvertime(context.Background(), empUID, domain.OvertimeInput{
		OvertimeDate:   "2026-05-06",
		PlannedStartAt: time.Date(2026, 5, 6, 17, 30, 0, 0, loc),
		PlannedEndAt:   time.Date(2026, 5, 6, 19, 30, 0, 0, loc),
		Reason:         "Deploy patch produksi",
	})
	if err != nil {
		t.Fatalf("CreateOvertime: %v", err)
	}
	if _, err := svc.DecideOvertime(context.Background(), mgrUID, &mgrID, rbac.ResolvedScope{Type: rbac.ScopeAll}, ot.ID, domain.DecisionInput{
		Decision: "APPROVED", Notes: "Silakan lanjut",
	}); err != nil {
		t.Fatalf("DecideOvertime: %v", err)
	}

	// Check-out lebih cepat pada 18:30 -> durasi lembur aktual hanya 60 menit (17:30..18:30)
	now = time.Date(2026, 5, 6, 18, 30, 0, 0, loc)
	if _, err := svc.CheckOut(context.Background(), empUID, domain.CheckOutInput{
		Latitude: &lat, Longitude: &lng,
	}, nil, ""); err != nil {
		t.Fatalf("CheckOut: %v", err)
	}

	reconciled, err := repo.GetOvertimeByID(context.Background(), ot.ID)
	if err != nil {
		t.Fatalf("GetOvertimeByID: %v", err)
	}
	if reconciled.ApprovedMinutes != 60 || math.Abs(reconciled.CalculatedMultiplierHours-1.5) > 0.001 {
		t.Fatalf("SPL tidak terekonsiliasi: approved=%d mult=%.2f, want 60 / 1.5", reconciled.ApprovedMinutes, reconciled.CalculatedMultiplierHours)
	}
	foundReconcileAudit := false
	for _, a := range repo.audits {
		if a.Action == "OVERTIME_RECONCILED_ON_CHECKOUT" {
			foundReconcileAudit = true
			break
		}
	}
	if !foundReconcileAudit {
		t.Fatalf("audit OVERTIME_RECONCILED_ON_CHECKOUT tidak tercatat")
	}

	// Check-in tanggal 7 tanpa check-out, lalu jalankan MarkIncompletePreviousDays pada tanggal 8
	now = time.Date(2026, 5, 7, 8, 5, 0, 0, loc)
	if _, err := svc.CheckIn(context.Background(), empUID, domain.CheckInInput{
		WorkMode: domain.WorkModeOffice, Latitude: &lat, Longitude: &lng,
	}, nil, "", "127.0.0.1", "test"); err != nil {
		t.Fatalf("CheckIn tgl 7: %v", err)
	}
	now = time.Date(2026, 5, 8, 0, 15, 0, 0, loc)
	marked, err := svc.MarkIncompletePreviousDays(context.Background())
	if err != nil || marked != 1 {
		t.Fatalf("MarkIncompletePreviousDays = (%d, %v), want (1, nil)", marked, err)
	}
	rec7, _ := repo.GetRecordByEmployeeDate(context.Background(), empID, "2026-05-07")
	if rec7.Status != domain.StatusIncomplete {
		t.Fatalf("status tgl 7 = %s, want INCOMPLETE", rec7.Status)
	}
	if len(notifier.sent) != 1 || !strings.Contains(notifier.sent[0].body, "https://ranah.id/attendance/requests") {
		t.Fatalf("email pengingat INCOMPLETE tidak terkirim sesuai harapan: %+v", notifier.sent)
	}
}

func TestParseAndSyncGoogleIndonesiaICS(t *testing.T) {
	const sampleICS = "BEGIN:VCALENDAR\r\n" +
		"VERSION:2.0\r\n" +
		"PRODID:-//Google Inc//Google Calendar 70.9054//EN\r\n" +
		"BEGIN:VEVENT\r\n" +
		"DTSTART;VALUE=DATE:20260101\r\n" +
		"DTEND;VALUE=DATE:20260102\r\n" +
		"DESCRIPTION:Hari libur nasional\r\n" +
		"SUMMARY:Hari Tahun Baru\r\n" +
		"END:VEVENT\r\n" +
		"BEGIN:VEVENT\r\n" +
		"DTSTART;VALUE=DATE:20260219\r\n" +
		"DTEND;VALUE=DATE:20260220\r\n" +
		"DESCRIPTION:Perayaan\\nUntuk menyembunyikan kalender perayaan\\, buka Setela\r\n" +
		" n Google Kalender\r\n" +
		"SUMMARY:1 Ramadan\r\n" +
		"END:VEVENT\r\n" +
		"BEGIN:VEVENT\r\n" +
		"DTSTART;VALUE=DATE:20260320\r\n" +
		"DTEND;VALUE=DATE:20260321\r\n" +
		"DESCRIPTION:Hari libur nasional\r\n" +
		"SUMMARY:Cuti Bersama Idul\r\n" +
		"  Fitri\r\n" +
		"END:VEVENT\r\n" +
		"BEGIN:VEVENT\r\n" +
		"DTSTART;VALUE=DATE:20260817\r\n" +
		"DTEND;VALUE=DATE:20260818\r\n" +
		"DESCRIPTION:Hari libur nasional\r\n" +
		"SUMMARY:Hari Proklamasi Kemerdekaan R.I.\r\n" +
		"END:VEVENT\r\n" +
		"BEGIN:VEVENT\r\n" +
		"DTSTART;VALUE=DATE:20250817\r\n" +
		"DTEND;VALUE=DATE:20250818\r\n" +
		"DESCRIPTION:Hari libur nasional\r\n" +
		"SUMMARY:Kemerdekaan 2025\r\n" +
		"END:VEVENT\r\n" +
		"END:VCALENDAR\r\n"

	parsed, err := domain.ParseGoogleIndonesiaICS([]byte(sampleICS), 2026)
	if err != nil {
		t.Fatalf("ParseGoogleIndonesiaICS: %v", err)
	}
	if len(parsed) != 3 {
		t.Fatalf("harus mem-parse tepat 3 tanggal merah 2026 (bukan Perayaan & bukan 2025), dapat %d: %+v", len(parsed), parsed)
	}
	if parsed[0].HolidayDate != "2026-01-01" || parsed[0].HolidayType != domain.HolidayNational || parsed[0].DeductsAnnualLeave {
		t.Fatalf("entry 0 tidak sesuai: %+v", parsed[0])
	}
	if parsed[1].HolidayDate != "2026-03-20" || parsed[1].Name != "Cuti Bersama Idul Fitri" || parsed[1].HolidayType != domain.HolidayJointLeave || !parsed[1].DeductsAnnualLeave {
		t.Fatalf("entry 1 (folded Cuti Bersama) tidak sesuai: %+v", parsed[1])
	}

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
		_, _ = w.Write([]byte(sampleICS))
	}))
	defer ts.Close()

	repo := newFakeRepo()
	// Simpan libur COMPANY di 2026-08-17: tidak boleh ditimpa walau overwrite=true.
	repo.holidays["2026-08-17"] = &domain.Holiday{
		ID: uuid.New(), HolidayDate: "2026-08-17", Name: "Libur HUT Perusahaan", HolidayType: domain.HolidayCompany,
	}
	svc := service.New(repo, nil, nil, func() time.Time { return time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC) })
	svc.SetHolidayFeed(ts.URL, ts.Client())

	actor := uuid.New()
	res1, err := svc.SyncHolidaysFromGoogle(context.Background(), actor, domain.SyncHolidaysRequest{Year: 2026})
	if err != nil {
		t.Fatalf("SyncHolidaysFromGoogle #1: %v", err)
	}
	if res1.Fetched != 3 || res1.Created != 2 || res1.Skipped != 1 {
		t.Fatalf("hasil sync #1 salah: %+v", res1)
	}
	if repo.holidays["2026-08-17"].HolidayType != domain.HolidayCompany {
		t.Fatalf("hari libur COMPANY tidak boleh tertimpa")
	}

	// Sinkronisasi ulang harus 100% idempoten (0 created, 3 skipped)
	res2, err := svc.SyncHolidaysFromGoogle(context.Background(), actor, domain.SyncHolidaysRequest{Year: 2026, OverwriteExisting: true})
	if err != nil {
		t.Fatalf("SyncHolidaysFromGoogle #2: %v", err)
	}
	if res2.Created != 0 || res2.Updated != 0 || res2.Skipped != 3 {
		t.Fatalf("hasil sync #2 harus idempoten: %+v", res2)
	}
}
