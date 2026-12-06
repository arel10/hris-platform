package handler

import (
	"net/http"

	"github.com/google/uuid"

	"hris/internal/httpx"
	"hris/internal/leave/domain"
	"hris/internal/rbac"
)

func (h *Handler) listTypes(w http.ResponseWriter, r *http.Request) {
	p := rbac.PrincipalFrom(r.Context())
	if _, ok := resolveLeaveReadScope(p); !ok {
		h.deny(w, r, "leave.read")
		return
	}
	includeInactive := r.URL.Query().Get("include_inactive") == "true" && p.Can("leave.config")
	items, err := h.svc.ListLeaveTypes(r.Context(), includeInactive)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, items)
}

func (h *Handler) createType(w http.ResponseWriter, r *http.Request) {
	var in domain.LeaveTypeInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	p := rbac.PrincipalFrom(r.Context())
	created, err := h.svc.CreateLeaveType(r.Context(), p.UserID, in)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusCreated, created)
}

func (h *Handler) updateType(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpx.Fail(w, r, httpx.Validation(httpx.Detail{Field: "id", Issue: "ID jenis cuti tidak valid"}))
		return
	}
	var in domain.LeaveTypeInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	p := rbac.PrincipalFrom(r.Context())
	updated, err := h.svc.UpdateLeaveType(r.Context(), p.UserID, id, in)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, updated)
}

func (h *Handler) listBalances(w http.ResponseWriter, r *http.Request) {
	p := rbac.PrincipalFrom(r.Context())
	scope, ok := resolveLeaveReadScope(p)
	if !ok {
		h.deny(w, r, "leave.read")
		return
	}
	q := r.URL.Query()
	f := domain.BalanceFilter{
		Year:         parseOptInt(q.Get("year")),
		EmployeeID:   parseOptUUID(q.Get("employee_id")),
		DepartmentID: parseOptUUID(q.Get("department_id")),
		Search:       q.Get("q"),
	}
	items, err := h.svc.ListBalances(r.Context(), scope, f)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, items)
}

func (h *Handler) listLedger(w http.ResponseWriter, r *http.Request) {
	p := rbac.PrincipalFrom(r.Context())
	scope, ok := resolveLeaveReadScope(p)
	if !ok {
		h.deny(w, r, "leave.read")
		return
	}
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpx.Fail(w, r, httpx.Validation(httpx.Detail{Field: "id", Issue: "ID saldo tidak valid"}))
		return
	}
	bal, entries, err := h.svc.ListLedger(r.Context(), scope, id)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, map[string]any{
		"balance": bal,
		"entries": entries,
	})
}

func (h *Handler) adjustBalance(w http.ResponseWriter, r *http.Request) {
	var in domain.AdjustBalanceInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	p := rbac.PrincipalFrom(r.Context())
	updated, err := h.svc.AdjustBalance(r.Context(), p, in)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, updated)
}

func (h *Handler) applyJointLeave(w http.ResponseWriter, r *http.Request) {
	var in domain.ApplyJointLeaveInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	p := rbac.PrincipalFrom(r.Context())
	res, err := h.svc.ApplyJointLeave(r.Context(), p.UserID, in)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, res)
}

func (h *Handler) runYearEnd(w http.ResponseWriter, r *http.Request) {
	var body struct {
		NewYear int `json:"new_year"`
	}
	if r.ContentLength > 0 {
		if err := httpx.DecodeJSON(r, &body); err != nil {
			httpx.Fail(w, r, err)
			return
		}
	}
	p := rbac.PrincipalFrom(r.Context())
	uid := p.UserID
	res, err := h.svc.RunYearEnd(r.Context(), &uid, body.NewYear)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, res)
}
