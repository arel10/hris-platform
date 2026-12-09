package handler

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/google/uuid"

	"hris/internal/employee/domain"
	"hris/internal/employee/service"
	"hris/internal/httpx"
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

	mux.Handle("GET /employees/me", with("employee.read", h.me))
	mux.Handle("GET /employees/me/pdp-export", h.rateLimitAuth(authn(http.HandlerFunc(h.exportPDPMe))))
	mux.Handle("GET /employees", with("employee.read", h.list))
	mux.Handle("POST /employees/search", with("employee.read", h.search))
	mux.Handle("POST /employees", withAll("employee.create", h.create))
	mux.Handle("GET /employees/import/template", withAll("employee.import", h.importTemplate))
	mux.Handle("POST /employees/import", heavy("employee.import", true, h.importFile))
	mux.Handle("GET /employees/export", heavy("employee.export", false, h.export))
	mux.Handle("GET /employees/{id}", with("employee.read", h.get))
	mux.Handle("GET /employees/{id}/pdp-export", h.rateLimitAuth(authn(http.HandlerFunc(h.exportPDP))))
	mux.Handle("POST /employees/{id}/anonymize", withAll("system.manage", h.anonymizePII))
	mux.Handle("PATCH /employees/{id}", with("employee.update", h.update))
	mux.Handle("POST /employees/{id}/resend-activation", heavy("employee.create", true, h.resendActivation))
	mux.Handle("GET /employees/{id}/employments", with("employee.read", h.listEmployments))
	mux.Handle("POST /employees/{id}/employments", with("employee.update", h.changeEmployment))
	mux.Handle("PATCH /employees/{id}/status", withAll("employee.status", h.changeStatus))
	mux.Handle("GET /employees/{id}/bank-tax", with("employee.payroll_info.read", h.getBankTax))
	mux.Handle("PUT /employees/{id}/bank-tax", withAll("employee.payroll_info.update", h.putBankTax))
	mux.Handle("GET /employees/{id}/documents", with("employee.document.read", h.listDocuments))
	mux.Handle("POST /employees/{id}/documents", heavy("employee.document.manage", true, h.uploadDocument))
	mux.Handle("GET /employees/{id}/documents/{docId}/download", with("employee.document.read", h.downloadDocument))
	mux.Handle("DELETE /employees/{id}/documents/{docId}", withAll("employee.document.manage", h.deleteDocument))
}

func principal(r *http.Request) *rbac.Principal { return rbac.PrincipalFrom(r.Context()) }

func actorOf(r *http.Request) service.Actor {
	p := principal(r)
	return service.Actor{
		UserID:        p.UserID,
		CanAssignRole: p.ScopeFor("system.manage") == rbac.ScopeAll,
		IsSuperAdmin:  p.RoleCode == "SUPER_ADMIN",
	}
}

func respond[T any](w http.ResponseWriter, r *http.Request, status int, v T, err error) {
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, status, v)
}

func parseFilter(q url.Values) (domain.Filter, error) {
	search := strings.TrimSpace(q.Get("q"))
	if len(search) > 100 {
		search = search[:100]
	}
	f := domain.Filter{
		Search:         search,
		EmploymentType: q.Get("employment_type"),
		Status:         q.Get("status"),
	}
	for _, p := range []struct {
		key string
		dst **uuid.UUID
	}{{"department_id", &f.DepartmentID}, {"position_id", &f.PositionID}, {"office_location_id", &f.OfficeLocationID}} {
		if v := q.Get(p.key); v != "" {
			id, err := uuid.Parse(v)
			if err != nil {
				return f, httpx.Validation(httpx.Detail{Field: p.key, Issue: "UUID tidak valid"})
			}
			*p.dst = &id
		}
	}
	return f, nil
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	f, err := parseFilter(r.URL.Query())
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	p := httpx.ParsePaging(r)
	res, err := h.svc.List(r.Context(), rbac.ScopeFrom(r.Context()), f, p)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSONMeta(w, r, http.StatusOK, res.Items, p.Meta(res.Total))
}

// search menerima filter & pencarian NIK lewat JSON body agar NIK 16 digit tidak tercatat pada query URL/access log.
func (h *Handler) search(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Q                string `json:"q"`
		DepartmentID     string `json:"department_id"`
		PositionID       string `json:"position_id"`
		OfficeLocationID string `json:"office_location_id"`
		EmploymentType   string `json:"employment_type"`
		Status           string `json:"status"`
		Page             int    `json:"page"`
		PerPage          int    `json:"per_page"`
	}
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	q := url.Values{}
	if in.Q != "" {
		q.Set("q", in.Q)
	}
	if in.DepartmentID != "" {
		q.Set("department_id", in.DepartmentID)
	}
	if in.PositionID != "" {
		q.Set("position_id", in.PositionID)
	}
	if in.OfficeLocationID != "" {
		q.Set("office_location_id", in.OfficeLocationID)
	}
	if in.EmploymentType != "" {
		q.Set("employment_type", in.EmploymentType)
	}
	if in.Status != "" {
		q.Set("status", in.Status)
	}
	f, err := parseFilter(q)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	p := httpx.PageRequest{Page: in.Page, PerPage: in.PerPage}
	if p.Page < 1 {
		p.Page = httpx.DefaultPage
	}
	if p.Page > httpx.MaxPage {
		p.Page = httpx.MaxPage
	}
	if p.PerPage < 1 {
		p.PerPage = httpx.DefaultPerPage
	}
	if p.PerPage > httpx.MaxPerPage {
		p.PerPage = httpx.MaxPerPage
	}
	res, err := h.svc.List(r.Context(), rbac.ScopeFrom(r.Context()), f, p)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSONMeta(w, r, http.StatusOK, res.Items, p.Meta(res.Total))
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	d, err := h.svc.Me(r.Context(), principal(r).UserID)
	respond(w, r, http.StatusOK, d, err)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	d, err := h.svc.Get(r.Context(), rbac.ScopeFrom(r.Context()), id)
	respond(w, r, http.StatusOK, d, err)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var in domain.CreateInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	res, err := h.svc.Create(r.Context(), actorOf(r), in)
	respond(w, r, http.StatusCreated, res, err)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	var in domain.UpdateInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	d, err := h.svc.Update(r.Context(), principal(r).UserID, rbac.ScopeFrom(r.Context()), id, in)
	respond(w, r, http.StatusOK, d, err)
}

func (h *Handler) resendActivation(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	sent, err := h.svc.ResendActivation(r.Context(), principal(r).UserID, rbac.ScopeFrom(r.Context()), id)
	respond(w, r, http.StatusOK, map[string]any{"activation_email_sent": sent}, err)
}

func (h *Handler) listEmployments(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	v, err := h.svc.Employments(r.Context(), rbac.ScopeFrom(r.Context()), id)
	respond(w, r, http.StatusOK, v, err)
}

func (h *Handler) changeEmployment(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	var in domain.EmploymentInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	v, err := h.svc.ChangeEmployment(r.Context(), principal(r).UserID, rbac.ScopeFrom(r.Context()), id, in)
	respond(w, r, http.StatusCreated, v, err)
}

func (h *Handler) changeStatus(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	var in domain.StatusInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	d, err := h.svc.ChangeStatus(r.Context(), actorOf(r), rbac.ScopeFrom(r.Context()), id, in)
	respond(w, r, http.StatusOK, d, err)
}

func (h *Handler) getBankTax(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	v, err := h.svc.GetBankTax(r.Context(), principal(r).UserID, rbac.ScopeFrom(r.Context()), id)
	respond(w, r, http.StatusOK, v, err)
}

func (h *Handler) putBankTax(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	var in domain.BankTaxInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	v, err := h.svc.PutBankTax(r.Context(), principal(r).UserID, rbac.ScopeFrom(r.Context()), id, in)
	respond(w, r, http.StatusOK, v, err)
}

// ---------- Documents ----------

func (h *Handler) listDocuments(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	v, err := h.svc.ListDocuments(r.Context(), rbac.ScopeFrom(r.Context()), id)
	respond(w, r, http.StatusOK, v, err)
}

func (h *Handler) uploadDocument(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, domain.MaxDocumentBytes+(512<<10))
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		httpx.Fail(w, r, httpx.Validation(httpx.Detail{Field: "file", Issue: "Form upload tidak valid atau melebihi 5 MB"}))
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	file, hdr, err := r.FormFile("file")
	if err != nil {
		httpx.Fail(w, r, httpx.Validation(httpx.Detail{Field: "file", Issue: "File wajib diunggah"}))
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, domain.MaxDocumentBytes+1))
	if err != nil {
		httpx.Fail(w, r, httpx.Validation(httpx.Detail{Field: "file", Issue: "Gagal membaca file"}))
		return
	}
	doc, err := h.svc.UploadDocument(r.Context(), principal(r).UserID, rbac.ScopeFrom(r.Context()), id, service.UploadInput{
		Type: r.FormValue("document_type"), ExpiresAt: r.FormValue("expires_at"), FileName: hdr.Filename, Data: data,
	})
	respond(w, r, http.StatusCreated, doc, err)
}

func (h *Handler) downloadDocument(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	docID, err := httpx.PathUUID(r, "docId")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	u, err := h.svc.DownloadURL(r.Context(), principal(r).UserID, rbac.ScopeFrom(r.Context()), id, docID)
	respond(w, r, http.StatusOK, map[string]any{"url": u, "expires_in_seconds": 180}, err)
}

func (h *Handler) deleteDocument(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	docID, err := httpx.PathUUID(r, "docId")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	err = h.svc.DeleteDocument(r.Context(), principal(r).UserID, rbac.ScopeFrom(r.Context()), id, docID)
	respond(w, r, http.StatusOK, map[string]any{"deleted": true}, err)
}

// ---------- Import / Export ----------

func (h *Handler) importTemplate(w http.ResponseWriter, r *http.Request) {
	data, err := h.svc.ImportTemplate()
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	writeFile(w, "template-import-karyawan.xlsx", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", data)
}

func (h *Handler) importFile(w http.ResponseWriter, r *http.Request) {
	if rbac.ScopeFrom(r.Context()).Type != rbac.ScopeAll {
		httpx.Fail(w, r, httpx.ErrForbidden)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 10<<20)
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		httpx.Fail(w, r, httpx.Validation(httpx.Detail{Field: "file", Issue: "Form upload tidak valid atau melebihi 10 MB"}))
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		httpx.Fail(w, r, httpx.Validation(httpx.Detail{Field: "file", Issue: "File Excel wajib diunggah"}))
		return
	}
	defer file.Close()
	// Default aman: pratinjau saja kecuali dry_run=false dikirim eksplisit.
	dry := !strings.EqualFold(r.URL.Query().Get("dry_run"), "false")
	res, err := h.svc.Import(r.Context(), actorOf(r), file, dry)
	respond(w, r, http.StatusOK, res, err)
}

func (h *Handler) export(w http.ResponseWriter, r *http.Request) {
	f, err := parseFilter(r.URL.Query())
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	file, err := h.svc.Export(r.Context(), principal(r).UserID, rbac.ScopeFrom(r.Context()), f, r.URL.Query().Get("format"))
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	writeFile(w, file.FileName, file.ContentType, file.Data)
}

func writeFile(w http.ResponseWriter, name, contentType string, data []byte) {
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

// ---------- Kepatuhan UU PDP (Hak Akses & Penghapusan/Anonimisasi) ----------

func (h *Handler) rateLimitAuth(next http.Handler) http.Handler {
	if h.heavyLimit != nil {
		return httpx.RateLimitByIP(h.heavyLimit)(next)
	}
	return next
}

func pdpActorOf(r *http.Request) service.PDPExportActor {
	p := principal(r)
	return service.PDPExportActor{
		UserID:            p.UserID,
		CanManageEmployee: p.ScopeFor("employee.document.manage") == rbac.ScopeAll,
		CanReadPayrollAll: p.ScopeFor("payroll.read") == rbac.ScopeAll,
	}
}

func (h *Handler) exportPDPMe(w http.ResponseWriter, r *http.Request) {
	pkg, err := h.svc.ExportPDPMe(r.Context(), pdpActorOf(r))
	h.writePDPExport(w, r, pkg, err)
}

func (h *Handler) exportPDP(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	pkg, err := h.svc.ExportPDP(r.Context(), pdpActorOf(r), id)
	h.writePDPExport(w, r, pkg, err)
}

func (h *Handler) writePDPExport(w http.ResponseWriter, r *http.Request, pkg *domain.PDPExport, err error) {
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if strings.EqualFold(r.URL.Query().Get("download"), "true") {
		raw, merr := json.MarshalIndent(pkg, "", "  ")
		if merr != nil {
			httpx.Fail(w, r, merr)
			return
		}
		code := strings.ToLower(strings.TrimSpace(pkg.Profile.EmployeeCode))
		if code == "" {
			code = "karyawan"
		}
		writeFile(w, "ranah-data-pribadi-"+code+".json", "application/json; charset=utf-8", raw)
		return
	}
	httpx.JSON(w, r, http.StatusOK, pkg)
}

func (h *Handler) anonymizePII(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	var in domain.AnonymizeInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	uid := principal(r).UserID
	res, err := h.svc.AnonymizePII(r.Context(), &uid, id, in)
	respond(w, r, http.StatusOK, res, err)
}
