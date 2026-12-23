package audit

import "github.com/go-chi/chi/v5"

// AdminRoutes mounts GET /admin/audit. It is mounted under the admin-only group, so the
// role is already checked by the time a request reaches these handlers.
func (h *Handler) AdminRoutes(r chi.Router) {
	r.Get("/audit", h.list)
}
