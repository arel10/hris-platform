package handler

import (
	"net/http"
	"strings"

	"hris/internal/attendance/domain"
	"hris/internal/httpx"
	"hris/internal/rbac"
)

func (h *Handler) listOvertime(w http.ResponseWriter, r *http.Request) {
	scope := rbac.ScopeFrom(r.Context())
	q := r.URL.Query()
	f := domain.OvertimeFilter{
		Status:     strings.ToUpper(strings.TrimSpace(q.Get("status"))),
		From:       strings.TrimSpace(q.Get("from")),
		To:         strings.TrimSpace(q.Get("to")),
		EmployeeID: parseOptUUID(q.Get("employee_id")),
	}
	pg := httpx.ParsePaging(r)
	items, total, err := h.svc.ListOvertime(r.Context(), scope, f, pg)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSONMeta(w, r, http.StatusOK, items, pg.Meta(total))
}

func (h *Handler) createOvertime(w http.ResponseWriter, r *http.Request) {
	p := rbac.PrincipalFrom(r.Context())
	var in domain.OvertimeInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	o, err := h.svc.CreateOvertime(r.Context(), p.UserID, in)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusCreated, o)
}

func (h *Handler) decideOvertime(w http.ResponseWriter, r *http.Request) {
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
	o, err := h.svc.DecideOvertime(r.Context(), p.UserID, p.EmployeeID, scope, id, in)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, o)
}

func (h *Handler) cancelOvertime(w http.ResponseWriter, r *http.Request) {
	p := rbac.PrincipalFrom(r.Context())
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	o, err := h.svc.CancelOvertime(r.Context(), p.UserID, id)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, o)
}
