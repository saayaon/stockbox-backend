package audit

import (
	"net/http"

	"github.com/saayaon/stockbox-backend/internal/domain"
	"github.com/saayaon/stockbox-backend/internal/platform/httpx"
	"github.com/saayaon/stockbox-backend/pkg/paging"
)

// The audit endpoint has no request body: its input is query parameters, read here into
// the filter the service takes.

func filterFrom(r *http.Request, page paging.Request) (domain.AuditFilter, error) {
	actor, err := httpx.QueryInt64(r, "actor_id")
	if err != nil {
		return domain.AuditFilter{}, err
	}
	q := r.URL.Query()
	return domain.AuditFilter{
		Entity: q.Get("entity"), EntityID: q.Get("entity_id"), ActorID: actor, Page: page,
	}, nil
}
