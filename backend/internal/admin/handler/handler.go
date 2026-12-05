package handler

import (
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"

	"hris/internal/admin/domain"
	"hris/internal/admin/service"
	"hris/internal/httpx"
	"hris/internal/rbac"
	"hris/internal/security"
)

// Handler menerjemahkan request HTTP menjadi pemanggilan Service admin.
type Handler struct {
	svc *service.Service
	mw  *rbac.Middleware
}

func New(svc *service.Service, mw *rbac.Middleware) *Handler {
	return &Handler{svc: svc, mw: mw}
}

// Register memasang seluruh endpoint /system/* pada mux (prefix /api/v1 ditangani pemanggil).
func (h *Handler) Register(mux *http.ServeMux) {
	authn := h.mw.Authenticate(security.StageFull)
	withPerm := func(perm string, fn http.HandlerFunc) http.Handler {
		return authn(h.mw.Require(perm)(fn))
	}
	manage := func(fn http.HandlerFunc) http.Handler {
		return authn(h.mw.RequireAll("system.manage")(fn))
	}

	mux.Handle("GET /system/permissions", manage(h.listPermissions))

	mux.Handle("GET /system/roles", manage(h.listRoles))
	mux.Handle("POST /system/roles", manage(h.createRole))
	mux.Handle("GET /system/roles/{id}", manage(h.getRole))
	mux.Handle("PUT /system/roles/{id}", manage(h.updateRole))
	mux.Handle("DELETE /system/roles/{id}", manage(h.deleteRole))

	mux.Handle("GET /system/users", manage(h.listUsers))
	mux.Handle("POST /system/users", manage(h.createUser))
	mux.Handle("POST /system/users/{id}/resend-activation", manage(h.resendActivation))
	mux.Handle("POST /system/users/{id}/reset-2fa", manage(h.reset2FA))
	mux.Handle("PATCH /system/users/{id}/status", manage(h.setUserStatus))
	mux.Handle("PATCH /system/users/{id}/role", manage(h.setUserRole))

	mux.Handle("GET /system/audit-logs", withPerm("audit.read", h.listAuditLogs))
}

func (h *Handler) listPermissions(w http.ResponseWriter, r *http.Request) {
	perms, err := h.svc.ListPermissions(r.Context())
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSONMeta(w, r, http.StatusOK, perms, map[string]any{"scopes": domain.AllScopes})
}

func (h *Handler) listAuditLogs(w http.ResponseWriter, r *http.Request) {
	filter, err := parseAuditFilter(r.URL.Query())
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	page := httpx.ParsePaging(r)
	res, err := h.svc.ListAuditLogs(r.Context(), rbac.PrincipalFrom(r.Context()), rbac.ScopeFrom(r.Context()), filter, page)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSONMeta(w, r, http.StatusOK, res.Items, page.Meta(res.Total))
}

func parseAuditFilter(q url.Values) (domain.AuditFilter, error) {
	var f domain.AuditFilter
	if v := q.Get("actor_user_id"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			return f, httpx.Validation(httpx.Detail{Field: "actor_user_id", Issue: "UUID tidak valid"})
		}
		f.ActorUserID = &id
	}
	if v := q.Get("entity_id"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			return f, httpx.Validation(httpx.Detail{Field: "entity_id", Issue: "UUID tidak valid"})
		}
		f.EntityID = &id
	}
	f.Action = strings.ToUpper(strings.TrimSpace(q.Get("action")))
	if len(f.Action) > 100 {
		f.Action = f.Action[:100]
	}
	f.EntityType = strings.ToUpper(strings.TrimSpace(q.Get("entity_type")))
	f.Severity = strings.ToUpper(strings.TrimSpace(q.Get("severity")))

	if v := q.Get("from"); v != "" {
		t, err := parseFlexibleTime(v, false)
		if err != nil {
			return f, httpx.Validation(httpx.Detail{Field: "from", Issue: "Gunakan format ISO-8601 atau YYYY-MM-DD"})
		}
		f.From = &t
	}
	if v := q.Get("to"); v != "" {
		t, err := parseFlexibleTime(v, true)
		if err != nil {
			return f, httpx.Validation(httpx.Detail{Field: "to", Issue: "Gunakan format ISO-8601 atau YYYY-MM-DD"})
		}
		f.To = &t
	}
	return f, nil
}

func parseFlexibleTime(v string, endOfDate bool) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339, v); err == nil {
		return t, nil
	}
	d, err := time.Parse("2006-01-02", v)
	if err != nil {
		return time.Time{}, err
	}
	if endOfDate {
		d = d.AddDate(0, 0, 1)
	}
	return d, nil
}
