package rbac

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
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

// Loader memuat principal lengkap (role + permission) dari database. Permission selalu dibaca segar sehingga
// perubahan matriks oleh Super Admin berlaku segera pada request berikutnya.
type Loader struct{ pool *pgxpool.Pool }

func NewLoader(pool *pgxpool.Pool) *Loader { return &Loader{pool: pool} }

var ErrUserInactive = errors.New("user tidak aktif")

func (l *Loader) Load(ctx context.Context, userID uuid.UUID, stage security.Stage) (*Principal, error) {
	p := &Principal{UserID: userID, Stage: stage}
	var status string
	var lockedUntil *time.Time
	err := l.pool.QueryRow(ctx, `SELECT u.email, u.full_name, u.status, u.locked_until, u.totp_enabled,
			r.id, r.code, r.name, r.requires_2fa
		FROM users u JOIN roles r ON r.id = u.role_id WHERE u.id = $1`, userID).
		Scan(&p.Email, &p.FullName, &status, &lockedUntil, &p.TOTPEnabled, &p.RoleID, &p.RoleCode, &p.RoleName, &p.Requires2FA)
	if err != nil {
		return nil, err
	}
	if status != "ACTIVE" {
		return nil, ErrUserInactive
	}
	p.Perms = map[string]Scope{}
	var q string
	if p.RoleCode == "SUPER_ADMIN" {
		// Super Admin selalu memiliki seluruh permission dengan scope ALL (termasuk permission baru di masa depan).
		q = `SELECT code, 'ALL' FROM permissions`
		rows, err := l.pool.Query(ctx, q)
		if err != nil {
			return nil, err
		}
		return p, collect(rows, p)
	}
	rows, err := l.pool.Query(ctx, `SELECT pm.code, rp.access_scope FROM role_permissions rp
		JOIN permissions pm ON pm.id = rp.permission_id WHERE rp.role_id = $1 AND rp.access_scope <> 'NONE'`, p.RoleID)
	if err != nil {
		return nil, err
	}
	return p, collect(rows, p)
}

func collect(rows pgx.Rows, p *Principal) error {
	defer rows.Close()
	for rows.Next() {
		var code, scope string
		if err := rows.Scan(&code, &scope); err != nil {
			return err
		}
		p.Perms[code] = Scope(scope)
	}
	return rows.Err()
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

// Authenticate memvalidasi JWT dari cookie dan hanya meloloskan stage yang diizinkan.
// Stage pending_2fa memakai cookie terpisah (hris_pending) dan hanya valid untuk rute verifikasi.
func (m *Middleware) Authenticate(allowed ...security.Stage) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var raw string
			if len(allowed) == 1 && allowed[0] == security.StagePending2FA {
				raw = tokenFrom(r, CookiePending)
				if raw == "" {
					// temp_token juga boleh dikirim di body (klien non-browser) — ditangani handler.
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
			ok := false
			for _, s := range allowed {
				if claims.Stage == s {
					ok = true
				}
			}
			if !ok {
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
