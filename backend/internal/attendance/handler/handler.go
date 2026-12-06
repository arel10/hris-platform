package handler

import (
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"hris/internal/attendance/service"
	"hris/internal/httpx"
	"hris/internal/rbac"
	"hris/internal/security"
)

type Handler struct {
	svc        *service.Service
	mw         *rbac.Middleware
	heavyLimit *httpx.RateLimiter
}

func New(svc *service.Service, mw *rbac.Middleware, heavyLimit *httpx.RateLimiter) *Handler {
	return &Handler{svc: svc, mw: mw, heavyLimit: heavyLimit}
}

func (h *Handler) Register(mux *http.ServeMux) {
	authn := h.mw.Authenticate(security.StageFull)
	with := func(perm string, f http.HandlerFunc) http.Handler { return authn(h.mw.Require(perm)(f)) }
	withAll := func(perm string, f http.HandlerFunc) http.Handler { return authn(h.mw.RequireAll(perm)(f)) }
	heavy := func(perm string, all bool, f http.HandlerFunc) http.Handler {
		var hd http.Handler
		if all {
			hd = withAll(perm, f)
		} else {
			hd = with(perm, f)
		}
		if h.heavyLimit != nil {
			hd = httpx.RateLimitByIP(h.heavyLimit)(hd)
		}
		return hd
	}

	// Absensi harian (check-in / check-out / riwayat / review anomali / selfie)
	mux.Handle("GET /attendance/today", with("attendance.checkin", h.today))
	mux.Handle("POST /attendance/check-in", with("attendance.checkin", h.checkIn))
	mux.Handle("POST /attendance/check-out", with("attendance.checkin", h.checkOut))
	mux.Handle("GET /attendance/records", with("attendance.read", h.listRecords))
	mux.Handle("POST /attendance/records/{id}/review", withAll("attendance.manage", h.reviewRecord))
	mux.Handle("GET /attendance/records/{id}/selfie", with("attendance.read", h.selfieURL))

	// Rekap & export
	mux.Handle("GET /attendance/recap", with("attendance.recap", h.recap))
	mux.Handle("GET /attendance/export", heavy("attendance.export", false, h.exportRecap))

	// Koreksi absensi
	mux.Handle("GET /attendance/corrections", with("attendance.correction.read", h.listCorrections))
	mux.Handle("POST /attendance/corrections", with("attendance.correction.create", h.createCorrection))
	mux.Handle("POST /attendance/corrections/{id}/decision", with("attendance.correction.approve", h.decideCorrection))
	mux.Handle("POST /attendance/corrections/{id}/cancel", with("attendance.correction.create", h.cancelCorrection))
	mux.Handle("GET /attendance/corrections/{id}/attachment", with("attendance.correction.read", h.correctionAttachment))

	// Pengajuan & approval lembur (SPL PP 35/2021)
	mux.Handle("GET /overtime/requests", with("overtime.read", h.listOvertime))
	mux.Handle("POST /overtime/requests", with("overtime.create", h.createOvertime))
	mux.Handle("POST /overtime/requests/{id}/decision", with("overtime.approve", h.decideOvertime))
	mux.Handle("POST /overtime/requests/{id}/cancel", with("overtime.create", h.cancelOvertime))

	// Master jadwal kerja & hari libur (baca terbuka untuk seluruh user terautentikasi agar form cuti/kalender akurat)
	mux.Handle("GET /attendance/schedules", authn(http.HandlerFunc(h.listSchedules)))
	mux.Handle("POST /attendance/schedules", withAll("attendance.manage", h.createSchedule))
	mux.Handle("PATCH /attendance/schedules/{id}", withAll("attendance.manage", h.updateSchedule))
	mux.Handle("GET /attendance/holidays", authn(http.HandlerFunc(h.listHolidays)))
	mux.Handle("POST /attendance/holidays", withAll("attendance.manage", h.createHoliday))
	mux.Handle("POST /attendance/holidays/sync", heavy("attendance.manage", true, h.syncHolidays))
	mux.Handle("DELETE /attendance/holidays/{id}", withAll("attendance.manage", h.deleteHoliday))
}

func isMultipart(r *http.Request) bool {
	return strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "multipart/form-data")
}

func parseOptFloat(s string) (*float64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return nil, err
	}
	return &v, nil
}

func parseOptTime(s string) (*time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func parseOptUUID(s string) *uuid.UUID {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	id, err := uuid.Parse(s)
	if err != nil {
		return nil
	}
	return &id
}

func readFormFile(r *http.Request, field string, maxBytes int64) ([]byte, string, error) {
	f, hdr, err := r.FormFile(field)
	if err == http.ErrMissingFile {
		return nil, "", nil
	}
	if err != nil {
		return nil, "", err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		return nil, "", err
	}
	if int64(len(data)) > maxBytes {
		return nil, "", httpx.NewError(http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "Ukuran file maksimal 5 MB")
	}
	return data, hdr.Filename, nil
}
