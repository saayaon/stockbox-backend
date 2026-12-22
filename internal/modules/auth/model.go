package auth

// Request and response bodies of the auth endpoints.

import (
	"time"

	"github.com/saayaon/stockbox-backend/internal/domain"
)

// Tokens is a signed-in session.
type Tokens struct {
	AccessToken      string    `json:"access_token"`
	AccessExpiresAt  time.Time `json:"access_expires_at"`
	RefreshToken     string    `json:"refresh_token"`
	RefreshExpiresAt time.Time `json:"refresh_expires_at"`
	TokenType        string    `json:"token_type"`
}

// LoginResult is either a session or, when the password must be changed first, a
// short-lived token that only the change-password endpoint accepts.
type LoginResult struct {
	PasswordChangeRequired bool       `json:"password_change_required"`
	PasswordChangeToken    string     `json:"password_change_token,omitempty"`
	PasswordChangeExpires  *time.Time `json:"password_change_expires_at,omitempty"`
	*Tokens
	User *domain.User `json:"user"`
}

// refreshInput is the refresh and sign-out request.
type refreshInput struct {
	RefreshToken string `json:"refresh_token"`
}

// LoginInput is the sign-in request.
type LoginInput struct {
	Phone    string `json:"phone"`
	Password string `json:"password"`
	DeviceID string `json:"device_id"`
}

// ChangePasswordInput is the change-password request.
type ChangePasswordInput struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
	DeviceID        string `json:"device_id"`
}
