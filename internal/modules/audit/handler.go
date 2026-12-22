package audit

import (
	"net/http"

	"github.com/saayaon/stockbox-backend/internal/platform/httpx"
)

// Handler serves the admin audit log.
type Handler struct{ svc *Service }

// NewHandler returns a Handler.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	page, err := httpx.PageRequest(r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	f, err := filterFrom(r, page)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	res, err := h.svc.List(r.Context(), f)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, res)
}
