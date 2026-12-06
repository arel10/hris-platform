package handler

import (
	"context"
	"net/http"
	"strings"

	"hris/internal/auth/domain"
	"hris/internal/auth/service"
	"hris/internal/httpx"
	"hris/internal/rbac"
	"hris/internal/security"
)

// Handler menerjemahkan request HTTP menjadi pemanggilan Service auth dan mengelola cookie HttpOnly.
type Handler struct {
	svc           *service.Service
	mw            *rbac.Middleware
	loginIPLimit  *httpx.RateLimiter
	emailLimit    *httpx.RateLimiter
	refreshLimit  *httpx.RateLimiter
	passwordLimit *httpx.RateLimiter
	cookieDomain  string
	cookieSecure  bool
	inboxProbe    func(ctx context.Context, p *rbac.Principal) (bool, int)
}

// SetInboxProbe memasang callback ringan (dari modul leave/approval) untuk mengisi has_approval_inbox & pending_approvals_count pada GET /auth/me.
func (h *Handler) SetInboxProbe(fn func(ctx context.Context, p *rbac.Principal) (bool, int)) {
	h.inboxProbe = fn
}

func New(svc *service.Service, mw *rbac.Middleware, loginIP, email, refreshLim, passwordLim *httpx.RateLimiter, cookieDomain string, cookieSecure bool) *Handler {
	return &Handler{
		svc:           svc,
		mw:            mw,
		loginIPLimit:  loginIP,
		emailLimit:    email,
		refreshLimit:  refreshLim,
		passwordLimit: passwordLim,
		cookieDomain:  cookieDomain,
		cookieSecure:  cookieSecure,
	}
}

// Close menghentikan seluruh ticker goroutine rate limiter agar tidak bocor saat shutdown/test.
func (h *Handler) Close() {
	for _, rl := range []*httpx.RateLimiter{h.loginIPLimit, h.emailLimit, h.refreshLimit, h.passwordLimit} {
		if rl != nil {
			rl.Stop()
		}
	}
}

// Register memasang rute /auth/* pada mux (prefix /api/v1 sudah ditangani pemanggil).
func (h *Handler) Register(mux *http.ServeMux) {
	ipLimited := httpx.RateLimitByIP(h.loginIPLimit)
	refreshLimited := httpx.RateLimitByIP(h.refreshLimit)
	pwLimited := httpx.RateLimitByIP(h.passwordLimit)
	full := h.mw.Authenticate(security.StageFull)
	setupOrFull := h.mw.Authenticate(security.StageSetup2FA, security.StageFull)
	pending := h.mw.Authenticate(security.StagePending2FA)

	mux.Handle("POST /auth/login", ipLimited(http.HandlerFunc(h.login)))
	mux.Handle("POST /auth/2fa/verify", ipLimited(pending(http.HandlerFunc(h.verify2FA))))
	mux.Handle("POST /auth/2fa/setup", ipLimited(setupOrFull(http.HandlerFunc(h.setup2FA))))
	mux.Handle("POST /auth/2fa/confirm", ipLimited(setupOrFull(http.HandlerFunc(h.confirm2FA))))
	mux.Handle("POST /auth/activate", ipLimited(http.HandlerFunc(h.activate)))
	mux.Handle("POST /auth/refresh", refreshLimited(http.HandlerFunc(h.refresh)))
	mux.Handle("POST /auth/logout", http.HandlerFunc(h.logout))
	mux.Handle("GET /auth/me", setupOrFull(http.HandlerFunc(h.me)))
	mux.Handle("PATCH /auth/me/password", pwLimited(full(http.HandlerFunc(h.changePassword))))
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	if in.Email == "" || in.Password == "" || len(in.Email) > 254 || len(in.Password) > security.MaxPasswordBytes {
		httpx.Fail(w, r, httpx.Validation(httpx.Detail{Field: "email", Issue: "Email atau password tidak valid"}))
		return
	}
	// Gabungkan IP + hash email agar serangan dari IP asing tidak memblokir user sah secara global.
	rateKey := httpx.InfoFrom(r.Context()).IP + "|" + security.HashToken(in.Email)
	if !h.emailLimit.Allow(rateKey) {
		w.Header().Set("Retry-After", "900")
		httpx.Fail(w, r, httpx.ErrTooMany)
		return
	}
	res, tokens, err := h.svc.Login(r.Context(), in.Email, in.Password)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	h.applyTokens(w, tokens)
	httpx.JSON(w, r, http.StatusOK, res)
}

func (h *Handler) verify2FA(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Code string `json:"code"`
	}
	if err := httpx.DecodeJSON(r, &in); err != nil || strings.TrimSpace(in.Code) == "" {
		httpx.Fail(w, r, httpx.Validation(httpx.Detail{Field: "code", Issue: "Kode wajib diisi"}))
		return
	}
	p := rbac.PrincipalFrom(r.Context())
	res, tokens, err := h.svc.Verify2FA(r.Context(), p.UserID, in.Code)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	h.applyTokens(w, tokens)
	httpx.JSON(w, r, http.StatusOK, res)
}

func (h *Handler) setup2FA(w http.ResponseWriter, r *http.Request) {
	res, err := h.svc.Setup2FA(r.Context(), rbac.PrincipalFrom(r.Context()))
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, res)
}

func (h *Handler) confirm2FA(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Code string `json:"code"`
	}
	if err := httpx.DecodeJSON(r, &in); err != nil || strings.TrimSpace(in.Code) == "" {
		httpx.Fail(w, r, httpx.Validation(httpx.Detail{Field: "code", Issue: "Kode wajib diisi"}))
		return
	}
	codes, tokens, err := h.svc.Confirm2FA(r.Context(), rbac.PrincipalFrom(r.Context()), in.Code)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	h.applyTokens(w, tokens)
	httpx.JSON(w, r, http.StatusOK, map[string]any{"recovery_codes": codes})
}

func (h *Handler) activate(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token         string `json:"token"`
		NewPassword   string `json:"new_password"`
		AcceptPrivacy bool   `json:"accept_privacy"`
	}
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	if in.Token == "" {
		httpx.Fail(w, r, httpx.Validation(httpx.Detail{Field: "token", Issue: "Token wajib diisi"}))
		return
	}
	res, tokens, err := h.svc.Activate(r.Context(), in.Token, in.NewPassword, in.AcceptPrivacy)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	h.applyTokens(w, tokens)
	httpx.JSON(w, r, http.StatusOK, res)
}

func (h *Handler) refresh(w http.ResponseWriter, r *http.Request) {
	raw := ""
	if c, err := r.Cookie(rbac.CookieRefresh); err == nil {
		raw = c.Value
	}
	me, tokens, err := h.svc.Refresh(r.Context(), raw)
	if err != nil {
		if tokens != nil && tokens.ClearAll {
			h.applyTokens(w, tokens)
		}
		httpx.Fail(w, r, err)
		return
	}
	h.applyTokens(w, tokens)
	httpx.JSON(w, r, http.StatusOK, me)
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	raw := ""
	if c, err := r.Cookie(rbac.CookieRefresh); err == nil {
		raw = c.Value
	}
	tokens := h.svc.Logout(r.Context(), raw)
	h.applyTokens(w, tokens)
	httpx.JSON(w, r, http.StatusOK, map[string]any{"logged_out": true})
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	p := rbac.PrincipalFrom(r.Context())
	me := domain.MeFromPrincipal(p)
	if p != nil && p.Stage == security.StageFull && h.inboxProbe != nil {
		me.HasApprovalInbox, me.PendingApprovalsCount = h.inboxProbe(r.Context(), p)
	}
	httpx.JSON(w, r, http.StatusOK, me)
}

func (h *Handler) changePassword(w http.ResponseWriter, r *http.Request) {
	var in struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	tokens, err := h.svc.ChangePassword(r.Context(), rbac.PrincipalFrom(r.Context()), in.CurrentPassword, in.NewPassword)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	h.applyTokens(w, tokens)
	httpx.JSON(w, r, http.StatusOK, map[string]any{"changed": true})
}
