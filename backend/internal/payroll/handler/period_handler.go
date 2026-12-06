package handler

import (
	"net/http"

	"hris/internal/httpx"
	"hris/internal/payroll/domain"
	"hris/internal/rbac"
)

func (h *Handler) listPeriods(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.ListPeriods(r.Context(), parseOptInt(r.URL.Query().Get("year")))
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, items)
}

func (h *Handler) createPeriod(w http.ResponseWriter, r *http.Request) {
	p := rbac.PrincipalFrom(r.Context())
	var in domain.CreatePeriodInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	created, err := h.svc.CreatePeriod(r.Context(), p.UserID, in)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusCreated, created)
}

func (h *Handler) getPeriodDetail(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	res, err := h.svc.GetPeriodDetail(r.Context(), id)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, res)
}

func (h *Handler) calculatePeriod(w http.ResponseWriter, r *http.Request) {
	p := rbac.PrincipalFrom(r.Context())
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	period, err := h.svc.StartCalculatePeriod(r.Context(), p.UserID, id)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusAccepted, period)
}

func (h *Handler) listRecords(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	q := r.URL.Query()
	page := httpx.ParsePaging(r)
	items, total, err := h.svc.ListRecords(r.Context(), id, domain.RecordFilter{
		DepartmentID: parseOptUUID(q.Get("department_id")),
		Search:       q.Get("q"),
	}, page)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSONMeta(w, r, http.StatusOK, items, page.Meta(total))
}

func (h *Handler) getRecordDetail(w http.ResponseWriter, r *http.Request) {
	periodID, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	recID, err := httpx.PathUUID(r, "recordId")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	rec, err := h.svc.GetRecordDetail(r.Context(), periodID, recID)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, rec)
}

func (h *Handler) verifyPeriod(w http.ResponseWriter, r *http.Request) {
	p := rbac.PrincipalFrom(r.Context())
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	var in struct {
		Notes string `json:"notes"`
	}
	if r.Body != nil && r.ContentLength != 0 {
		if err := httpx.DecodeJSON(r, &in); err != nil {
			httpx.Fail(w, r, err)
			return
		}
	}
	updated, err := h.svc.VerifyPeriod(r.Context(), p, id, in.Notes)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, updated)
}

func (h *Handler) approvePeriod(w http.ResponseWriter, r *http.Request) {
	p := rbac.PrincipalFrom(r.Context())
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	var in domain.PeriodDecisionInput
	if r.Body != nil && r.ContentLength != 0 {
		if err := httpx.DecodeJSON(r, &in); err != nil {
			httpx.Fail(w, r, err)
			return
		}
	}
	updated, err := h.svc.ApprovePeriod(r.Context(), p, id, in)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, updated)
}

func (h *Handler) lockPeriod(w http.ResponseWriter, r *http.Request) {
	p := rbac.PrincipalFrom(r.Context())
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	locked, err := h.svc.LockPeriod(r.Context(), p, id)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, locked)
}
