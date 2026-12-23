package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/saayaon/stockbox-backend/internal/domain"
	"github.com/saayaon/stockbox-backend/internal/platform/database"
)

// TokenRepository stores refresh tokens. Only a token's hash is persisted.
type TokenRepository struct{ db *database.DB }

// NewTokenRepository returns a repository on db.
func NewTokenRepository(db *database.DB) *TokenRepository { return &TokenRepository{db: db} }

// Insert stores a token.
func (r *TokenRepository) Insert(ctx context.Context, t domain.RefreshToken, hash []byte) error {
	_, err := r.db.Q(ctx).Exec(ctx,
		`INSERT INTO refresh_tokens (id, user_id, token_hash, device_id, expires_at) VALUES ($1,$2,$3,$4,$5)`,
		t.ID, t.UserID, hash, t.DeviceID, t.ExpiresAt)
	return err
}

// GetByHashForUpdate finds and locks a token. It returns nil, nil when there is none.
func (r *TokenRepository) GetByHashForUpdate(ctx context.Context, hash []byte) (*domain.RefreshToken, error) {
	var t domain.RefreshToken
	err := r.db.Q(ctx).QueryRow(ctx,
		`SELECT id, user_id, device_id, expires_at, revoked_at, replaced_by FROM refresh_tokens WHERE token_hash = $1 FOR UPDATE`,
		hash).Scan(&t.ID, &t.UserID, &t.DeviceID, &t.ExpiresAt, &t.RevokedAt, &t.ReplacedBy)
	if database.IsNoRows(err) {
		return nil, nil
	}
	return &t, err
}

// MarkReplaced revokes a token as rotated into replacedBy.
func (r *TokenRepository) MarkReplaced(ctx context.Context, id, replacedBy uuid.UUID, at time.Time) error {
	_, err := r.db.Q(ctx).Exec(ctx, `UPDATE refresh_tokens SET revoked_at = $2, replaced_by = $3 WHERE id = $1`, id, at, replacedBy)
	return err
}

// Revoke revokes one token.
func (r *TokenRepository) Revoke(ctx context.Context, id uuid.UUID, at time.Time) error {
	_, err := r.db.Q(ctx).Exec(ctx, `UPDATE refresh_tokens SET revoked_at = $2 WHERE id = $1 AND revoked_at IS NULL`, id, at)
	return err
}

// RevokeAllForUser revokes every live token of a user.
func (r *TokenRepository) RevokeAllForUser(ctx context.Context, userID int64, at time.Time) error {
	_, err := r.db.Q(ctx).Exec(ctx, `UPDATE refresh_tokens SET revoked_at = $2 WHERE user_id = $1 AND revoked_at IS NULL`, userID, at)
	return err
}
