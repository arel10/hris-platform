package handler

import (
	"fmt"
	"net/http"

	"hris/internal/httpx"
	"hris/internal/payroll/domain"
	"hris/internal/rbac"
)

func (h *Handler) listAdjustments(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page := httpx.ParsePaging(r)
	items, total, err := h.svc.ListAdjustments(r.Context(), parseOptUUID(q.Get("period_id")), q.Get("status"), page)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSONMeta(w, r, http.StatusOK, items, page.Meta(total))
}

func (h *Handler) createAdjustment(w http.ResponseWriter, r *http.Request) {
	p := rbac.PrincipalFrom(r.Context())
	var in domain.AdjustmentInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	created, err := h.svc.CreateAdjustment(r.Context(), p, in)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusCreated, created)
}

func (h *Handler) cancelAdjustment(w http.ResponseWriter, r *http.Request) {
	p := rbac.PrincipalFrom(r.Context())
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	updated, err := h.svc.CancelAdjustment(r.Context(), p.UserID, id)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, updated)
}

func (h *Handler) listPayslips(w http.ResponseWriter, r *http.Request) {
	scope := rbac.ScopeFrom(r.Context())
	q := r.URL.Query()
	page := httpx.ParsePaging(r)
	items, total, err := h.svc.ListPayslips(r.Context(), scope, domain.PayslipFilter{
		Year:       parseOptInt(q.Get("year")),
		PeriodID:   parseOptUUID(q.Get("period_id")),
		EmployeeID: parseOptUUID(q.Get("employee_id")),
		Search:     q.Get("q"),
	}, page)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSONMeta(w, r, http.StatusOK, items, page.Meta(total))
}

func (h *Handler) getPayslipDetail(w http.ResponseWriter, r *http.Request) {
	p := rbac.PrincipalFrom(r.Context())
	scope := rbac.ScopeFrom(r.Context())
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	slip, err := h.svc.GetPayslipDetail(r.Context(), p.UserID, scope, id)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, slip)
}

func (h *Handler) downloadPayslip(w http.ResponseWriter, r *http.Request) {
	p := rbac.PrincipalFrom(r.Context())
	scope := rbac.ScopeFrom(r.Context())
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	forceStream := r.URL.Query().Get("stream") == "1"
	dl, err := h.svc.DownloadPayslip(r.Context(), p.UserID, scope, id, forceStream)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	if dl.PresignedURL != "" {
		httpx.JSON(w, r, http.StatusOK, map[string]any{
			"url":                dl.PresignedURL,
			"expires_in_seconds": dl.ExpiresInSec,
		})
		return
	}
	w.Header().Set("Content-Type", dl.File.ContentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, dl.File.FileName))
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(dl.File.Data)
}

func (h *Handler) exportPeriod(w http.ResponseWriter, r *http.Request) {
	p := rbac.PrincipalFrom(r.Context())
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	q := r.URL.Query()
	file, err := h.svc.ExportPeriod(r.Context(), p.UserID, id, q.Get("type"), q.Get("format"), q.Get("bank_format"))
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
