package handler

import (
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"hris/internal/httpx"
	"hris/internal/leave/service"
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
	heavy := func(f http.HandlerFunc) http.Handler {
		hd := authn(f)
		if h.heavyLimit != nil {
			hd = httpx.RateLimitByIP(h.heavyLimit)(hd)
		}
		return hd
	}

	// Master jenis cuti
	mux.Handle("GET /leaves/types", onlyAuth(h.listTypes))
	mux.Handle("POST /leaves/types", withAll("leave.config", h.createType))
	mux.Handle("PATCH /leaves/types/{id}", withAll("leave.config", h.updateType))

	// Saldo & buku besar mutasi cuti
	mux.Handle("GET /leaves/balances", onlyAuth(h.listBalances))
	mux.Handle("GET /leaves/balances/candidates", withAll("leave.manage", h.listDelegationCandidates))
	mux.Handle("GET /leaves/balances/{id}/ledger", onlyAuth(h.listLedger))
	mux.Handle("POST /leaves/balances/adjust", withAll("leave.manage", h.adjustBalance))
	mux.Handle("POST /leaves/balances/apply-joint-leave", withAll("leave.manage", h.applyJointLeave))
	mux.Handle("POST /leaves/balances/run-year-end", withAll("leave.manage", h.runYearEnd))

	// Pengajuan, revisi, pembatalan, lampiran & approval cuti
	mux.Handle("GET /leaves/requests", onlyAuth(h.listRequests))
	mux.Handle("POST /leaves/requests", with("leave.create", h.createRequest))
	mux.Handle("GET /leaves/requests/{id}", onlyAuth(h.getRequest))
	mux.Handle("GET /leaves/requests/{id}/attachment", onlyAuth(h.requestAttachment))
	mux.Handle("POST /leaves/requests/{id}/decision", onlyAuth(h.decideRequest))
	mux.Handle("POST /leaves/requests/{id}/cancel", onlyAuth(h.cancelRequest))
	mux.Handle("POST /leaves/requests/{id}/revise", with("leave.create", h.reviseRequest))

	// Kalender & laporan cuti
	mux.Handle("GET /leaves/calendar", with("leave.calendar", h.calendar))
	mux.Handle("GET /leaves/calendar/export.ics", with("leave.calendar", h.exportCalendarICS))
	mux.Handle("GET /leaves/report", onlyAuth(h.report))
	mux.Handle("GET /leaves/export", heavy(h.exportReport))

	// Delegasi approval & Inbox terpadu
	mux.Handle("GET /approvals/delegation-candidates", with("approval.delegate", h.listDelegationCandidates))
	mux.Handle("GET /approvals/delegations", with("approval.delegate", h.listDelegations))
	mux.Handle("POST /approvals/delegations", with("approval.delegate", h.createDelegation))
	mux.Handle("PATCH /approvals/delegations/{id}/deactivate", with("approval.delegate", h.deactivateDelegation))
	mux.Handle("GET /approvals/inbox", onlyAuth(h.inbox))
}

func resolveLeaveReadScope(p *rbac.Principal) (rbac.ResolvedScope, bool) {
	if p == nil {
		return rbac.ResolvedScope{Type: rbac.ScopeNone}, false
	}
	if p.Can("leave.read") {
		return rbac.ResolvedScope{
			Type: p.ScopeFor("leave.read"), EmployeeID: p.EmployeeID, DepartmentID: p.DepartmentID,
		}, true
	}
	if p.Can("leave.approve.hr") || p.Can("leave.manage") || p.Can("leave.config") {
		return rbac.ResolvedScope{Type: rbac.ScopeAll, EmployeeID: p.EmployeeID, DepartmentID: p.DepartmentID}, true
	}
	if p.Can("leave.create") {
		return rbac.ResolvedScope{Type: rbac.ScopeSelf, EmployeeID: p.EmployeeID, DepartmentID: p.DepartmentID}, true
	}
	return rbac.ResolvedScope{Type: rbac.ScopeNone}, false
}

func resolveLeaveReportScope(p *rbac.Principal) (rbac.ResolvedScope, bool) {
	if p == nil {
		return rbac.ResolvedScope{Type: rbac.ScopeNone}, false
	}
	for _, perm := range []string{"report.hr", "leave.manage"} {
		if sc := p.ScopeFor(perm); sc == rbac.ScopeAll {
			return rbac.ResolvedScope{Type: rbac.ScopeAll, EmployeeID: p.EmployeeID, DepartmentID: p.DepartmentID}, true
		}
	}
	if sc := p.ScopeFor("report.hr"); sc != rbac.ScopeNone && sc != rbac.ScopeSelf {
		return rbac.ResolvedScope{Type: sc, EmployeeID: p.EmployeeID, DepartmentID: p.DepartmentID}, true
	}
	return rbac.ResolvedScope{Type: rbac.ScopeNone}, false
}

func (h *Handler) deny(w http.ResponseWriter, r *http.Request, perm string) {
	h.mw.LogAccessDenied(r.Context(), rbac.PrincipalFrom(r.Context()), perm, r.Method, r.URL.Path)
	httpx.Fail(w, r, httpx.ErrForbidden)
}

func isMultipart(r *http.Request) bool {
	return strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "multipart/form-data")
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

func readFormFile(r *http.Request, field string, maxBytes int64) ([]byte, string, error) {
	f, hdr, err := r.FormFile(field)
	if err == http.ErrMissingFile {
		return nil, "", nil
	}
	if err != nil {
		return nil, "", err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		return nil, "", err
	}
	if int64(len(data)) > maxBytes {
		return nil, "", httpx.NewError(http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "Ukuran lampiran maksimal 5 MB")
	}
	return data, hdr.Filename, nil
}
