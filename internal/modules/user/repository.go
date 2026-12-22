package user

import (
	"context"
	"time"

	"github.com/saayaon/stockbox-backend/internal/domain"
)

// Repository persists users. Methods run on the transaction in ctx when there is one.
// internal/repository/postgres implements it.
type Repository interface {
	Create(ctx context.Context, u *domain.User) error
	GetByID(ctx context.Context, id int64) (*domain.User, error)
	GetByIDForUpdate(ctx context.Context, id int64) (*domain.User, error)
	GetByPhoneForUpdate(ctx context.Context, phone string) (*domain.User, error)
	List(ctx context.Context, f domain.UserFilter) ([]domain.User, error)
	UpdateProfile(ctx context.Context, u *domain.User) error
	SetPassword(ctx context.Context, id int64, hash string, mustChange bool, at time.Time) error
	RecordLoginFailure(ctx context.Context, id int64, failedAttempts int, lockedUntil *time.Time) error
	RecordLoginSuccess(ctx context.Context, id int64, at time.Time) error
	// LockActiveAdmins locks every active admin row and returns their ids, so that two
	// concurrent demotions cannot both pass the "last admin" check.
	LockActiveAdmins(ctx context.Context) ([]int64, error)
}

// SessionRevoker ends a user's sessions. The auth module implements it; this module calls
// it when a user is disabled, demoted or has their password reset.
type SessionRevoker interface {
	RevokeAllSessions(ctx context.Context, userID int64) error
}
