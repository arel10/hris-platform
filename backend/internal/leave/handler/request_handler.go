package handler

import (
	"net/http"
	"strings"

	"github.com/google/uuid"

	"hris/internal/httpx"
	"hris/internal/leave/domain"
	"hris/internal/rbac"
)

func (h *Handler) listRequests(w http.ResponseWriter, r *http.Request) {
	p := rbac.PrincipalFrom(r.Context())
	scope, ok := resolveLeaveReadScope(p)
	if !ok {
		h.deny(w, r, "leave.read")
		return
	}
	q := r.URL.Query()
	f := domain.LeaveRequestFilter{
		Year:        parseOptInt(q.Get("year")),
		Status:      strings.ToUpper(strings.TrimSpace(q.Get("status"))),
		LeaveTypeID: parseOptUUID(q.Get("leave_type_id")),
		EmployeeID:  parseOptUUID(q.Get("employee_id")),
		Search:      q.Get("q"),
	}
	page := httpx.ParsePaging(r)
	items, total, err := h.svc.ListRequests(r.Context(), scope, p.UserID, f, page)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSONMeta(w, r, http.StatusOK, items, page.Meta(total))
}

func (h *Handler) getRequest(w http.ResponseWriter, r *http.Request) {
	p := rbac.PrincipalFrom(r.Context())
	scope, ok := resolveLeaveReadScope(p)
	if !ok {
		h.deny(w, r, "leave.read")
		return
	}
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpx.Fail(w, r, httpx.Validation(httpx.Detail{Field: "id", Issue: "ID pengajuan tidak valid"}))
		return
	}
	item, err := h.svc.GetRequest(r.Context(), scope, p.UserID, id)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, item)
}

func decodeLeaveRequest(r *http.Request) (domain.LeaveRequestInput, []byte, string, error) {
	var in domain.LeaveRequestInput
	var attachData []byte
	var attachName string
	if isMultipart(r) {
		r.Body = http.MaxBytesReader(nil, r.Body, domain.MaxUploadBytes+64*1024)
		if err := r.ParseMultipartForm(domain.MaxUploadBytes + 32*1024); err != nil {
			return in, nil, "", httpx.NewError(http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "Ukuran permintaan melebihi batas maksimal 5 MB")
		}
		if ltID, err := uuid.Parse(strings.TrimSpace(r.FormValue("leave_type_id"))); err == nil {
			in.LeaveTypeID = ltID
		}
		in.StartDate = r.FormValue("start_date")
		in.EndDate = r.FormValue("end_date")
		in.DayPortion = r.FormValue("day_portion")
		in.Reason = r.FormValue("reason")
		var err error
		attachData, attachName, err = readFormFile(r, "attachment", domain.MaxUploadBytes)
		if err != nil {
			return in, nil, "", err
		}
	} else {
		if err := httpx.DecodeJSON(r, &in); err != nil {
			return in, nil, "", err
		}
	}
	return in, attachData, attachName, nil
}

func (h *Handler) createRequest(w http.ResponseWriter, r *http.Request) {
	in, attachData, attachName, err := decodeLeaveRequest(r)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	p := rbac.PrincipalFrom(r.Context())
	created, err := h.svc.CreateRequest(r.Context(), p.UserID, in, attachData, attachName)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusCreated, created)
}

func (h *Handler) reviseRequest(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpx.Fail(w, r, httpx.Validation(httpx.Detail{Field: "id", Issue: "ID pengajuan tidak valid"}))
		return
	}
	in, attachData, attachName, err := decodeLeaveRequest(r)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	p := rbac.PrincipalFrom(r.Context())
	revised, err := h.svc.ReviseRequest(r.Context(), p.UserID, id, in, attachData, attachName)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusCreated, revised)
}

func (h *Handler) requestAttachment(w http.ResponseWriter, r *http.Request) {
	p := rbac.PrincipalFrom(r.Context())
	scope, ok := resolveLeaveReadScope(p)
	if !ok {
		h.deny(w, r, "leave.read")
		return
	}
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpx.Fail(w, r, httpx.Validation(httpx.Detail{Field: "id", Issue: "ID pengajuan tidak valid"}))
		return
	}
	url, err := h.svc.GetAttachmentURL(r.Context(), scope, p.UserID, id)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, map[string]any{"url": url})
}

func (h *Handler) decideRequest(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpx.Fail(w, r, httpx.Validation(httpx.Detail{Field: "id", Issue: "ID pengajuan tidak valid"}))
		return
	}
	var in domain.DecisionInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	p := rbac.PrincipalFrom(r.Context())
	updated, err := h.svc.DecideRequest(r.Context(), p, id, in)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, updated)
}

func (h *Handler) cancelRequest(w http.ResponseWriter, r *http.Request) {
	p := rbac.PrincipalFrom(r.Context())
	if !p.Can("leave.create") && !p.Can("leave.manage") {
		h.deny(w, r, "leave.create")
		return
	}
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpx.Fail(w, r, httpx.Validation(httpx.Detail{Field: "id", Issue: "ID pengajuan tidak valid"}))
		return
	}
	var in domain.CancelInput
	if r.ContentLength > 0 {
		if err := httpx.DecodeJSON(r, &in); err != nil {
			httpx.Fail(w, r, err)
			return
		}
	}
	updated, err := h.svc.CancelRequest(r.Context(), p, id, in)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, updated)
}
