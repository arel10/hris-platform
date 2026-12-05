package repository

import (
	"context"

	"github.com/google/uuid"

	"hris/internal/auth/domain"
)

func (r *Postgres) InsertRefreshToken(ctx context.Context, in domain.NewRefreshTokenInput) error {
	_, err := r.q.Exec(ctx, `
		INSERT INTO refresh_tokens (id, user_id, token_hash, family_id, ip_address, user_agent, expires_at)
		VALUES ($1,$2,$3,$4,NULLIF($5,'')::inet,NULLIF($6,''),$7)`,
		in.ID, in.UserID, in.TokenHash, in.FamilyID, in.IP, in.UserAgent, in.ExpiresAt)
	return err
}

func (r *Postgres) FindRefreshTokenByHash(ctx context.Context, tokenHash string) (*domain.RefreshToken, error) {
	rt := &domain.RefreshToken{}
	err := r.q.QueryRow(ctx, `
		SELECT id, user_id, family_id, expires_at, revoked_at
		FROM refresh_tokens WHERE token_hash=$1`, tokenHash).
		Scan(&rt.ID, &rt.UserID, &rt.FamilyID, &rt.ExpiresAt, &rt.RevokedAt)
	if err != nil {
		return nil, mapPGError(err)
	}
	return rt, nil
}

func (r *Postgres) RevokeRefreshTokenByID(ctx context.Context, id uuid.UUID) (bool, error) {
	tag, err := r.q.Exec(ctx, `UPDATE refresh_tokens SET revoked_at=NOW() WHERE id=$1 AND revoked_at IS NULL`, id)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

func (r *Postgres) RevokeRefreshTokenFamily(ctx context.Context, familyID uuid.UUID) error {
	_, err := r.q.Exec(ctx, `UPDATE refresh_tokens SET revoked_at=NOW() WHERE family_id=$1 AND revoked_at IS NULL`, familyID)
	return err
}

func (r *Postgres) RevokeAllUserTokens(ctx context.Context, userID uuid.UUID) error {
	_, err := r.q.Exec(ctx, `UPDATE refresh_tokens SET revoked_at=NOW() WHERE user_id=$1 AND revoked_at IS NULL`, userID)
	return err
}
