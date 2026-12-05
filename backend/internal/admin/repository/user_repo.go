package repository

import (
	"context"

	"github.com/google/uuid"

	"hris/internal/admin/domain"
	"hris/internal/httpx"
)

func (r *Postgres) ListUsers(ctx context.Context, page httpx.PageRequest) (domain.PageResult[domain.User], error) {
	var total int
	if err := r.q.QueryRow(ctx, `SELECT COUNT(*) FROM users`).Scan(&total); err != nil {
		return domain.PageResult[domain.User]{}, err
	}

	rows, err := r.q.Query(ctx, `
		SELECT u.id, u.email, u.full_name, r.id, r.code, r.name,
		       u.status, u.totp_enabled, u.last_login_at, u.created_at
		FROM users u
		JOIN roles r ON r.id = u.role_id
		ORDER BY u.created_at DESC, u.id DESC
		LIMIT $1 OFFSET $2`, page.PerPage, page.Offset())
	if err != nil {
		return domain.PageResult[domain.User]{}, err
	}
	defer rows.Close()

	items := []domain.User{}
	for rows.Next() {
		var u domain.User
		if err := rows.Scan(
			&u.ID, &u.Email, &u.FullName, &u.RoleID, &u.RoleCode, &u.RoleName,
			&u.Status, &u.TOTPEnabled, &u.LastLoginAt, &u.CreatedAt,
		); err != nil {
			return domain.PageResult[domain.User]{}, err
		}
		items = append(items, u)
	}
	if err := rows.Err(); err != nil {
		return domain.PageResult[domain.User]{}, err
	}
	return domain.PageResult[domain.User]{Items: items, Total: total}, nil
}

func (r *Postgres) GetUserBasic(ctx context.Context, id uuid.UUID) (*domain.UserBasic, error) {
	u := &domain.UserBasic{}
	err := r.q.QueryRow(ctx, `SELECT email, full_name, status FROM users WHERE id=$1`, id).
		Scan(&u.Email, &u.FullName, &u.Status)
	if err != nil {
		return nil, mapPGError(err)
	}
	return u, nil
}

func (r *Postgres) GetUserStatusForUpdate(ctx context.Context, id uuid.UUID) (string, string, error) {
	var status, roleCode string
	err := r.q.QueryRow(ctx, `
		SELECT u.status, r.code
		FROM users u
		JOIN roles r ON r.id = u.role_id
		WHERE u.id=$1 FOR UPDATE OF u`, id).Scan(&status, &roleCode)
	return status, roleCode, mapPGError(err)
}

func (r *Postgres) GetUserRoleForUpdate(ctx context.Context, id uuid.UUID) (uuid.UUID, string, error) {
	var roleID uuid.UUID
	var roleCode string
	err := r.q.QueryRow(ctx, `
		SELECT u.role_id, r.code
		FROM users u
		JOIN roles r ON r.id = u.role_id
		WHERE u.id=$1 FOR UPDATE OF u`, id).Scan(&roleID, &roleCode)
	return roleID, roleCode, mapPGError(err)
}

func (r *Postgres) CountActiveSuperAdmins(ctx context.Context) (int, error) {
	// Kunci baris Super Admin aktif agar dua permintaan paralel tidak menonaktifkan Super Admin terakhir.
	rows, err := r.q.Query(ctx, `
		SELECT u.id
		FROM users u
		JOIN roles r ON r.id = u.role_id
		WHERE r.code = $1 AND u.status = 'ACTIVE'
		FOR UPDATE OF u`, domain.RoleCodeSuperAdmin)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	count := 0
	for rows.Next() {
		count++
	}
	return count, rows.Err()
}

func (r *Postgres) CreateUser(ctx context.Context, id uuid.UUID, in domain.CreateUserInput) error {
	_, err := r.q.Exec(ctx,
		`INSERT INTO users (id, role_id, email, full_name, status) VALUES ($1,$2,$3,$4,$5)`,
		id, in.RoleID, in.Email, in.FullName, domain.UserStatusPending)
	return mapPGError(err)
}

func (r *Postgres) ResetUser2FA(ctx context.Context, id uuid.UUID) error {
	tag, err := r.q.Exec(ctx, `
		UPDATE users
		SET totp_enabled=false, totp_secret_enc=NULL, recovery_codes_hash=NULL,
		    totp_last_step=0, token_version=token_version+1, updated_at=NOW()
		WHERE id=$1`, id)
	if err != nil {
		return mapPGError(err)
	}
	if tag.RowsAffected() != 1 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *Postgres) UpdateUserStatus(ctx context.Context, id uuid.UUID, status string) error {
	_, err := r.q.Exec(ctx, `
		UPDATE users
		SET status=$2,
		    disabled_reason = CASE WHEN $2 = 'DISABLED' THEN 'ADMIN' ELSE '' END,
		    token_version = CASE WHEN $2 = 'DISABLED' THEN token_version + 1 ELSE token_version END,
		    failed_login_attempts=0, locked_until=NULL, updated_at=NOW()
		WHERE id=$1`, id, status)
	return mapPGError(err)
}

func (r *Postgres) UpdateUserRole(ctx context.Context, id uuid.UUID, roleID uuid.UUID) error {
	_, err := r.q.Exec(ctx, `
		UPDATE users SET role_id=$2, token_version=token_version+1, updated_at=NOW() WHERE id=$1`, id, roleID)
	return mapPGError(err)
}

func (r *Postgres) RevokeUserTokens(ctx context.Context, userID uuid.UUID) error {
	_, err := r.q.Exec(ctx, `UPDATE refresh_tokens SET revoked_at=NOW() WHERE user_id=$1 AND revoked_at IS NULL`, userID)
	return mapPGError(err)
}
