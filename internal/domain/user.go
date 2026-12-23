package domain

import "time"

// UserStatus is the state of an account.
type UserStatus string

// Account statuses.
const (
	StatusActive   UserStatus = "ACTIVE"
	StatusDisabled UserStatus = "DISABLED"
)

// Valid reports whether s is known.
func (s UserStatus) Valid() bool { return s == StatusActive || s == StatusDisabled }

// User is an account. PasswordHash never leaves the server.
type User struct {
	ID                 int64      `json:"id"`
	Phone              string     `json:"phone"`
	Name               string     `json:"name"`
	Role               Role       `json:"role"`
	Status             UserStatus `json:"status"`
	PasswordHash       string     `json:"-"`
	MustChangePassword bool       `json:"must_change_password"`
	FailedAttempts     int        `json:"-"`
	LockedUntil        *time.Time `json:"locked_until,omitempty"`
	PasswordChangedAt  *time.Time `json:"password_changed_at,omitempty"`
	LastLoginAt        *time.Time `json:"last_login_at,omitempty"`
	CreatedBy          *int64     `json:"created_by,omitempty"`
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`
}

// IsActive reports whether the account may sign in.
func (u *User) IsActive() bool { return u.Status == StatusActive }

// IsActiveAdmin reports whether u counts toward the "at least one admin" rule.
func (u *User) IsActiveAdmin() bool { return u.IsActive() && u.Role == RoleAdmin }

// UserFilter narrows a user listing.
type UserFilter struct {
	Role   Role
	Status UserStatus
	Query  string // matches name or phone
}
