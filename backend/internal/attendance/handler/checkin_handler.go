package handler

import (
	"net/http"
	"strings"

	"hris/internal/attendance/domain"
	"hris/internal/httpx"
	"hris/internal/rbac"
)

func (h *Handler) today(w http.ResponseWriter, r *http.Request) {
	p := rbac.PrincipalFrom(r.Context())
	res, err := h.svc.Today(r.Context(), p.UserID)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, res)
}

func (h *Handler) checkIn(w http.ResponseWriter, r *http.Request) {
	p := rbac.PrincipalFrom(r.Context())
	var in domain.CheckInInput
	var selfie []byte
	var selfieName string

	if isMultipart(r) {
		r.Body = http.MaxBytesReader(w, r.Body, domain.MaxUploadBytes+128<<10)
		if err := r.ParseMultipartForm(2 << 20); err != nil {
			httpx.Fail(w, r, httpx.NewError(http.StatusBadRequest, "INVALID_MULTIPART", "Form absensi tidak valid atau file melebihi batas"))
			return
		}
		if r.MultipartForm != nil {
			defer r.MultipartForm.RemoveAll()
		}
		lat, err := parseOptFloat(r.FormValue("latitude"))
		if err != nil {
			httpx.Fail(w, r, httpx.Validation(httpx.Detail{Field: "latitude", Issue: "Latitude tidak valid"}))
			return
		}
		lng, err := parseOptFloat(r.FormValue("longitude"))
		if err != nil {
			httpx.Fail(w, r, httpx.Validation(httpx.Detail{Field: "longitude", Issue: "Longitude tidak valid"}))
			return
		}
		acc, err := parseOptFloat(r.FormValue("gps_accuracy_meters"))
		if err != nil {
			httpx.Fail(w, r, httpx.Validation(httpx.Detail{Field: "gps_accuracy_meters", Issue: "Akurasi GPS tidak valid"}))
			return
		}
		in = domain.CheckInInput{
			WorkMode:          r.FormValue("work_mode"),
			Latitude:          lat,
			Longitude:         lng,
			GPSAccuracyMeters: acc,
			Notes:             r.FormValue("notes"),
		}
		var fileErr error
		selfie, selfieName, fileErr = readFormFile(r, "selfie", domain.MaxUploadBytes)
		if fileErr != nil {
			httpx.Fail(w, r, fileErr)
			return
		}
	} else {
		if err := httpx.DecodeJSON(r, &in); err != nil {
			httpx.Fail(w, r, err)
			return
		}
	}

	ri := httpx.InfoFrom(r.Context())
	rec, err := h.svc.CheckIn(r.Context(), p.UserID, in, selfie, selfieName, ri.IP, ri.UserAgent)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusCreated, rec)
}

func (h *Handler) checkOut(w http.ResponseWriter, r *http.Request) {
	p := rbac.PrincipalFrom(r.Context())
	var in domain.CheckOutInput
	var selfie []byte
	var selfieName string

	if isMultipart(r) {
		r.Body = http.MaxBytesReader(w, r.Body, domain.MaxUploadBytes+128<<10)
		if err := r.ParseMultipartForm(2 << 20); err != nil {
			httpx.Fail(w, r, httpx.NewError(http.StatusBadRequest, "INVALID_MULTIPART", "Form check-out tidak valid atau file melebihi batas"))
			return
		}
		if r.MultipartForm != nil {
			defer r.MultipartForm.RemoveAll()
		}
		lat, err := parseOptFloat(r.FormValue("latitude"))
		if err != nil {
			httpx.Fail(w, r, httpx.Validation(httpx.Detail{Field: "latitude", Issue: "Latitude tidak valid"}))
			return
		}
		lng, err := parseOptFloat(r.FormValue("longitude"))
		if err != nil {
			httpx.Fail(w, r, httpx.Validation(httpx.Detail{Field: "longitude", Issue: "Longitude tidak valid"}))
			return
		}
		acc, err := parseOptFloat(r.FormValue("gps_accuracy_meters"))
		if err != nil {
			httpx.Fail(w, r, httpx.Validation(httpx.Detail{Field: "gps_accuracy_meters", Issue: "Akurasi GPS tidak valid"}))
			return
		}
		in = domain.CheckOutInput{
			Latitude:          lat,
			Longitude:         lng,
			GPSAccuracyMeters: acc,
			Notes:             r.FormValue("notes"),
		}
		var fileErr error
		selfie, selfieName, fileErr = readFormFile(r, "selfie", domain.MaxUploadBytes)
		if fileErr != nil {
			httpx.Fail(w, r, fileErr)
			return
		}
	} else {
		if err := httpx.DecodeJSON(r, &in); err != nil {
			httpx.Fail(w, r, err)
			return
		}
	}

	rec, err := h.svc.CheckOut(r.Context(), p.UserID, in, selfie, selfieName)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, rec)
}

func (h *Handler) listRecords(w http.ResponseWriter, r *http.Request) {
	scope := rbac.ScopeFrom(r.Context())
	q := r.URL.Query()
	var reqRev *bool
	if v := strings.ToLower(strings.TrimSpace(q.Get("requires_review"))); v == "true" || v == "false" {
		b := v == "true"
		reqRev = &b
	}
	f := domain.RecordFilter{
		From:           strings.TrimSpace(q.Get("from")),
		To:             strings.TrimSpace(q.Get("to")),
		EmployeeID:     parseOptUUID(q.Get("employee_id")),
		DepartmentID:   parseOptUUID(q.Get("department_id")),
		Status:         strings.ToUpper(strings.TrimSpace(q.Get("status"))),
		WorkMode:       strings.ToUpper(strings.TrimSpace(q.Get("work_mode"))),
		RequiresReview: reqRev,
		Search:         strings.TrimSpace(q.Get("q")),
	}
	pg := httpx.ParsePaging(r)
	items, total, err := h.svc.ListRecords(r.Context(), scope, f, pg)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSONMeta(w, r, http.StatusOK, items, pg.Meta(total))
}

func (h *Handler) reviewRecord(w http.ResponseWriter, r *http.Request) {
	p := rbac.PrincipalFrom(r.Context())
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	var in domain.ReviewInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	rec, err := h.svc.ReviewRecord(r.Context(), p.UserID, id, in)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, rec)
}

func (h *Handler) selfieURL(w http.ResponseWriter, r *http.Request) {
	p := rbac.PrincipalFrom(r.Context())
	scope := rbac.ScopeFrom(r.Context())
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	kind := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("type")))
	url, err := h.svc.GetSelfieURL(r.Context(), p.UserID, scope, id, kind)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, map[string]any{"url": url, "expires_in_seconds": 180})
}
