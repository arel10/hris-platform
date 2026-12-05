package repository

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"hris/internal/auth/domain"
)

const userSelect = `
	SELECT u.id, u.email, u.password_hash, u.status, u.locked_until,
	       u.totp_enabled, u.totp_secret_enc, u.totp_last_step, u.recovery_codes_hash,
	       r.requires_2fa, u.token_version
	FROM users u
	JOIN roles r ON r.id = u.role_id `

func scanUser(row pgx.Row) (*domain.User, error) {
	u := &domain.User{}
	err := row.Scan(
		&u.ID, &u.Email, &u.PasswordHash, &u.Status, &u.LockedUntil,
		&u.TOTPEnabled, &u.TOTPSecret, &u.TOTPLastStep, &u.Recovery,
		&u.Requires2FA, &u.TokenVersion,
	)
	if err != nil {
		return nil, mapPGError(err)
	}
	return u, nil
}

func (r *Postgres) FindUserByEmail(ctx context.Context, email string) (*domain.User, error) {
	return scanUser(r.q.QueryRow(ctx, userSelect+`WHERE u.email = $1`, email))
}

func (r *Postgres) FindUserByID(ctx context.Context, id uuid.UUID) (*domain.User, error) {
	return scanUser(r.q.QueryRow(ctx, userSelect+`WHERE u.id = $1`, id))
}

func (r *Postgres) FindUserByIDForUpdate(ctx context.Context, id uuid.UUID) (*domain.User, error) {
	return scanUser(r.q.QueryRow(ctx, userSelect+`WHERE u.id = $1 FOR UPDATE OF u`, id))
}

func (r *Postgres) UnlockUser(ctx context.Context, id uuid.UUID) (bool, error) {
	// Guard status='LOCKED' AND locked_until <= NOW() mencegah kebangkitan akun yang baru di-DISABLED admin.
	tag, err := r.q.Exec(ctx, `
		UPDATE users SET status='ACTIVE', failed_login_attempts=0, locked_until=NULL, updated_at=NOW()
		WHERE id=$1 AND status='LOCKED' AND (locked_until IS NULL OR locked_until <= NOW())`, id)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

func (r *Postgres) MarkLoginSuccess(ctx context.Context, id uuid.UUID) error {
	_, err := r.q.Exec(ctx,
		`UPDATE users SET failed_login_attempts=0, last_login_at=NOW(), updated_at=NOW() WHERE id=$1`, id)
	return err
}

func (r *Postgres) IncrementFailedAttempts(ctx context.Context, id uuid.UUID) (int, error) {
	var attempts int
	err := r.q.QueryRow(ctx, `
		UPDATE users SET failed_login_attempts = failed_login_attempts + 1, updated_at = NOW()
		WHERE id = $1 AND status = 'ACTIVE' RETURNING failed_login_attempts`, id).Scan(&attempts)
	return attempts, mapPGError(err)
}

func (r *Postgres) LockUserUntil(ctx context.Context, id uuid.UUID, until time.Time) error {
	_, err := r.q.Exec(ctx,
		`UPDATE users SET status='LOCKED', locked_until=$2, updated_at=NOW() WHERE id=$1 AND status='ACTIVE'`, id, until)
	return err
}

func (r *Postgres) BumpTokenVersion(ctx context.Context, id uuid.UUID) (int, error) {
	var ver int
	err := r.q.QueryRow(ctx,
		`UPDATE users SET token_version = token_version + 1, updated_at=NOW() WHERE id=$1 RETURNING token_version`, id).Scan(&ver)
	return ver, mapPGError(err)
}

func (r *Postgres) UpdateTOTPSecret(ctx context.Context, id uuid.UUID, secretEnc []byte) (bool, error) {
	tag, err := r.q.Exec(ctx,
		`UPDATE users SET totp_secret_enc=$2, updated_at=NOW() WHERE id=$1 AND totp_enabled=false`, id, secretEnc)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

func (r *Postgres) EnableTOTP(ctx context.Context, id uuid.UUID, lastStep int64, recoveryHashJSON []byte) (bool, error) {
	tag, err := r.q.Exec(ctx, `
		UPDATE users SET totp_enabled=true, totp_last_step=$2, recovery_codes_hash=$3, updated_at=NOW()
		WHERE id=$1 AND totp_enabled=false`,
		id, lastStep, recoveryHashJSON)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

func (r *Postgres) UpdateTOTPLastStep(ctx context.Context, id uuid.UUID, step int64) (bool, error) {
	// Atomic CAS mencegah replay kode TOTP yang sama pada request paralel.
	tag, err := r.q.Exec(ctx,
		`UPDATE users SET totp_last_step=$2, updated_at=NOW() WHERE id=$1 AND totp_last_step < $2`, id, step)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

func (r *Postgres) SwapRecoveryCodes(ctx context.Context, id uuid.UUID, oldRaw, newRaw []byte) (bool, error) {
	// Kondisi WHERE memastikan kode recovery yang sama tidak bisa dipakai dua kali secara paralel.
	tag, err := r.q.Exec(ctx,
		`UPDATE users SET recovery_codes_hash=$2, updated_at=NOW() WHERE id=$1 AND recovery_codes_hash=$3`,
		id, newRaw, oldRaw)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

func (r *Postgres) HasValidActivationToken(ctx context.Context, tokenHash string) (bool, error) {
	var ok bool
	err := r.q.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM users
			WHERE activation_token_hash=$1 AND status='PENDING_ACTIVATION' AND activation_expires_at > NOW()
		)`, tokenHash).Scan(&ok)
	return ok, err
}

func (r *Postgres) ActivateUserByToken(ctx context.Context, tokenHash, passwordHash string) (uuid.UUID, bool, int, error) {
	var userID uuid.UUID
	var requires2FA bool
	var tokenVersion int
	// One-time use: token langsung dihapus pada UPDATE yang sama.
	err := r.q.QueryRow(ctx, `
		UPDATE users u
		SET password_hash=$2, status='ACTIVE', activation_token_hash=NULL,
		    activation_expires_at=NULL, failed_login_attempts=0, updated_at=NOW()
		FROM roles r
		WHERE r.id=u.role_id AND u.activation_token_hash=$1
		  AND u.status='PENDING_ACTIVATION' AND u.activation_expires_at > NOW()
		RETURNING u.id, r.requires_2fa, u.token_version`, tokenHash, passwordHash).Scan(&userID, &requires2FA, &tokenVersion)
	if err != nil {
		return uuid.Nil, false, 0, mapPGError(err)
	}
	return userID, requires2FA, tokenVersion, nil
}

func (r *Postgres) SetActivationToken(ctx context.Context, id uuid.UUID, tokenHash string, expiresAt time.Time) (bool, error) {
	tag, err := r.q.Exec(ctx, `
		UPDATE users SET activation_token_hash=$2, activation_expires_at=$3, updated_at=NOW()
		WHERE id=$1 AND status='PENDING_ACTIVATION'`, id, tokenHash, expiresAt)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

func (r *Postgres) UpdatePasswordHash(ctx context.Context, id uuid.UUID, passwordHash string) error {
	_, err := r.q.Exec(ctx, `UPDATE users SET password_hash=$2, updated_at=NOW() WHERE id=$1`, id, passwordHash)
	return err
}

func (r *Postgres) CountUsers(ctx context.Context) (int, error) {
	var count int
	err := r.q.QueryRow(ctx, `SELECT COUNT(*) FROM users`).Scan(&count)
	return count, err
}

func (r *Postgres) CreateBootstrapSuperAdmin(ctx context.Context, id uuid.UUID, email, fullName, passwordHash string) error {
	_, err := r.q.Exec(ctx, `
		INSERT INTO users (id, role_id, email, full_name, password_hash, status)
		SELECT $1, r.id, $2, $3, $4, 'ACTIVE' FROM roles r WHERE r.code='SUPER_ADMIN'
		ON CONFLICT (email) DO NOTHING`,
		id, email, fullName, passwordHash)
	return err
}
