package handler

import (
	"net/http"

	"github.com/google/uuid"

	"hris/internal/admin/domain"
	"hris/internal/httpx"
	"hris/internal/rbac"
)

func (h *Handler) listUsers(w http.ResponseWriter, r *http.Request) {
	page := httpx.ParsePaging(r)
	res, err := h.svc.ListUsers(r.Context(), page)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSONMeta(w, r, http.StatusOK, res.Items, page.Meta(res.Total))
}

func (h *Handler) createUser(w http.ResponseWriter, r *http.Request) {
	var in domain.CreateUserInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	actor := rbac.PrincipalFrom(r.Context())
	res, err := h.svc.CreateUser(r.Context(), actor.UserID, actor.RoleCode, in)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusCreated, res)
}

func (h *Handler) resendActivation(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	actor := rbac.PrincipalFrom(r.Context())
	sent, err := h.svc.ResendActivation(r.Context(), actor.UserID, id)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, map[string]any{"activation_email_sent": sent})
}

func (h *Handler) reset2FA(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	actor := rbac.PrincipalFrom(r.Context())
	var in struct {
		Reason string `json:"reason"`
	}
	if err := httpx.DecodeJSON(r, &in); err != nil {
		if id == actor.UserID {
			httpx.Fail(w, r, h.svc.Reset2FA(r.Context(), actor.UserID, actor.RoleCode, id, ""))
			return
		}
		httpx.Fail(w, r, httpx.Validation(httpx.Detail{Field: "reason", Issue: "Alasan/bukti verifikasi identitas wajib diisi (5-500 karakter)"}))
		return
	}
	if err := h.svc.Reset2FA(r.Context(), actor.UserID, actor.RoleCode, id, in.Reason); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, map[string]any{"reset": true})
}

func (h *Handler) setUserStatus(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	var in struct {
		Status string `json:"status"`
	}
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.Fail(w, r, httpx.Validation(httpx.Detail{Field: "status", Issue: "Harus ACTIVE atau DISABLED"}))
		return
	}
	actor := rbac.PrincipalFrom(r.Context())
	if err := h.svc.SetUserStatus(r.Context(), actor.UserID, actor.RoleCode, id, in.Status); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, map[string]any{"status": in.Status})
}

func (h *Handler) setUserRole(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	var in struct {
		RoleID uuid.UUID `json:"role_id"`
	}
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.Fail(w, r, httpx.Validation(httpx.Detail{Field: "role_id", Issue: "Role wajib dipilih"}))
		return
	}
	actor := rbac.PrincipalFrom(r.Context())
	if err := h.svc.SetUserRole(r.Context(), actor.UserID, actor.RoleCode, id, in.RoleID); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, map[string]any{"role_id": in.RoleID})
}
