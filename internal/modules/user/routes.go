package user

import (
	"github.com/go-chi/chi/v5"
)

// AdminRoutes mounts /admin/users.
func (h *Handler) AdminRoutes(r chi.Router) {
	r.Get("/users", h.list)
	r.Post("/users", h.create)
	r.Get("/users/{id}", h.get)
	r.Patch("/users/{id}", h.update)
	r.Post("/users/{id}/reset-password", h.resetPassword)
}
