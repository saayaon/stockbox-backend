package storage

import (
	"github.com/go-chi/chi/v5"
)

// Routes mounts GET /storage for every signed-in user.
func (h *Handler) Routes(r chi.Router) {
	r.Get("/storage", h.list)
}

// AdminRoutes mounts the layout management endpoints.
func (h *Handler) AdminRoutes(r chi.Router) {
	r.Post("/storage/columns", h.createColumn)
	r.Patch("/storage/columns/{id}", h.updateColumn)
	r.Post("/storage/columns/{id}/rows", h.addRows)
	r.Patch("/storage/boxes/{id}", h.updateBox)
}
