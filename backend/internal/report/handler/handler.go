package handler

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"hris/internal/httpx"
	"hris/internal/rbac"
	"hris/internal/report/service"
	"hris/internal/security"
)

type Handler struct {
	svc        *service.Service
	mw         *rbac.Middleware
	heavyLimit *httpx.RateLimiter
}

func New(svc *service.Service, mw *rbac.Middleware, heavyLimit *httpx.RateLimiter) *Handler {
	return &Handler{svc: svc, mw: mw, heavyLimit: heavyLimit}
}

func (h *Handler) Register(mux *http.ServeMux) {
	authn := h.mw.Authenticate(security.StageFull)
	with := func(perm string, f http.HandlerFunc) http.Handler { return authn(h.mw.Require(perm)(f)) }
	withAll := func(perm string, f http.HandlerFunc) http.Handler { return authn(h.mw.RequireAll(perm)(f)) }
	heavy := func(perm string, all bool, f http.HandlerFunc) http.Handler {
		var hd http.Handler
		if all {
			hd = withAll(perm, f)
		} else {
			hd = with(perm, f)
		}
		if h.heavyLimit != nil {
			hd = httpx.RateLimitByIP(h.heavyLimit)(hd)
		}
		return hd
	}

	mux.Handle("GET /reports/dashboard", with("report.dashboard", h.dashboard))
	mux.Handle("GET /reports/hr", with("report.hr", h.hrReport))
	mux.Handle("GET /reports/hr/export", heavy("report.hr", false, h.exportHR))
	mux.Handle("GET /reports/payroll", withAll("report.payroll", h.payrollReport))
	mux.Handle("GET /reports/payroll/export", heavy("report.payroll", true, h.exportPayroll))
}

func (h *Handler) dashboard(w http.ResponseWriter, r *http.Request) {
	p := rbac.PrincipalFrom(r.Context())
	res, err := h.svc.Dashboard(r.Context(), p)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, res)
}

func (h *Handler) hrReport(w http.ResponseWriter, r *http.Request) {
	scope := rbac.ScopeFrom(r.Context())
	year, _ := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("year")))
	res, err := h.svc.HRReport(r.Context(), scope, year)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, res)
}

func (h *Handler) exportHR(w http.ResponseWriter, r *http.Request) {
	p := rbac.PrincipalFrom(r.Context())
	scope := rbac.ScopeFrom(r.Context())
	year, _ := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("year")))
	file, err := h.svc.ExportHRReport(r.Context(), p.UserID, scope, year, r.URL.Query().Get("format"))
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

func (h *Handler) payrollReport(w http.ResponseWriter, r *http.Request) {
	year, _ := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("year")))
	res, err := h.svc.PayrollReport(r.Context(), year)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, res)
}

func (h *Handler) exportPayroll(w http.ResponseWriter, r *http.Request) {
	p := rbac.PrincipalFrom(r.Context())
	year, _ := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("year")))
	file, err := h.svc.ExportPayrollReport(r.Context(), p.UserID, year, r.URL.Query().Get("format"))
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
