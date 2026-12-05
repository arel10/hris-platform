package repository

import (
	"context"

	"github.com/google/uuid"

	"hris/internal/admin/domain"
	"hris/internal/rbac"
)

func (r *Postgres) ListPermissions(ctx context.Context) ([]domain.Permission, error) {
	rows, err := r.q.Query(ctx, `SELECT code, module, description FROM permissions ORDER BY module, code`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []domain.Permission{}
	for rows.Next() {
		var p domain.Permission
		if err := rows.Scan(&p.Code, &p.Module, &p.Description); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (r *Postgres) ListRoles(ctx context.Context) ([]domain.Role, error) {
	return r.loadRoles(ctx, nil)
}

func (r *Postgres) GetRole(ctx context.Context, id uuid.UUID) (*domain.Role, error) {
	roles, err := r.loadRoles(ctx, &id)
	if err != nil {
		return nil, err
	}
	if len(roles) == 0 {
		return nil, domain.ErrNotFound
	}
	return &roles[0], nil
}

func (r *Postgres) GetRoleCode(ctx context.Context, id uuid.UUID) (string, error) {
	var code string
	err := r.q.QueryRow(ctx, `SELECT code FROM roles WHERE id=$1`, id).Scan(&code)
	return code, mapPGError(err)
}

func (r *Postgres) LockRoleForUpdate(ctx context.Context, id uuid.UUID) error {
	var dummy uuid.UUID
	return mapPGError(r.q.QueryRow(ctx, `SELECT id FROM roles WHERE id=$1 FOR UPDATE`, id).Scan(&dummy))
}

func (r *Postgres) loadRoles(ctx context.Context, id *uuid.UUID) ([]domain.Role, error) {
	rows, err := r.q.Query(ctx, `
		SELECT r.id, r.code, r.name, r.requires_2fa, r.is_system, COALESCE(uc.cnt, 0)
		FROM roles r
		LEFT JOIN (
			SELECT role_id, COUNT(*) AS cnt FROM users GROUP BY role_id
		) uc ON uc.role_id = r.id
		WHERE ($1::uuid IS NULL OR r.id = $1)
		ORDER BY r.is_system DESC, r.created_at`, id)
	if err != nil {
		return nil, err
	}

	roles := []domain.Role{}
	idx := map[uuid.UUID]int{}
	for rows.Next() {
		var d domain.Role
		if err := rows.Scan(&d.ID, &d.Code, &d.Name, &d.Requires2FA, &d.IsSystem, &d.UserCount); err != nil {
			rows.Close()
			return nil, err
		}
		d.Permissions = []domain.Grant{}
		idx[d.ID] = len(roles)
		roles = append(roles, d)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(roles) == 0 {
		return roles, nil
	}

	prow, err := r.q.Query(ctx, `
		SELECT rp.role_id, p.code, rp.access_scope
		FROM role_permissions rp
		JOIN permissions p ON p.id = rp.permission_id
		WHERE ($1::uuid IS NULL OR rp.role_id = $1)
		  AND rp.access_scope <> 'NONE'
		ORDER BY p.code`, id)
	if err != nil {
		return nil, err
	}
	for prow.Next() {
		var rid uuid.UUID
		var g domain.Grant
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

	// Super Admin selalu memiliki seluruh permission dengan scope ALL secara dinamis.
	for i := range roles {
		if roles[i].Code != domain.RoleCodeSuperAdmin {
			continue
		}
		all, err := r.q.Query(ctx, `SELECT code FROM permissions ORDER BY code`)
		if err != nil {
			return nil, err
		}
		roles[i].Permissions = []domain.Grant{}
		for all.Next() {
			var code string
			if err := all.Scan(&code); err != nil {
				all.Close()
				return nil, err
			}
			roles[i].Permissions = append(roles[i].Permissions, domain.Grant{Code: code, Scope: rbac.ScopeAll})
		}
		all.Close()
		if err := all.Err(); err != nil {
			return nil, err
		}
	}
	return roles, nil
}

func (r *Postgres) CreateRole(ctx context.Context, id uuid.UUID, in domain.RoleInput) error {
	_, err := r.q.Exec(ctx,
		`INSERT INTO roles (id, code, name, requires_2fa, is_system) VALUES ($1,$2,$3,$4,false)`,
		id, in.Code, in.Name, in.Requires2FA)
	return mapPGError(err)
}

func (r *Postgres) UpdateRole(ctx context.Context, id uuid.UUID, name string, requires2FA bool) error {
	_, err := r.q.Exec(ctx,
		`UPDATE roles SET name=$2, requires_2fa=$3, updated_at=NOW() WHERE id=$1`,
		id, name, requires2FA)
	return mapPGError(err)
}

func (r *Postgres) DeleteRole(ctx context.Context, id uuid.UUID) error {
	_, err := r.q.Exec(ctx, `DELETE FROM roles WHERE id=$1`, id)
	return mapPGError(err)
}

func (r *Postgres) ReplaceRolePermissions(ctx context.Context, roleID uuid.UUID, grants []domain.Grant) error {
	if _, err := r.q.Exec(ctx, `DELETE FROM role_permissions WHERE role_id=$1`, roleID); err != nil {
		return err
	}
	codes := make([]string, 0, len(grants))
	scopes := make([]string, 0, len(grants))
	for _, g := range grants {
		if g.Scope == rbac.ScopeNone {
			continue
		}
		codes = append(codes, g.Code)
		scopes = append(scopes, string(g.Scope))
	}
	if len(codes) == 0 {
		return nil
	}

	// Bulk insert sekali round-trip + verifikasi semua kode permission terdaftar.
	rows, err := r.q.Query(ctx, `
		WITH input AS (
			SELECT code, scope FROM UNNEST($2::text[], $3::text[]) AS t(code, scope)
		),
		inserted AS (
			INSERT INTO role_permissions (role_id, permission_id, access_scope)
			SELECT $1, p.id, i.scope
			FROM input i
			JOIN permissions p ON p.code = i.code
			RETURNING permission_id
		)
		SELECT i.code
		FROM input i
		LEFT JOIN permissions p ON p.code = i.code
		WHERE p.id IS NULL
		LIMIT 1`, roleID, codes, scopes)
	if err != nil {
		return mapPGError(err)
	}
	defer rows.Close()
	if rows.Next() {
		var unknown string
		if err := rows.Scan(&unknown); err != nil {
			return err
		}
		return &domain.UnknownPermissionError{Code: unknown}
	}
	return rows.Err()
}
