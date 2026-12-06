package handler

import (
	"mime"
	"net/http"
	"strconv"
	"strings"

	"hris/internal/attendance/domain"
	"hris/internal/httpx"
	"hris/internal/rbac"
)

func (h *Handler) recap(w http.ResponseWriter, r *http.Request) {
	scope := rbac.ScopeFrom(r.Context())
	q := r.URL.Query()
	f := domain.RecapFilter{
		From:         strings.TrimSpace(q.Get("from")),
		To:           strings.TrimSpace(q.Get("to")),
		DepartmentID: parseOptUUID(q.Get("department_id")),
		Search:       strings.TrimSpace(q.Get("q")),
	}
	res, err := h.svc.Recap(r.Context(), scope, f)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, res)
}

func (h *Handler) exportRecap(w http.ResponseWriter, r *http.Request) {
	p := rbac.PrincipalFrom(r.Context())
	scope := rbac.ScopeFrom(r.Context())
	q := r.URL.Query()
	f := domain.RecapFilter{
		From:         strings.TrimSpace(q.Get("from")),
		To:           strings.TrimSpace(q.Get("to")),
		DepartmentID: parseOptUUID(q.Get("department_id")),
		Search:       strings.TrimSpace(q.Get("q")),
	}
	file, err := h.svc.ExportRecap(r.Context(), p.UserID, scope, f, q.Get("format"))
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	cd := mime.FormatMediaType("attachment", map[string]string{"filename": file.FileName})
	if cd == "" {
		cd = `attachment; filename="rekap-absensi.xlsx"`
	}
	w.Header().Set("Content-Type", file.ContentType)
	w.Header().Set("Content-Disposition", cd)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(file.Data)
}

func (h *Handler) listSchedules(w http.ResponseWriter, r *http.Request) {
	activeOnly := strings.EqualFold(r.URL.Query().Get("active"), "true")
	items, err := h.svc.ListSchedules(r.Context(), activeOnly)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, items)
}

func (h *Handler) createSchedule(w http.ResponseWriter, r *http.Request) {
	p := rbac.PrincipalFrom(r.Context())
	var in domain.ScheduleInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	s, err := h.svc.CreateSchedule(r.Context(), p.UserID, in)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusCreated, s)
}

func (h *Handler) updateSchedule(w http.ResponseWriter, r *http.Request) {
	p := rbac.PrincipalFrom(r.Context())
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	var in domain.ScheduleInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	s, err := h.svc.UpdateSchedule(r.Context(), p.UserID, id, in)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, s)
}

func (h *Handler) listHolidays(w http.ResponseWriter, r *http.Request) {
	year, _ := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("year")))
	items, err := h.svc.ListHolidays(r.Context(), year)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, items)
}

func (h *Handler) createHoliday(w http.ResponseWriter, r *http.Request) {
	p := rbac.PrincipalFrom(r.Context())
	var in domain.HolidayInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	hol, err := h.svc.CreateHoliday(r.Context(), p.UserID, in)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusCreated, hol)
}

func (h *Handler) syncHolidays(w http.ResponseWriter, r *http.Request) {
	p := rbac.PrincipalFrom(r.Context())
	var in domain.SyncHolidaysRequest
	if r.Body != nil && r.ContentLength != 0 {
		if err := httpx.DecodeJSON(r, &in); err != nil {
			httpx.Fail(w, r, err)
			return
		}
	}
	res, err := h.svc.SyncHolidaysFromGoogle(r.Context(), p.UserID, in)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, res)
}

func (h *Handler) deleteHoliday(w http.ResponseWriter, r *http.Request) {
	p := rbac.PrincipalFrom(r.Context())
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	if err := h.svc.DeleteHoliday(r.Context(), p.UserID, id); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, map[string]any{"deleted": true})
}
