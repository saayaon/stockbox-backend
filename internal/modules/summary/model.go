package summary

import (
	"net/http"

	"github.com/saayaon/stockbox-backend/internal/domain"
	"github.com/saayaon/stockbox-backend/internal/platform/httpx"
	"github.com/saayaon/stockbox-backend/pkg/civil"
)

// The summary endpoints have no request bodies: their input is query parameters, read
// here into the domain types the service takes.

func scopeOf(r *http.Request) (domain.SummaryScope, error) {
	var s domain.SummaryScope
	var err error
	if s.ItemID, err = httpx.QueryInt64(r, "item_id"); err != nil {
		return s, err
	}
	if s.ItemTypeID, err = httpx.QueryInt64(r, "item_type_id"); err != nil {
		return s, err
	}
	s.BoxID, err = httpx.QueryInt64(r, "box_id")
	return s, err
}

func parseDate(name, raw string) (civil.Date, error) {
	if raw == "" {
		return civil.Date{}, nil
	}
	d, err := civil.Parse(raw)
	if err != nil {
		return d, domain.Validation("invalid "+name, map[string]string{name: "must be YYYY-MM-DD"})
	}
	return d, nil
}
