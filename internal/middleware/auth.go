package middleware

import (
	"context"
	"net/http"
	"strings"

	"github.com/saayaon/stockbox-backend/internal/domain"
	"github.com/saayaon/stockbox-backend/internal/platform/httpx"
)

// Authenticator verifies an access token and returns its caller. The auth module's
// service implements it; declaring it here keeps this package free of that dependency.
type Authenticator interface {
	Authenticate(ctx context.Context, token string) (domain.Principal, error)
}

// Auth puts the caller into the request context.
type Auth struct{ svc Authenticator }

// NewAuth returns the auth middleware.
func NewAuth(svc Authenticator) *Auth { return &Auth{svc: svc} }

// Authenticated requires a valid bearer token of any scope.
func (a *Auth) Authenticated(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := r.Header.Get("Authorization")
		token, ok := strings.CutPrefix(h, "Bearer ")
		if !ok || strings.TrimSpace(token) == "" {
			httpx.Error(w, r, domain.Unauthenticated("missing bearer token"))
			return
		}
		p, err := a.svc.Authenticate(r.Context(), strings.TrimSpace(token))
		if err != nil {
			httpx.Error(w, r, err)
			return
		}
		next.ServeHTTP(w, r.WithContext(domain.WithPrincipal(r.Context(), p)))
	})
}

// FullAccess rejects tokens limited to changing the password.
func FullAccess(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if domain.MustPrincipal(r.Context()).Scope != domain.ScopeAccess {
			httpx.Error(w, r, domain.ErrPasswordChangeRequired)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// RequireRole allows only callers with one of roles.
func RequireRole(roles ...domain.Role) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p := domain.MustPrincipal(r.Context())
			for _, role := range roles {
				if p.Role == role {
					next.ServeHTTP(w, r)
					return
				}
			}
			httpx.Error(w, r, domain.Forbidden("this action needs the "+string(roles[0])+" role"))
		})
	}
}
