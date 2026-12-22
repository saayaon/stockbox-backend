package summary

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/saayaon/stockbox-backend/internal/domain"
	"github.com/saayaon/stockbox-backend/internal/platform/httpx"
)

// Handler serves /summary.
type Handler struct{ svc *Service }

// NewHandler returns a Handler.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) daily(w http.ResponseWriter, r *http.Request) {
	sc, err := scopeOf(r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	from, err := parseDate("from", r.URL.Query().Get("from"))
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	to, err := parseDate("to", r.URL.Query().Get("to"))
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	res, err := h.svc.Daily(r.Context(), sc, from, to)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, res)
}

func (h *Handler) onDay(w http.ResponseWriter, r *http.Request) {
	sc, err := scopeOf(r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	day, err := parseDate("date", chi.URLParam(r, "date"))
	if err != nil || day.IsZero() {
		httpx.Error(w, r, domain.Validation("invalid date", map[string]string{"date": "must be YYYY-MM-DD"}))
		return
	}
	rows, err := h.svc.OnDay(r.Context(), sc, day, domain.GroupBy(r.URL.Query().Get("group_by")))
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"date": day, "rows": rows})
}

func (h *Handler) current(w http.ResponseWriter, r *http.Request) {
	sc, err := scopeOf(r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	rows, err := h.svc.Current(r.Context(), sc, domain.GroupBy(r.URL.Query().Get("group_by")))
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	var total int64
	for _, row := range rows {
		total += row.Quantity
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"rows": rows, "total": total})
}

func (h *Handler) storage(w http.ResponseWriter, r *http.Request) {
	cols, err := h.svc.Storage(r.Context())
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"columns": cols})
}
