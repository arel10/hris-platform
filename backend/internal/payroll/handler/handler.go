package handler

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"hris/internal/httpx"
	"hris/internal/payroll/service"
	"hris/internal/rbac"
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
	onlyAuth := func(f http.HandlerFunc) http.Handler { return authn(f) }
	heavyAll := func(perm string, f http.HandlerFunc) http.Handler {
		hd := withAll(perm, f)
		if h.heavyLimit != nil {
			hd = httpx.RateLimitByIP(h.heavyLimit)(hd)
		}
		return hd
	}
	heavyWith := func(perm string, f http.HandlerFunc) http.Handler {
		hd := with(perm, f)
		if h.heavyLimit != nil {
			hd = httpx.RateLimitByIP(h.heavyLimit)(hd)
		}
		return hd
	}

	// Master komponen gaji & struktur gaji individu
	mux.Handle("GET /payroll/components", onlyAuth(h.listComponents))
	mux.Handle("POST /payroll/components", withAll("payroll.config", h.createComponent))
	mux.Handle("PATCH /payroll/components/{id}", withAll("payroll.config", h.updateComponent))
	mux.Handle("GET /payroll/employees/structures", with("payroll.read", h.listSalarySummaries))
	mux.Handle("GET /payroll/employees/{id}/structure", with("payroll.read", h.getEmployeeStructure))
	mux.Handle("PUT /payroll/employees/{id}/structure", withAll("payroll.manage", h.updateEmployeeStructure))

	// Periode payroll, kalkulasi batch, approval, locking & export
	mux.Handle("GET /payroll/periods", withAll("payroll.read", h.listPeriods))
	mux.Handle("POST /payroll/periods", withAll("payroll.manage", h.createPeriod))
	mux.Handle("GET /payroll/periods/{id}", withAll("payroll.read", h.getPeriodDetail))
	mux.Handle("POST /payroll/periods/{id}/calculate", heavyAll("payroll.calculate", h.calculatePeriod))
	mux.Handle("GET /payroll/periods/{id}/records", withAll("payroll.read", h.listRecords))
	mux.Handle("GET /payroll/periods/{id}/records/{recordId}", withAll("payroll.read", h.getRecordDetail))
	mux.Handle("POST /payroll/periods/{id}/verify", withAll("payroll.verify", h.verifyPeriod))
	mux.Handle("POST /payroll/periods/{id}/approve", withAll("payroll.approve", h.approvePeriod))
	mux.Handle("POST /payroll/periods/{id}/lock", heavyAll("payroll.lock", h.lockPeriod))
	mux.Handle("GET /payroll/periods/{id}/export", heavyAll("payroll.export", h.exportPeriod))

	// Adjustments / rapel
	mux.Handle("GET /payroll/adjustments", withAll("payroll.read", h.listAdjustments))
	mux.Handle("POST /payroll/adjustments", withAll("payroll.manage", h.createAdjustment))
	mux.Handle("PATCH /payroll/adjustments/{id}/cancel", withAll("payroll.manage", h.cancelAdjustment))

	// Slip gaji (Employee SELF / Finance & Admin ALL)
	mux.Handle("GET /payroll/payslips", with("payslip.read", h.listPayslips))
	mux.Handle("GET /payroll/payslips/{id}", with("payslip.read", h.getPayslipDetail))
	mux.Handle("GET /payroll/payslips/{id}/download", heavyWith("payslip.read", h.downloadPayslip))
}

func (h *Handler) deny(w http.ResponseWriter, r *http.Request, perm string) {
	h.mw.LogAccessDenied(r.Context(), rbac.PrincipalFrom(r.Context()), perm, r.Method, r.URL.Path)
	httpx.Fail(w, r, httpx.ErrForbidden)
}

func parseOptInt(s string) int {
	v, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return 0
	}
	return v
}

func parseOptUUID(s string) *uuid.UUID {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	id, err := uuid.Parse(s)
	if err != nil {
		return nil
	}
	return &id
}
