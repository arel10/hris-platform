package handler

import (
	"fmt"
	"net/http"

	"github.com/google/uuid"

	"hris/internal/httpx"
	"hris/internal/leave/domain"
	"hris/internal/rbac"
)

func (h *Handler) calendar(w http.ResponseWriter, r *http.Request) {
	scope := rbac.ScopeFrom(r.Context())
	q := r.URL.Query()
	res, err := h.svc.Calendar(r.Context(), scope, parseOptInt(q.Get("year")), parseOptInt(q.Get("month")), parseOptUUID(q.Get("department_id")))
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, res)
}

func (h *Handler) exportCalendarICS(w http.ResponseWriter, r *http.Request) {
	scope := rbac.ScopeFrom(r.Context())
	q := r.URL.Query()
	file, err := h.svc.ExportCalendarICS(r.Context(), scope, parseOptInt(q.Get("year")), parseOptInt(q.Get("month")), parseOptUUID(q.Get("department_id")))
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", file.ContentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, file.FileName))
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(file.Data)
}

func (h *Handler) report(w http.ResponseWriter, r *http.Request) {
	p := rbac.PrincipalFrom(r.Context())
	scope, ok := resolveLeaveReportScope(p)
	if !ok {
		h.deny(w, r, "report.hr")
		return
	}
	q := r.URL.Query()
	res, err := h.svc.Report(r.Context(), scope, domain.LeaveReportFilter{
		Year:         parseOptInt(q.Get("year")),
		DepartmentID: parseOptUUID(q.Get("department_id")),
		Search:       q.Get("q"),
	})
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, res)
}

func (h *Handler) exportReport(w http.ResponseWriter, r *http.Request) {
	p := rbac.PrincipalFrom(r.Context())
	scope, ok := resolveLeaveReportScope(p)
	if !ok {
		h.deny(w, r, "report.hr")
		return
	}
	q := r.URL.Query()
	file, err := h.svc.ExportReport(r.Context(), p.UserID, scope, domain.LeaveReportFilter{
		Year:         parseOptInt(q.Get("year")),
		DepartmentID: parseOptUUID(q.Get("department_id")),
		Search:       q.Get("q"),
	}, q.Get("format"))
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", file.ContentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, file.FileName))
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(file.Data)
}

func (h *Handler) listDelegationCandidates(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.ListDelegationCandidates(r.Context())
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, items)
}

func (h *Handler) listDelegations(w http.ResponseWriter, r *http.Request) {
	scope := rbac.ScopeFrom(r.Context())
	items, err := h.svc.ListDelegations(r.Context(), scope)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, items)
}

func (h *Handler) createDelegation(w http.ResponseWriter, r *http.Request) {
	var in domain.DelegationInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	p := rbac.PrincipalFrom(r.Context())
	scope := rbac.ScopeFrom(r.Context())
	created, err := h.svc.CreateDelegation(r.Context(), p, scope, in)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusCreated, created)
}

func (h *Handler) deactivateDelegation(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpx.Fail(w, r, httpx.Validation(httpx.Detail{Field: "id", Issue: "ID delegasi tidak valid"}))
		return
	}
	p := rbac.PrincipalFrom(r.Context())
	scope := rbac.ScopeFrom(r.Context())
	updated, err := h.svc.DeactivateDelegation(r.Context(), p.UserID, scope, id)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, updated)
}

func (h *Handler) inbox(w http.ResponseWriter, r *http.Request) {
	p := rbac.PrincipalFrom(r.Context())
	ok, err := h.svc.HasInboxAccess(r.Context(), p)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	if !ok {
		h.deny(w, r, "approval.inbox")
		return
	}
	res, err := h.svc.Inbox(r.Context(), p, r.URL.Query().Get("type"))
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, res)
}
