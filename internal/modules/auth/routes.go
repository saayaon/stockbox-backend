package auth

import (
	"github.com/go-chi/chi/v5"

	"github.com/saayaon/stockbox-backend/internal/middleware"
)

// Routes mounts the auth endpoints. Sign-in and refresh are rate limited per client IP;
// the rest need a bearer token, and only /auth/password accepts a password-change token.
func (h *Handler) Routes(r chi.Router) {
	rateLimit := middleware.RateLimit(h.limiter, h.trustProxy)
	r.With(rateLimit).Post("/auth/login", h.login)
	r.With(rateLimit).Post("/auth/refresh", h.refresh)
	r.Group(func(r chi.Router) {
		r.Use(h.auth.Authenticated)
		r.Post("/auth/password", h.changePassword)
		r.With(middleware.FullAccess).Post("/auth/logout", h.logout)
		r.With(middleware.FullAccess).Get("/me", h.me)
	})
}
