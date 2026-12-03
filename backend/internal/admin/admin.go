package admin

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"hris/internal/audit"
	"hris/internal/auth"
	"hris/internal/httpx"
	"hris/internal/rbac"
)

type Handler struct {
	pool  *pgxpool.Pool
	audit *audit.Logger
	auth  *auth.Service
	mw    *rbac.Middleware
}

func NewHandler(pool *pgxpool.Pool, a *audit.Logger, authSvc *auth.Service, mw *rbac.Middleware) *Handler {
	return &Handler{pool: pool, audit: a, auth: authSvc, mw: mw}
}

func (h *Handler) Register(mux *http.ServeMux) {
	authn := h.mw.Authenticate("full")
	manage := func(f http.HandlerFunc) http.Handler {
		return authn(h.mw.Require("system.manage")(f))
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

	mux.Handle("GET /system/audit-logs", authn(h.mw.Require("audit.read")(http.HandlerFunc(h.listAuditLogs))))
}

func (h *Handler) log(ctx context.Context, q audit.Execer, actor uuid.UUID, action, entity string, id *uuid.UUID, sev audit.Severity, oldV, newV any) error {
	return h.audit.Log(ctx, q, audit.Entry{ActorUserID: &actor, Action: action, EntityType: entity, EntityID: id,
		Severity: sev, OldValues: oldV, NewValues: newV})
}

func pathID(r *http.Request) (uuid.UUID, error) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		return uuid.Nil, httpx.ErrNotFound
	}
	return id, nil
}

// ---------- Permissions ----------

func (h *Handler) listPermissions(w http.ResponseWriter, r *http.Request) {
	rows, err := h.pool.Query(r.Context(), `SELECT code, module, description FROM permissions ORDER BY module, code`)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	defer rows.Close()
	type perm struct {
		Code        string `json:"code"`
		Module      string `json:"module"`
		Description string `json:"description"`
	}
	out := []perm{}
	for rows.Next() {
		var p perm
		if err := rows.Scan(&p.Code, &p.Module, &p.Description); err != nil {
			httpx.Fail(w, r, err)
			return
		}
		out = append(out, p)
	}
	httpx.JSONMeta(w, r, http.StatusOK, out, map[string]any{
		"scopes": []string{"ALL", "DEPARTMENT", "DIRECT_REPORTS", "SELF", "LIMITED", "NONE"}})
}

// ---------- Roles ----------

type grant struct {
	Code  string     `json:"code"`
	Scope rbac.Scope `json:"scope"`
}

type roleDTO struct {
	ID          uuid.UUID `json:"id"`
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	Requires2FA bool      `json:"requires_2fa"`
	IsSystem    bool      `json:"is_system"`
	UserCount   int       `json:"user_count"`
	Permissions []grant   `json:"permissions"`
}

type roleQuerier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func (h *Handler) loadRoles(ctx context.Context, q roleQuerier, id *uuid.UUID) ([]roleDTO, error) {
	rows, err := q.Query(ctx, `SELECT r.id, r.code, r.name, r.requires_2fa, r.is_system,
			(SELECT COUNT(*) FROM users u WHERE u.role_id = r.id)
		FROM roles r WHERE ($1::uuid IS NULL OR r.id = $1) ORDER BY r.is_system DESC, r.created_at`, id)
	if err != nil {
		return nil, err
	}
	roles := []roleDTO{}
	idx := map[uuid.UUID]int{}
	for rows.Next() {
		var d roleDTO
		if err := rows.Scan(&d.ID, &d.Code, &d.Name, &d.Requires2FA, &d.IsSystem, &d.UserCount); err != nil {
			rows.Close()
			return nil, err
		}
		d.Permissions = []grant{}
		idx[d.ID] = len(roles)
		roles = append(roles, d)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	prow, err := q.Query(ctx, `SELECT rp.role_id, p.code, rp.access_scope FROM role_permissions rp
		JOIN permissions p ON p.id = rp.permission_id WHERE rp.access_scope <> 'NONE' ORDER BY p.code`)
	if err != nil {
		return nil, err
	}
	for prow.Next() {
		var rid uuid.UUID
		var g grant
		if err := prow.Scan(&rid, &g.Code, &g.Scope); err != nil {
			prow.Close()
			return nil, err
		}
		if i, ok := idx[rid]; ok {
			roles[i].Permissions = append(roles[i].Permissions, g)
		}
	}
	prow.Close()
	if err := prow.Err(); err != nil {
		return nil, err
	}
	// Super Admin: seluruh permission scope ALL (dinamis)
	for i := range roles {
		if roles[i].Code == "SUPER_ADMIN" {
			all, err := q.Query(ctx, `SELECT code FROM permissions ORDER BY code`)
			if err != nil {
				return nil, err
			}
			roles[i].Permissions = []grant{}
			for all.Next() {
				var c string
				_ = all.Scan(&c)
				roles[i].Permissions = append(roles[i].Permissions, grant{Code: c, Scope: rbac.ScopeAll})
			}
			all.Close()
		}
	}
	return roles, nil
}

func (h *Handler) listRoles(w http.ResponseWriter, r *http.Request) {
	roles, err := h.loadRoles(r.Context(), h.pool, nil)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, roles)
}

func (h *Handler) getRole(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	roles, err := h.loadRoles(r.Context(), h.pool, &id)
	if err != nil || len(roles) == 0 {
		if err == nil {
			err = httpx.ErrNotFound
		}
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, roles[0])
}

var roleCodeRe = regexp.MustCompile(`^[A-Z][A-Z0-9_]{1,49}$`)

type roleInput struct {
	Code        string  `json:"code"`
	Name        string  `json:"name"`
	Requires2FA bool    `json:"requires_2fa"`
	Permissions []grant `json:"permissions"`
}

func (in *roleInput) validate(requireCode bool) error {
	var d []httpx.Detail
	in.Name = strings.TrimSpace(in.Name)
	if len(in.Name) < 2 || len(in.Name) > 100 {
		d = append(d, httpx.Detail{Field: "name", Issue: "Nama role 2-100 karakter"})
	}
	if requireCode {
		in.Code = strings.ToUpper(strings.TrimSpace(in.Code))
		if !roleCodeRe.MatchString(in.Code) {
			d = append(d, httpx.Detail{Field: "code", Issue: "Kode role: huruf kapital, angka, underscore (2-50 karakter)"})
		}
	}
	seen := map[string]bool{}
	for _, g := range in.Permissions {
		if !g.Scope.Valid() {
			d = append(d, httpx.Detail{Field: "permissions." + g.Code, Issue: "Scope tidak valid"})
		}
		if seen[g.Code] {
			d = append(d, httpx.Detail{Field: "permissions." + g.Code, Issue: "Permission duplikat"})
		}
		seen[g.Code] = true
	}
	if len(d) > 0 {
		return httpx.Validation(d...)
	}
	return nil
}

func snapshot(gs []grant) map[string]any {
	m := map[string]any{}
	for _, g := range gs {
		if g.Scope != rbac.ScopeNone {
			m[g.Code] = string(g.Scope)
		}
	}
	return m
}

// replacePermissions mengganti seluruh matriks role di dalam transaksi berjalan.
func replacePermissions(ctx context.Context, tx pgx.Tx, roleID uuid.UUID, gs []grant) error {
	if _, err := tx.Exec(ctx, `DELETE FROM role_permissions WHERE role_id=$1`, roleID); err != nil {
		return err
	}
	for _, g := range gs {
		if g.Scope == rbac.ScopeNone {
			continue
		}
		tag, err := tx.Exec(ctx, `INSERT INTO role_permissions (role_id, permission_id, access_scope)
			SELECT $1, id, $2 FROM permissions WHERE code=$3`, roleID, string(g.Scope), g.Code)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return httpx.Validation(httpx.Detail{Field: "permissions." + g.Code, Issue: "Permission tidak dikenal"})
		}
	}
	return nil
}

func (h *Handler) createRole(w http.ResponseWriter, r *http.Request) {
	var in roleInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	if err := in.validate(true); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	actor := rbac.PrincipalFrom(r.Context())
	id, _ := uuid.NewV7()
	err := pgx.BeginFunc(r.Context(), h.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(r.Context(), `INSERT INTO roles (id, code, name, requires_2fa, is_system) VALUES ($1,$2,$3,$4,false)`,
			id, in.Code, in.Name, in.Requires2FA); err != nil {
			return err
		}
		if err := replacePermissions(r.Context(), tx, id, in.Permissions); err != nil {
			return err
		}
		return h.log(r.Context(), tx, actor.UserID, "ROLE_CREATED", "ROLE", &id, audit.SeverityHigh, nil,
			map[string]any{"code": in.Code, "name": in.Name, "requires_2fa": in.Requires2FA, "permissions": snapshot(in.Permissions)})
	})
	if isUniqueViolation(err) {
		err = httpx.NewError(http.StatusConflict, "ROLE_EXISTS", "Kode role sudah digunakan.")
	}
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	roles, err := h.loadRoles(r.Context(), h.pool, &id)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusCreated, roles[0])
}

func (h *Handler) updateRole(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	var in roleInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	if err := in.validate(false); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	actor := rbac.PrincipalFrom(r.Context())
	err = pgx.BeginFunc(r.Context(), h.pool, func(tx pgx.Tx) error {
		before, err := h.loadRoles(r.Context(), tx, &id)
		if err != nil {
			return err
		}
		if len(before) == 0 {
			return httpx.ErrNotFound
		}
		old := before[0]
		if old.Code == "SUPER_ADMIN" {
			return httpx.NewError(http.StatusForbidden, "ROLE_IMMUTABLE", "Role Super Admin tidak dapat diubah.")
		}
		if _, err := tx.Exec(r.Context(), `UPDATE roles SET name=$2, requires_2fa=$3, updated_at=NOW() WHERE id=$1`,
			id, in.Name, in.Requires2FA); err != nil {
			return err
		}
		if err := replacePermissions(r.Context(), tx, id, in.Permissions); err != nil {
			return err
		}
		return h.log(r.Context(), tx, actor.UserID, "ROLE_UPDATED", "ROLE", &id, audit.SeverityHigh,
			map[string]any{"name": old.Name, "requires_2fa": old.Requires2FA, "permissions": snapshot(old.Permissions)},
			map[string]any{"name": in.Name, "requires_2fa": in.Requires2FA, "permissions": snapshot(in.Permissions)})
	})
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	roles, err := h.loadRoles(r.Context(), h.pool, &id)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, roles[0])
}

func (h *Handler) deleteRole(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	actor := rbac.PrincipalFrom(r.Context())
	err = pgx.BeginFunc(r.Context(), h.pool, func(tx pgx.Tx) error {
		before, err := h.loadRoles(r.Context(), tx, &id)
		if err != nil {
			return err
		}
		if len(before) == 0 {
			return httpx.ErrNotFound
		}
		old := before[0]
		if old.IsSystem {
			return httpx.NewError(http.StatusForbidden, "ROLE_IMMUTABLE", "Role bawaan sistem tidak dapat dihapus.")
		}
		if old.UserCount > 0 {
			return httpx.NewError(http.StatusConflict, "ROLE_IN_USE", "Role masih dipakai oleh pengguna.")
		}
		if _, err := tx.Exec(r.Context(), `DELETE FROM roles WHERE id=$1`, id); err != nil {
			return err
		}
		return h.log(r.Context(), tx, actor.UserID, "ROLE_DELETED", "ROLE", &id, audit.SeverityHigh,
			map[string]any{"code": old.Code, "name": old.Name, "permissions": snapshot(old.Permissions)}, nil)
	})
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, map[string]any{"deleted": true})
}

// ---------- Users ----------

type userDTO struct {
	ID          uuid.UUID  `json:"id"`
	Email       string     `json:"email"`
	FullName    string     `json:"full_name"`
	RoleID      uuid.UUID  `json:"role_id"`
	RoleCode    string     `json:"role_code"`
	RoleName    string     `json:"role_name"`
	Status      string     `json:"status"`
	TOTPEnabled bool       `json:"totp_enabled"`
	LastLoginAt *time.Time `json:"last_login_at"`
	CreatedAt   time.Time  `json:"created_at"`
}

func (h *Handler) listUsers(w http.ResponseWriter, r *http.Request) {
	page, per := paging(r)
	var total int
	if err := h.pool.QueryRow(r.Context(), `SELECT COUNT(*) FROM users`).Scan(&total); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	rows, err := h.pool.Query(r.Context(), `SELECT u.id, u.email, u.full_name, r.id, r.code, r.name, u.status, u.totp_enabled, u.last_login_at, u.created_at
		FROM users u JOIN roles r ON r.id=u.role_id ORDER BY u.created_at DESC LIMIT $1 OFFSET $2`, per, (page-1)*per)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	defer rows.Close()
	out := []userDTO{}
	for rows.Next() {
		var u userDTO
		if err := rows.Scan(&u.ID, &u.Email, &u.FullName, &u.RoleID, &u.RoleCode, &u.RoleName, &u.Status, &u.TOTPEnabled, &u.LastLoginAt, &u.CreatedAt); err != nil {
			httpx.Fail(w, r, err)
			return
		}
		out = append(out, u)
	}
	httpx.JSONMeta(w, r, http.StatusOK, out, pageMeta(page, per, total))
}

var emailRe = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)

func (h *Handler) createUser(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email    string    `json:"email"`
		FullName string    `json:"full_name"`
		RoleID   uuid.UUID `json:"role_id"`
	}
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	in.FullName = strings.TrimSpace(in.FullName)
	var d []httpx.Detail
	if !emailRe.MatchString(in.Email) || len(in.Email) > 255 {
		d = append(d, httpx.Detail{Field: "email", Issue: "Format email tidak valid"})
	}
	if in.FullName == "" || len(in.FullName) > 150 {
		d = append(d, httpx.Detail{Field: "full_name", Issue: "Nama wajib diisi (maks 150 karakter)"})
	}
	if in.RoleID == uuid.Nil {
		d = append(d, httpx.Detail{Field: "role_id", Issue: "Role wajib dipilih"})
	}
	if len(d) > 0 {
		httpx.Fail(w, r, httpx.Validation(d...))
		return
	}
	actor := rbac.PrincipalFrom(r.Context())
	id, _ := uuid.NewV7()
	err := pgx.BeginFunc(r.Context(), h.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(r.Context(), `INSERT INTO users (id, role_id, email, full_name, status) VALUES ($1,$2,$3,$4,'PENDING_ACTIVATION')`,
			id, in.RoleID, in.Email, in.FullName); err != nil {
			return err
		}
		return h.log(r.Context(), tx, actor.UserID, "USER_CREATED", "USER", &id, audit.SeverityInfo, nil,
			map[string]any{"email": in.Email, "role_id": in.RoleID})
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505":
			err = httpx.NewError(http.StatusConflict, "EMAIL_EXISTS", "Email sudah terdaftar.")
		case "23503":
			err = httpx.Validation(httpx.Detail{Field: "role_id", Issue: "Role tidak ditemukan"})
		}
	}
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	sent := h.sendActivation(r.Context(), id, in.Email, in.FullName)
	httpx.JSON(w, r, http.StatusCreated, map[string]any{"id": id, "email": in.Email, "status": "PENDING_ACTIVATION", "activation_email_sent": sent})
}

func (h *Handler) sendActivation(ctx context.Context, userID uuid.UUID, email, name string) bool {
	link, err := h.auth.NewActivationLink(ctx, userID)
	if err == nil {
		err = h.auth.SendActivationEmail(email, name, link)
	}
	if err != nil {
		slog.Error("gagal mengirim email aktivasi", "user_id", userID, "err", err)
		return false
	}
	return true
}

func (h *Handler) resendActivation(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	var email, name, status string
	if err := h.pool.QueryRow(r.Context(), `SELECT email, full_name, status FROM users WHERE id=$1`, id).Scan(&email, &name, &status); err != nil {
		httpx.Fail(w, r, httpx.ErrNotFound)
		return
	}
	if status != "PENDING_ACTIVATION" {
		httpx.Fail(w, r, httpx.NewError(http.StatusConflict, "ALREADY_ACTIVATED", "Akun sudah diaktifkan."))
		return
	}
	actor := rbac.PrincipalFrom(r.Context())
	_ = h.log(r.Context(), h.pool, actor.UserID, "ACTIVATION_RESENT", "USER", &id, audit.SeverityInfo, nil, nil)
	httpx.JSON(w, r, http.StatusOK, map[string]any{"activation_email_sent": h.sendActivation(r.Context(), id, email, name)})
}

func (h *Handler) reset2FA(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	actor := rbac.PrincipalFrom(r.Context())
	if id == actor.UserID {
		httpx.Fail(w, r, httpx.NewError(http.StatusForbidden, "SELF_RESET_FORBIDDEN", "Reset 2FA harus dilakukan oleh Super Admin lain."))
		return
	}
	var in struct {
		Reason string `json:"reason"`
	}
	if err := httpx.DecodeJSON(r, &in); err != nil || len(strings.TrimSpace(in.Reason)) < 5 {
		httpx.Fail(w, r, httpx.Validation(httpx.Detail{Field: "reason", Issue: "Alasan/bukti verifikasi identitas wajib diisi (min 5 karakter)"}))
		return
	}
	err = pgx.BeginFunc(r.Context(), h.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(r.Context(), `UPDATE users SET totp_enabled=false, totp_secret_enc=NULL, recovery_codes_hash=NULL,
			totp_last_step=0, updated_at=NOW() WHERE id=$1`, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return httpx.ErrNotFound
		}
		if _, err := tx.Exec(r.Context(), `UPDATE refresh_tokens SET revoked_at=NOW() WHERE user_id=$1 AND revoked_at IS NULL`, id); err != nil {
			return err
		}
		return h.log(r.Context(), tx, actor.UserID, "2FA_RESET", "USER", &id, audit.SeverityHigh, nil,
			map[string]any{"reason": strings.TrimSpace(in.Reason)})
	})
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, map[string]any{"reset": true})
}

func (h *Handler) setUserStatus(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	var in struct {
		Status string `json:"status"`
	}
	if err := httpx.DecodeJSON(r, &in); err != nil || (in.Status != "ACTIVE" && in.Status != "DISABLED") {
		httpx.Fail(w, r, httpx.Validation(httpx.Detail{Field: "status", Issue: "Harus ACTIVE atau DISABLED"}))
		return
	}
	actor := rbac.PrincipalFrom(r.Context())
	if id == actor.UserID {
		httpx.Fail(w, r, httpx.NewError(http.StatusForbidden, "SELF_MODIFY_FORBIDDEN", "Anda tidak dapat mengubah status akun sendiri."))
		return
	}
	err = pgx.BeginFunc(r.Context(), h.pool, func(tx pgx.Tx) error {
		var old string
		if err := tx.QueryRow(r.Context(), `SELECT status FROM users WHERE id=$1 FOR UPDATE`, id).Scan(&old); err != nil {
			return httpx.ErrNotFound
		}
		if old == "PENDING_ACTIVATION" {
			return httpx.NewError(http.StatusConflict, "NOT_ACTIVATED", "Akun belum diaktifkan.")
		}
		if _, err := tx.Exec(r.Context(), `UPDATE users SET status=$2, failed_login_attempts=0, locked_until=NULL, updated_at=NOW() WHERE id=$1`, id, in.Status); err != nil {
			return err
		}
		if in.Status == "DISABLED" {
			if _, err := tx.Exec(r.Context(), `UPDATE refresh_tokens SET revoked_at=NOW() WHERE user_id=$1 AND revoked_at IS NULL`, id); err != nil {
				return err
			}
		}
		return h.log(r.Context(), tx, actor.UserID, "USER_STATUS_CHANGED", "USER", &id, audit.SeverityHigh,
			map[string]any{"status": old}, map[string]any{"status": in.Status})
	})
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, map[string]any{"status": in.Status})
}

func (h *Handler) setUserRole(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	var in struct {
		RoleID uuid.UUID `json:"role_id"`
	}
	if err := httpx.DecodeJSON(r, &in); err != nil || in.RoleID == uuid.Nil {
		httpx.Fail(w, r, httpx.Validation(httpx.Detail{Field: "role_id", Issue: "Role wajib dipilih"}))
		return
	}
	actor := rbac.PrincipalFrom(r.Context())
	if id == actor.UserID {
		httpx.Fail(w, r, httpx.NewError(http.StatusForbidden, "SELF_MODIFY_FORBIDDEN", "Anda tidak dapat mengubah role sendiri."))
		return
	}
	err = pgx.BeginFunc(r.Context(), h.pool, func(tx pgx.Tx) error {
		var oldRole uuid.UUID
		if err := tx.QueryRow(r.Context(), `SELECT role_id FROM users WHERE id=$1 FOR UPDATE`, id).Scan(&oldRole); err != nil {
			return httpx.ErrNotFound
		}
		if _, err := tx.Exec(r.Context(), `UPDATE users SET role_id=$2, updated_at=NOW() WHERE id=$1`, id, in.RoleID); err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23503" {
				return httpx.Validation(httpx.Detail{Field: "role_id", Issue: "Role tidak ditemukan"})
			}
			return err
		}
		// sesi lama dipaksa refresh agar stage 2FA mengikuti role baru
		if _, err := tx.Exec(r.Context(), `UPDATE refresh_tokens SET revoked_at=NOW() WHERE user_id=$1 AND revoked_at IS NULL`, id); err != nil {
			return err
		}
		return h.log(r.Context(), tx, actor.UserID, "USER_ROLE_CHANGED", "USER", &id, audit.SeverityHigh,
			map[string]any{"role_id": oldRole}, map[string]any{"role_id": in.RoleID})
	})
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, map[string]any{"role_id": in.RoleID})
}

// ---------- Audit logs ----------

type auditDTO struct {
	ID         uuid.UUID  `json:"id"`
	ActorID    *uuid.UUID `json:"actor_user_id"`
	ActorEmail *string    `json:"actor_email"`
	Action     string     `json:"action"`
	EntityType string     `json:"entity_type"`
	EntityID   *uuid.UUID `json:"entity_id"`
	Severity   string     `json:"severity"`
	OldValues  any        `json:"old_values"`
	NewValues  any        `json:"new_values"`
	IP         *string    `json:"ip_address"`
	UserAgent  *string    `json:"user_agent"`
	CreatedAt  time.Time  `json:"created_at"`
}

func (h *Handler) listAuditLogs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var conds []string
	var args []any
	add := func(cond string, v any) {
		args = append(args, v)
		conds = append(conds, strings.ReplaceAll(cond, "?", "$"+strconv.Itoa(len(args))))
	}
	if v := q.Get("actor_user_id"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			httpx.Fail(w, r, httpx.Validation(httpx.Detail{Field: "actor_user_id", Issue: "UUID tidak valid"}))
			return
		}
		add("a.actor_user_id = ?", id)
	}
	if v := q.Get("entity_id"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			httpx.Fail(w, r, httpx.Validation(httpx.Detail{Field: "entity_id", Issue: "UUID tidak valid"}))
			return
		}
		add("a.entity_id = ?", id)
	}
	if v := q.Get("action"); v != "" {
		add("a.action = ?", strings.ToUpper(v))
	}
	if v := q.Get("entity_type"); v != "" {
		add("a.entity_type = ?", strings.ToUpper(v))
	}
	if v := q.Get("severity"); v != "" {
		add("a.severity = ?", strings.ToUpper(v))
	}
	for _, f := range []struct{ param, cond string }{{"from", "a.created_at >= ?"}, {"to", "a.created_at < ?"}} {
		if v := q.Get(f.param); v != "" {
			t, err := time.Parse(time.RFC3339, v)
			if err != nil {
				if d, err2 := time.Parse("2006-01-02", v); err2 == nil {
					t = d
					if f.param == "to" {
						t = t.AddDate(0, 0, 1)
					}
				} else {
					httpx.Fail(w, r, httpx.Validation(httpx.Detail{Field: f.param, Issue: "Gunakan format ISO-8601 atau YYYY-MM-DD"}))
					return
				}
			}
			add(f.cond, t)
		}
	}
	// scope LIMITED: hanya log domain bisnis, bukan log keamanan/administrasi akses.
	if rbac.ScopeFrom(r.Context()).Type == rbac.ScopeLimited {
		conds = append(conds, "a.entity_type NOT IN ('USER','ROLE','AUTH','PERMISSION')")
	}
	where := ""
	if len(conds) > 0 {
		where = " WHERE " + strings.Join(conds, " AND ")
	}
	page, per := paging(r)
	var total int
	if err := h.pool.QueryRow(r.Context(), `SELECT COUNT(*) FROM audit_logs a`+where, args...).Scan(&total); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	args = append(args, per, (page-1)*per)
	rows, err := h.pool.Query(r.Context(), `SELECT a.id, a.actor_user_id, u.email, a.action, a.entity_type, a.entity_id, a.severity,
			a.old_values, a.new_values, host(a.ip_address), a.user_agent, a.created_at
		FROM audit_logs a LEFT JOIN users u ON u.id = a.actor_user_id`+where+
		` ORDER BY a.created_at DESC, a.id DESC LIMIT $`+strconv.Itoa(len(args)-1)+` OFFSET $`+strconv.Itoa(len(args)), args...)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	defer rows.Close()
	out := []auditDTO{}
	for rows.Next() {
		var d auditDTO
		if err := rows.Scan(&d.ID, &d.ActorID, &d.ActorEmail, &d.Action, &d.EntityType, &d.EntityID, &d.Severity,
			&d.OldValues, &d.NewValues, &d.IP, &d.UserAgent, &d.CreatedAt); err != nil {
			httpx.Fail(w, r, err)
			return
		}
		out = append(out, d)
	}
	httpx.JSONMeta(w, r, http.StatusOK, out, pageMeta(page, per, total))
}

// ---------- helpers ----------

func paging(r *http.Request) (page, per int) {
	page, _ = strconv.Atoi(r.URL.Query().Get("page"))
	per, _ = strconv.Atoi(r.URL.Query().Get("per_page"))
	if page < 1 {
		page = 1
	}
	if per < 1 {
		per = 20
	}
	if per > 100 {
		per = 100
	}
	return
}

func pageMeta(page, per, total int) map[string]any {
	pages := (total + per - 1) / per
	return map[string]any{"page": page, "per_page": per, "total_items": total, "total_pages": pages}
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
