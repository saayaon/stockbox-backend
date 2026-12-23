package catalogue

import (
	"github.com/go-chi/chi/v5"
)

// Routes mounts GET /items for every signed-in user.
func (h *Handler) Routes(r chi.Router) {
	r.Get("/items", h.list)
}

// AdminRoutes mounts the item and type management endpoints.
func (h *Handler) AdminRoutes(r chi.Router) {
	r.Post("/items", h.createItem)
	r.Patch("/items/{id}", h.updateItem)
	r.Post("/items/{id}/types", h.createType)
	r.Patch("/item-types/{id}", h.updateType)
}
