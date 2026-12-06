package rbac

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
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
	UserID       uuid.UUID
	Email        string
	FullName     string
	RoleID       uuid.UUID
	RoleCode     string
	RoleName     string
	Requires2FA  bool
	TOTPEnabled  bool
	TokenVersion int
	EmployeeID   *uuid.UUID
	DepartmentID *uuid.UUID
	Stage        security.Stage
	Perms        map[string]Scope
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

type cachedRolePerms struct {
	updatedAt time.Time
	perms     map[string]Scope
}

// Loader memuat principal (role + employee/department aktif) dalam 1 round-trip SQL,
// dan meng-cache peta permission per (role_id, role.updated_at) sehingga perubahan matriks
// oleh Super Admin langsung berlaku real-time tanpa agregasi JSONB berulang di tiap request.
type Loader struct {
	pool  *pgxpool.Pool
	mu    sync.RWMutex
	cache map[uuid.UUID]cachedRolePerms
}

func NewLoader(pool *pgxpool.Pool) *Loader {
	return &Loader{pool: pool, cache: map[uuid.UUID]cachedRolePerms{}}
}

var ErrUserInactive = errors.New("user tidak aktif")

func (l *Loader) Load(ctx context.Context, userID uuid.UUID, stage security.Stage) (*Principal, error) {
	p := &Principal{UserID: userID, Stage: stage, Perms: map[string]Scope{}}
	var (
		status        string
		roleUpdatedAt time.Time
	)
	err := l.pool.QueryRow(ctx, `
		SELECT u.email, u.full_name, u.status, u.totp_enabled, u.token_version,
		       r.id, r.code, r.name, r.requires_2fa, r.updated_at,
		       e.id, ee.department_id
		FROM users u
		JOIN roles r ON r.id = u.role_id
		LEFT JOIN employees e ON e.user_id = u.id
		LEFT JOIN employee_employments ee ON ee.employee_id = e.id AND ee.is_current
		WHERE u.id = $1`, userID).
		Scan(
			&p.Email, &p.FullName, &status, &p.TOTPEnabled, &p.TokenVersion,
			&p.RoleID, &p.RoleCode, &p.RoleName, &p.Requires2FA, &roleUpdatedAt,
			&p.EmployeeID, &p.DepartmentID,
		)
	if err != nil {
		return nil, err
	}
	if status != "ACTIVE" {
		return nil, ErrUserInactive
	}
	perms, err := l.rolePerms(ctx, p.RoleID, p.RoleCode, roleUpdatedAt)
	if err != nil {
		return nil, err
	}
	p.Perms = perms
	return p, nil
}

func (l *Loader) rolePerms(ctx context.Context, roleID uuid.UUID, roleCode string, updatedAt time.Time) (map[string]Scope, error) {
	l.mu.RLock()
	if entry, ok := l.cache[roleID]; ok && entry.updatedAt.Equal(updatedAt) {
		out := make(map[string]Scope, len(entry.perms))
		maps.Copy(out, entry.perms)
		l.mu.RUnlock()
		return out, nil
	}
	l.mu.RUnlock()

	var (
		rows pgx.Rows
		err  error
	)
	if roleCode == "SUPER_ADMIN" {
		rows, err = l.pool.Query(ctx, `SELECT code, 'ALL'::text FROM permissions`)
	} else {
		rows, err = l.pool.Query(ctx, `
			SELECT pm.code, rp.access_scope
			FROM role_permissions rp
			JOIN permissions pm ON pm.id = rp.permission_id
			WHERE rp.role_id = $1 AND rp.access_scope <> 'NONE'`, roleID)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	loaded := map[string]Scope{}
	for rows.Next() {
		var code string
		var sc Scope
		if err := rows.Scan(&code, &sc); err != nil {
			return nil, err
		}
		loaded[code] = sc
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	l.mu.Lock()
	l.cache[roleID] = cachedRolePerms{updatedAt: updatedAt, perms: loaded}
	l.mu.Unlock()

	out := make(map[string]Scope, len(loaded))
	maps.Copy(out, loaded)
	return out, nil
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

// Authenticate memvalidasi JWT dari cookie/header dan memastikan stage token, token_version, serta kebijakan 2FA terkini terpenuhi.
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
				if claims.Stage == security.StagePending2FA || claims.Stage == security.StageSetup2FA {
					httpx.Fail(w, r, httpx.NewError(http.StatusUnauthorized, "TWO_FACTOR_REQUIRED",
						"Verifikasi 2FA belum diselesaikan."))
				} else {
					httpx.Fail(w, r, httpx.ErrUnauthorized)
				}
				return
			}
			uid, err := claims.UserID()
			if err != nil {
				httpx.Fail(w, r, httpx.ErrUnauthorized)
				return
			}
			p, err := m.loader.Load(r.Context(), uid, claims.Stage)
			if err != nil {
				if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, ErrUserInactive) {
					httpx.Fail(w, r, httpx.ErrUnauthorized)
					return
				}
				// Gangguan database/infrastruktur tidak boleh disamarkan menjadi 401 (yang akan me-logout user).
				httpx.Fail(w, r, err)
				return
			}
			// Penegakan revokasi sesi real-time (logout / ubah password / ubah role / reset 2FA).
			if claims.TokenVersion > 0 && claims.TokenVersion != p.TokenVersion {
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
	return m.require(permission, false)
}

// RequireAll memastikan principal memiliki permission dengan scope eksplisit ALL (fail-closed untuk aksi administratif).
func (m *Middleware) RequireAll(permission string) func(http.Handler) http.Handler {
	return m.require(permission, true)
}

// LogAccessDenied mencatat penolakan akses dari handler dengan pengecekan izin kustom/multi-permission.
func (m *Middleware) LogAccessDenied(ctx context.Context, p *Principal, permission, method, path string) {
	if p == nil || m == nil || m.audit == nil {
		return
	}
	if err := m.audit.Log(ctx, m.pool, audit.Entry{
		ActorUserID: &p.UserID, Action: "ACCESS_DENIED", EntityType: "PERMISSION",
		NewValues: map[string]any{"permission": permission, "method": method, "path": path},
	}); err != nil {
		slog.Error("gagal mencatat audit ACCESS_DENIED", "err", err, "user_id", p.UserID, "permission", permission)
	}
}

func (m *Middleware) require(permission string, mustBeAll bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p := PrincipalFrom(r.Context())
			allowed := p != nil && p.Can(permission)
			if allowed && mustBeAll && p.ScopeFor(permission) != ScopeAll {
				allowed = false
			}
			if !allowed {
				if p != nil {
					if err := m.audit.Log(r.Context(), m.pool, audit.Entry{
						ActorUserID: &p.UserID, Action: "ACCESS_DENIED", EntityType: "PERMISSION",
						NewValues: map[string]any{"permission": permission, "method": r.Method, "path": r.URL.Path},
					}); err != nil {
						slog.Error("gagal mencatat audit ACCESS_DENIED", "err", err, "user_id", p.UserID, "permission", permission)
					}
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
