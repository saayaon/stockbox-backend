package auth

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/saayaon/stockbox-backend/internal/domain"
)

// TokenRepository persists refresh tokens.
type TokenRepository interface {
	Insert(ctx context.Context, t domain.RefreshToken, hash []byte) error
	GetByHashForUpdate(ctx context.Context, hash []byte) (*domain.RefreshToken, error)
	MarkReplaced(ctx context.Context, id, replacedBy uuid.UUID, at time.Time) error
	Revoke(ctx context.Context, id uuid.UUID, at time.Time) error
	RevokeAllForUser(ctx context.Context, userID int64, at time.Time) error
}

// UserRepository is the part of the user store that signing in needs. Declaring it here
// keeps this module independent of the user module; both are satisfied by the same
// PostgreSQL repository.
type UserRepository interface {
	GetByID(ctx context.Context, id int64) (*domain.User, error)
	GetByIDForUpdate(ctx context.Context, id int64) (*domain.User, error)
	GetByPhoneForUpdate(ctx context.Context, phone string) (*domain.User, error)
	SetPassword(ctx context.Context, id int64, hash string, mustChange bool, at time.Time) error
	RecordLoginFailure(ctx context.Context, id int64, failedAttempts int, lockedUntil *time.Time) error
	RecordLoginSuccess(ctx context.Context, id int64, at time.Time) error
}
