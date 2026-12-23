package user

// Request and response bodies of the user endpoints.

import "github.com/saayaon/stockbox-backend/internal/domain"

// CreateInput is what an admin supplies for a new user.
type CreateInput struct {
	Phone string      `json:"phone"`
	Name  string      `json:"name"`
	Role  domain.Role `json:"role"`
}

// Created is a new user with the temporary password to hand over. The password is shown
// once and never stored in plain text.
type Created struct {
	User              *domain.User `json:"user"`
	TemporaryPassword string       `json:"temporary_password"`
}

// UpdateInput changes some of a user's fields; nil means unchanged.
type UpdateInput struct {
	Name   *string            `json:"name"`
	Role   *domain.Role       `json:"role"`
	Status *domain.UserStatus `json:"status"`
}
