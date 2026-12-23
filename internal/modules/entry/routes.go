package entry

import (
	"github.com/go-chi/chi/v5"
)

// Routes mounts the entry endpoints for every signed-in user.
func (h *Handler) Routes(r chi.Router) {
	r.Get("/entries", h.list)
	r.Post("/entries", h.create)
	r.Post("/entries/batch", h.createBatch)
	r.Get("/entries/{id}", h.get)
	r.Patch("/entries/{id}", h.update)
	r.Delete("/entries/{id}", h.delete)
}
