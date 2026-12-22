package summary

import (
	"github.com/go-chi/chi/v5"
)

// Routes mounts the summary endpoints for every signed-in user.
func (h *Handler) Routes(r chi.Router) {
	r.Get("/summary/daily", h.daily)
	r.Get("/summary/day/{date}", h.onDay)
	r.Get("/summary/current", h.current)
	r.Get("/summary/storage", h.storage)
}
