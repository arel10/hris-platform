package handler

import (
	"net/http"
	"time"

	"hris/internal/auth/domain"
	"hris/internal/rbac"
	"hris/internal/security"
)

func (h *Handler) makeCookie(name, value, path string, ttl time.Duration) *http.Cookie {
	c := &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     path,
		Domain:   h.cookieDomain,
		HttpOnly: true,
		Secure:   h.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	}
	if ttl > 0 {
		c.MaxAge = int(ttl.Seconds())
	} else {
		c.MaxAge = -1
	}
	return c
}

func (h *Handler) clearCookies(w http.ResponseWriter) {
	http.SetCookie(w, h.makeCookie(rbac.CookieAccess, "", "/", 0))
	http.SetCookie(w, h.makeCookie(rbac.CookieRefresh, "", "/", 0))
	http.SetCookie(w, h.makeCookie(rbac.CookiePending, "", "/api/v1/auth", 0))
}

func (h *Handler) applyTokens(w http.ResponseWriter, t *domain.SessionTokens) {
	if t == nil {
		return
	}
	if t.ClearAll {
		h.clearCookies(w)
		return
	}
	if t.PendingToken != "" {
		http.SetCookie(w, h.makeCookie(rbac.CookiePending, t.PendingToken, "/api/v1/auth", security.PendingTTL))
		return
	}
	if t.AccessToken != "" && t.RefreshToken != "" {
		http.SetCookie(w, h.makeCookie(rbac.CookieAccess, t.AccessToken, "/", security.AccessTTL))
		http.SetCookie(w, h.makeCookie(rbac.CookieRefresh, t.RefreshToken, "/", domain.RefreshTTL))
		http.SetCookie(w, h.makeCookie(rbac.CookiePending, "", "/api/v1/auth", 0))
	}
}
