package handler

import (
	"net/http"

	"hris/internal/httpx"
	"hris/internal/payroll/domain"
	"hris/internal/rbac"
)

func (h *Handler) listComponents(w http.ResponseWriter, r *http.Request) {
	p := rbac.PrincipalFrom(r.Context())
	if p == nil || (!p.Can("payroll.config") && !p.Can("payroll.read") && !p.Can("payroll.manage")) {
		h.deny(w, r, "payroll.read")
		return
	}
	activeOnly := r.URL.Query().Get("active_only") == "true"
	items, err := h.svc.ListComponents(r.Context(), activeOnly)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, items)
}

func (h *Handler) createComponent(w http.ResponseWriter, r *http.Request) {
	p := rbac.PrincipalFrom(r.Context())
	var in domain.ComponentInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	created, err := h.svc.CreateComponent(r.Context(), p.UserID, in)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusCreated, created)
}

func (h *Handler) updateComponent(w http.ResponseWriter, r *http.Request) {
	p := rbac.PrincipalFrom(r.Context())
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	var in domain.ComponentInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	updated, err := h.svc.UpdateComponent(r.Context(), p.UserID, id, in)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, updated)
}

func (h *Handler) listSalarySummaries(w http.ResponseWriter, r *http.Request) {
	scope := rbac.ScopeFrom(r.Context())
	q := r.URL.Query()
	includeResigned := q.Get("include_recent_resigned") == "true"
	items, err := h.svc.ListSalarySummaries(r.Context(), scope, q.Get("q"), parseOptUUID(q.Get("department_id")), includeResigned)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, items)
}

func (h *Handler) getEmployeeStructure(w http.ResponseWriter, r *http.Request) {
	p := rbac.PrincipalFrom(r.Context())
	scope := rbac.ScopeFrom(r.Context())
	empID, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	res, err := h.svc.GetEmployeeStructure(r.Context(), p, scope, empID)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, res)
}

func (h *Handler) updateEmployeeStructure(w http.ResponseWriter, r *http.Request) {
	p := rbac.PrincipalFrom(r.Context())
	empID, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	var in domain.UpdateSalaryStructureInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	updated, err := h.svc.UpdateEmployeeStructure(r.Context(), p, empID, in)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, updated)
}
