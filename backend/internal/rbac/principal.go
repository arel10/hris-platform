package rbac

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"hris/internal/audit"
	"hris/internal/httpx"
	"hris/internal/security"
)

const (
	CookieAccess  = "hris_access"
	CookieRefresh = "hris_refresh"
	CookiePending = "hris_pending"
)

type Principal struct {
	UserID      uuid.UUID
	Email       string
	FullName    string
	RoleID      uuid.UUID
	RoleCode    string
	RoleName    string
	Requires2FA bool
	TOTPEnabled bool
	Stage       security.Stage
	Perms       map[string]Scope
}

// ScopeFor mengembalikan scope efektif; permission yang tidak dimiliki bernilai NONE.
func (p *Principal) ScopeFor(code string) Scope {
	if s, ok := p.Perms[code]; ok {
		return s
	}
	return ScopeNone
}

func (p *Principal) Can(code string) bool { return p.ScopeFor(code) != ScopeNone }

type ctxKey int

const (
	principalKey ctxKey = iota + 1
	scopeKey
)

func PrincipalFrom(ctx context.Context) *Principal {
	p, _ := ctx.Value(principalKey).(*Principal)
	return p
}
func ScopeFrom(ctx context.Context) ResolvedScope {
	s, _ := ctx.Value(scopeKey).(ResolvedScope)
	return s
}

// Loader memuat principal lengkap (role + seluruh permission) dalam 1 round-trip SQL.
// Dibaca segar tiap request agar perubahan matriks oleh Super Admin langsung berlaku.
type Loader struct{ pool *pgxpool.Pool }

func NewLoader(pool *pgxpool.Pool) *Loader { return &Loader{pool: pool} }

var ErrUserInactive = errors.New("user tidak aktif")

func (l *Loader) Load(ctx context.Context, userID uuid.UUID, stage security.Stage) (*Principal, error) {
	p := &Principal{UserID: userID, Stage: stage, Perms: map[string]Scope{}}
	var (
		status    string
		permsJSON []byte
	)
	err := l.pool.QueryRow(ctx, `
		SELECT u.email, u.full_name, u.status, u.totp_enabled,
		       r.id, r.code, r.name, r.requires_2fa,
		       CASE
		           WHEN r.code = 'SUPER_ADMIN' THEN (
		               SELECT COALESCE(jsonb_object_agg(pm.code, 'ALL'), '{}'::jsonb)
		               FROM permissions pm
		           )
		           ELSE (
		               SELECT COALESCE(jsonb_object_agg(pm.code, rp.access_scope), '{}'::jsonb)
		               FROM role_permissions rp
		               JOIN permissions pm ON pm.id = rp.permission_id
		               WHERE rp.role_id = r.id AND rp.access_scope <> 'NONE'
		           )
		       END
		FROM users u
		JOIN roles r ON r.id = u.role_id
		WHERE u.id = $1`, userID).
		Scan(&p.Email, &p.FullName, &status, &p.TOTPEnabled, &p.RoleID, &p.RoleCode, &p.RoleName, &p.Requires2FA, &permsJSON)
	if err != nil {
		return nil, err
	}
	if status != "ACTIVE" {
		return nil, ErrUserInactive
	}
	if len(permsJSON) > 0 {
		if err := json.Unmarshal(permsJSON, &p.Perms); err != nil {
			return nil, err
		}
	}
	return p, nil
}

// ---------- Middleware ----------

type Middleware struct {
	jwt      *security.JWTManager
	loader   *Loader
	resolver *ScopeResolver
	audit    *audit.Logger
	pool     *pgxpool.Pool
}

func NewMiddleware(pool *pgxpool.Pool, jwt *security.JWTManager, loader *Loader, resolver *ScopeResolver, a *audit.Logger) *Middleware {
	return &Middleware{pool: pool, jwt: jwt, loader: loader, resolver: resolver, audit: a}
}

func tokenFrom(r *http.Request, cookie string) string {
	if c, err := r.Cookie(cookie); err == nil {
		return c.Value
	}
	if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
		return strings.TrimPrefix(h, "Bearer ")
	}
	return ""
}

// Authenticate memvalidasi JWT dari cookie/header dan memastikan stage token + kebijakan 2FA terkini terpenuhi.
// Stage pending_2fa memakai cookie terpisah (hris_pending) atau header X-Temp-Token.
func (m *Middleware) Authenticate(allowed ...security.Stage) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var raw string
			if len(allowed) == 1 && allowed[0] == security.StagePending2FA {
				raw = tokenFrom(r, CookiePending)
				if raw == "" {
					raw = r.Header.Get("X-Temp-Token")
				}
			} else {
				raw = tokenFrom(r, CookieAccess)
			}
			if raw == "" {
				httpx.Fail(w, r, httpx.ErrUnauthorized)
				return
			}
			claims, err := m.jwt.Parse(raw)
			if err != nil {
				httpx.Fail(w, r, httpx.ErrUnauthorized)
				return
			}
			if !slices.Contains(allowed, claims.Stage) {
				httpx.Fail(w, r, httpx.NewError(http.StatusUnauthorized, "TWO_FACTOR_REQUIRED",
					"Verifikasi 2FA belum diselesaikan."))
				return
			}
			uid, err := claims.UserID()
			if err != nil {
				httpx.Fail(w, r, httpx.ErrUnauthorized)
				return
			}
			p, err := m.loader.Load(r.Context(), uid, claims.Stage)
			if err != nil {
				httpx.Fail(w, r, httpx.ErrUnauthorized)
				return
			}
			// Penegakan 2FA real-time: bila role user baru saja mewajibkan 2FA (atau 2FA baru direset),
			// token StageFull lama tidak boleh lagi menembus endpoint yang butuh sesi penuh.
			if claims.Stage == security.StageFull && p.Requires2FA && !p.TOTPEnabled {
				if !slices.Contains(allowed, security.StageSetup2FA) {
					httpx.Fail(w, r, httpx.NewError(http.StatusUnauthorized, "TWO_FACTOR_REQUIRED",
						"Verifikasi 2FA belum diselesaikan."))
					return
				}
				p.Stage = security.StageSetup2FA
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), principalKey, p)))
		})
	}
}

// Require memastikan principal memiliki permission (scope != NONE), meresolusi scope ke context,
// dan mencatat penolakan ke audit log.
func (m *Middleware) Require(permission string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p := PrincipalFrom(r.Context())
			if p == nil || !p.Can(permission) {
				if p != nil {
					_ = m.audit.Log(r.Context(), m.pool, audit.Entry{
						ActorUserID: &p.UserID, Action: "ACCESS_DENIED", EntityType: "PERMISSION",
						NewValues: map[string]any{"permission": permission, "method": r.Method, "path": r.URL.Path},
					})
				}
				httpx.Fail(w, r, httpx.ErrForbidden)
				return
			}
			rs, err := m.resolver.Resolve(r.Context(), p, permission)
			if err != nil {
				httpx.Fail(w, r, err)
				return
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), scopeKey, rs)))
		})
	}
}
