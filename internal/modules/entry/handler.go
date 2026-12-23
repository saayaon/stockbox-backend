package entry

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saayaon/stockbox-backend/internal/domain"
	"github.com/saayaon/stockbox-backend/internal/platform/httpx"
	"github.com/saayaon/stockbox-backend/pkg/civil"
)

// Handler serves /entries.
type Handler struct{ svc *Service }

// NewHandler returns a Handler.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var in CreateInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, r, err)
		return
	}
	res, err := h.svc.Create(r.Context(), domain.MustPrincipal(r.Context()), in)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	status := http.StatusOK // a replay of an earlier request
	if res.Created {
		status = http.StatusCreated
	}
	httpx.JSON(w, status, res.Entry)
}

func (h *Handler) createBatch(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Entries []CreateInput `json:"entries"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, r, err)
		return
	}
	res, err := h.svc.CreateBatch(r.Context(), domain.MustPrincipal(r.Context()), in.Entries)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	type item struct {
		*domain.EntryView
		Created bool `json:"created"`
	}
	out := make([]item, len(res))
	anyNew := false
	for i, c := range res {
		out[i] = item{EntryView: c.Entry, Created: c.Created}
		anyNew = anyNew || c.Created
	}
	status := http.StatusOK
	if anyNew {
		status = http.StatusCreated
	}
	httpx.JSON(w, status, map[string]any{"entries": out})
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, err := pathUUID(r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	v, err := h.svc.Get(r.Context(), domain.MustPrincipal(r.Context()), id)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, v)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	id, err := pathUUID(r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	var in UpdateInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, r, err)
		return
	}
	v, err := h.svc.Update(r.Context(), domain.MustPrincipal(r.Context()), id, in)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, v)
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	id, err := pathUUID(r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	if err := h.svc.Delete(r.Context(), domain.MustPrincipal(r.Context()), id); err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.NoContent(w)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	page, err := httpx.PageRequest(r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	f := domain.EntryFilter{Page: page, Direction: domain.Direction(r.URL.Query().Get("direction")),
		IncludeDeleted: httpx.QueryBool(r, "include_deleted")}
	if f.From, err = queryDate(r, "from"); err != nil {
		httpx.Error(w, r, err)
		return
	}
	if f.To, err = queryDate(r, "to"); err != nil {
		httpx.Error(w, r, err)
		return
	}
	for name, dst := range map[string]*int64{"item_id": &f.ItemID, "item_type_id": &f.ItemTypeID, "box_id": &f.BoxID, "created_by": &f.CreatedBy} {
		if *dst, err = httpx.QueryInt64(r, name); err != nil {
			httpx.Error(w, r, err)
			return
		}
	}
	if httpx.QueryBool(r, "mine") {
		f.CreatedBy = domain.MustPrincipal(r.Context()).UserID
	}
	res, err := h.svc.List(r.Context(), domain.MustPrincipal(r.Context()), f)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, res)
}

func pathUUID(r *http.Request) (uuid.UUID, error) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return uuid.Nil, domain.Validation("invalid id", map[string]string{"id": "must be a UUID"})
	}
	return id, nil
}

func queryDate(r *http.Request, name string) (civil.Date, error) {
	s := r.URL.Query().Get(name)
	if s == "" {
		return civil.Date{}, nil
	}
	d, err := civil.Parse(s)
	if err != nil {
		return civil.Date{}, domain.Validation("invalid "+name, map[string]string{name: "must be YYYY-MM-DD"})
	}
	return d, nil
}
