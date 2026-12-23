package domain

import (
	"time"

	"github.com/google/uuid"
)

// RefreshToken is a stored refresh token. Only its hash is persisted.
type RefreshToken struct {
	ID         uuid.UUID
	UserID     int64
	DeviceID   string
	ExpiresAt  time.Time
	RevokedAt  *time.Time
	ReplacedBy *uuid.UUID
}
