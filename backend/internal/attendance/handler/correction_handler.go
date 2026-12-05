package handler

import (
	"net/http"
	"strings"

	"hris/internal/attendance/domain"
	"hris/internal/httpx"
	"hris/internal/rbac"
)

func (h *Handler) listCorrections(w http.ResponseWriter, r *http.Request) {
	scope := rbac.ScopeFrom(r.Context())
	q := r.URL.Query()
	f := domain.CorrectionFilter{
		Status:     strings.ToUpper(strings.TrimSpace(q.Get("status"))),
		From:       strings.TrimSpace(q.Get("from")),
		To:         strings.TrimSpace(q.Get("to")),
		EmployeeID: parseOptUUID(q.Get("employee_id")),
	}
	pg := httpx.ParsePaging(r)
	items, total, err := h.svc.ListCorrections(r.Context(), scope, f, pg)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSONMeta(w, r, http.StatusOK, items, pg.Meta(total))
}

func (h *Handler) createCorrection(w http.ResponseWriter, r *http.Request) {
	p := rbac.PrincipalFrom(r.Context())
	var in domain.CorrectionInput
	var attach []byte
	var attachName string

	if isMultipart(r) {
		r.Body = http.MaxBytesReader(w, r.Body, domain.MaxUploadBytes+128<<10)
		if err := r.ParseMultipartForm(2 << 20); err != nil {
			httpx.Fail(w, r, httpx.NewError(http.StatusBadRequest, "INVALID_MULTIPART", "Form koreksi tidak valid atau file melebihi batas"))
			return
		}
		if r.MultipartForm != nil {
			defer r.MultipartForm.RemoveAll()
		}
		ci, err := parseOptTime(r.FormValue("requested_check_in"))
		if err != nil {
			httpx.Fail(w, r, httpx.Validation(httpx.Detail{Field: "requested_check_in", Issue: "Format waktu check-in harus RFC3339"}))
			return
		}
		co, err := parseOptTime(r.FormValue("requested_check_out"))
		if err != nil {
			httpx.Fail(w, r, httpx.Validation(httpx.Detail{Field: "requested_check_out", Issue: "Format waktu check-out harus RFC3339"}))
			return
		}
		in = domain.CorrectionInput{
			AttendanceDate:    r.FormValue("attendance_date"),
			RequestedCheckIn:  ci,
			RequestedCheckOut: co,
			Reason:            r.FormValue("reason"),
		}
		var fileErr error
		attach, attachName, fileErr = readFormFile(r, "attachment", domain.MaxUploadBytes)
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

	c, err := h.svc.CreateCorrection(r.Context(), p.UserID, in, attach, attachName)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusCreated, c)
}

func (h *Handler) decideCorrection(w http.ResponseWriter, r *http.Request) {
	p := rbac.PrincipalFrom(r.Context())
	scope := rbac.ScopeFrom(r.Context())
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	var in domain.DecisionInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	c, err := h.svc.DecideCorrection(r.Context(), p.UserID, p.EmployeeID, scope, id, in)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, c)
}

func (h *Handler) cancelCorrection(w http.ResponseWriter, r *http.Request) {
	p := rbac.PrincipalFrom(r.Context())
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	c, err := h.svc.CancelCorrection(r.Context(), p.UserID, id)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, c)
}

func (h *Handler) correctionAttachment(w http.ResponseWriter, r *http.Request) {
	p := rbac.PrincipalFrom(r.Context())
	scope := rbac.ScopeFrom(r.Context())
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	url, err := h.svc.GetCorrectionAttachmentURL(r.Context(), p.UserID, scope, id)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, map[string]any{"url": url, "expires_in_seconds": 180})
}
