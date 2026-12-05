package handler

import (
	"net/http"
	"strings"

	"github.com/google/uuid"

	"hris/internal/httpx"
	"hris/internal/org/domain"
	"hris/internal/org/service"
	"hris/internal/rbac"
	"hris/internal/security"
)

type Handler struct {
	svc *service.Service
	mw  *rbac.Middleware
}

func New(svc *service.Service, mw *rbac.Middleware) *Handler { return &Handler{svc: svc, mw: mw} }

func (h *Handler) Register(mux *http.ServeMux) {
	authn := h.mw.Authenticate(security.StageFull)
	read := func(f http.HandlerFunc) http.Handler { return authn(h.mw.Require("org.read")(f)) }
	manage := func(f http.HandlerFunc) http.Handler { return authn(h.mw.RequireAll("org.manage")(f)) }

	mux.Handle("GET /org/departments", read(h.listDepartments))
	mux.Handle("POST /org/departments", manage(h.createDepartment))
	mux.Handle("PATCH /org/departments/{id}", manage(h.updateDepartment))

	mux.Handle("GET /org/positions", read(h.listPositions))
	mux.Handle("POST /org/positions", manage(h.createPosition))
	mux.Handle("PATCH /org/positions/{id}", manage(h.updatePosition))

	mux.Handle("GET /org/office-locations", read(h.listOffices))
	mux.Handle("POST /org/office-locations", manage(h.createOffice))
	mux.Handle("PATCH /org/office-locations/{id}", manage(h.updateOffice))
}

func listFilter(r *http.Request) domain.ListFilter {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if len(q) > 100 {
		q = q[:100]
	}
	f := domain.ListFilter{Search: q}
	switch r.URL.Query().Get("active") {
	case "true":
		t := true
		f.Active = &t
	case "false":
		t := false
		f.Active = &t
	}
	return f
}

func actorID(r *http.Request) uuid.UUID { return rbac.PrincipalFrom(r.Context()).UserID }

func respondList[T any](w http.ResponseWriter, r *http.Request, res domain.PageResult[T], err error, p httpx.PageRequest) {
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSONMeta(w, r, http.StatusOK, res.Items, p.Meta(res.Total))
}

func respond[T any](w http.ResponseWriter, r *http.Request, status int, v T, err error) {
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, status, v)
}

// ---------- Departments ----------

func (h *Handler) listDepartments(w http.ResponseWriter, r *http.Request) {
	p := httpx.ParsePaging(r)
	res, err := h.svc.ListDepartments(r.Context(), listFilter(r), p)
	respondList(w, r, res, err, p)
}

func (h *Handler) createDepartment(w http.ResponseWriter, r *http.Request) {
	var in domain.DepartmentInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	v, err := h.svc.CreateDepartment(r.Context(), actorID(r), in)
	respond(w, r, http.StatusCreated, v, err)
}

func (h *Handler) updateDepartment(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	var in domain.DepartmentInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	v, err := h.svc.UpdateDepartment(r.Context(), actorID(r), id, in)
	respond(w, r, http.StatusOK, v, err)
}

// ---------- Positions ----------

func (h *Handler) listPositions(w http.ResponseWriter, r *http.Request) {
	p := httpx.ParsePaging(r)
	res, err := h.svc.ListPositions(r.Context(), listFilter(r), p)
	respondList(w, r, res, err, p)
}

func (h *Handler) createPosition(w http.ResponseWriter, r *http.Request) {
	var in domain.PositionInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	v, err := h.svc.CreatePosition(r.Context(), actorID(r), in)
	respond(w, r, http.StatusCreated, v, err)
}

func (h *Handler) updatePosition(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	var in domain.PositionInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	v, err := h.svc.UpdatePosition(r.Context(), actorID(r), id, in)
	respond(w, r, http.StatusOK, v, err)
}

// ---------- Office locations ----------

func (h *Handler) listOffices(w http.ResponseWriter, r *http.Request) {
	p := httpx.ParsePaging(r)
	res, err := h.svc.ListOfficeLocations(r.Context(), listFilter(r), p)
	respondList(w, r, res, err, p)
}

func (h *Handler) createOffice(w http.ResponseWriter, r *http.Request) {
	var in domain.OfficeLocationInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	v, err := h.svc.CreateOfficeLocation(r.Context(), actorID(r), in)
	respond(w, r, http.StatusCreated, v, err)
}

func (h *Handler) updateOffice(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	var in domain.OfficeLocationInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	v, err := h.svc.UpdateOfficeLocation(r.Context(), actorID(r), id, in)
	respond(w, r, http.StatusOK, v, err)
}
