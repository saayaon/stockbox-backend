package domain

import "context"

// This file carries the authenticated caller through a request. Services depend on it
// instead of on the auth module, which keeps them free of token details.

// Role is what a user may do.
type Role string

// Roles.
const (
	RoleAdmin Role = "ADMIN"
	RoleUser  Role = "USER"
)

// Valid reports whether r is a known role.
func (r Role) Valid() bool { return r == RoleAdmin || r == RoleUser }

// TokenScope says what a token may be used for.
type TokenScope string

// Scopes.
const (
	// ScopeAccess is a normal access token.
	ScopeAccess TokenScope = "access"
	// ScopePasswordChange may only call the change-password endpoint.
	ScopePasswordChange TokenScope = "password_change"
)

// Principal is the caller of the current request.
type Principal struct {
	UserID int64
	Role   Role
	Scope  TokenScope
}

// IsAdmin reports whether the caller is an admin.
func (p Principal) IsAdmin() bool { return p.Role == RoleAdmin }

type principalKey struct{}

// WithPrincipal stores p in ctx.
func WithPrincipal(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, principalKey{}, p)
}

// PrincipalFrom returns the caller stored in ctx.
func PrincipalFrom(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(principalKey{}).(Principal)
	return p, ok
}

// MustPrincipal returns the caller in ctx; it panics when the auth middleware did not
// run, which is a wiring bug, not a runtime condition.
func MustPrincipal(ctx context.Context) Principal {
	p, ok := PrincipalFrom(ctx)
	if !ok {
		panic("domain: no principal in context; route is missing the auth middleware")
	}
	return p
}
