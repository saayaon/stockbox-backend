package entry

// Request and response bodies of the entry endpoints.

import (
	"github.com/google/uuid"

	"github.com/saayaon/stockbox-backend/internal/domain"
	"github.com/saayaon/stockbox-backend/pkg/civil"
)

// CreateInput is one new entry.
type CreateInput struct {
	ClientRequestID uuid.UUID        `json:"client_request_id"`
	EntryDate       civil.Date       `json:"entry_date"`
	ItemTypeID      int64            `json:"item_type_id"`
	BoxID           int64            `json:"box_id"`
	Direction       domain.Direction `json:"direction"`
	Quantity        int              `json:"quantity"`
	Note            *string          `json:"note"`
}

// CreateResult says whether the entry was new or a replay of an earlier request.
type CreateResult struct {
	Entry   *domain.EntryView
	Created bool
}

// UpdateInput changes an entry; nil fields are unchanged.
type UpdateInput struct {
	EntryDate  *civil.Date       `json:"entry_date"`
	ItemTypeID *int64            `json:"item_type_id"`
	BoxID      *int64            `json:"box_id"`
	Direction  *domain.Direction `json:"direction"`
	Quantity   *int              `json:"quantity"`
	Note       *string           `json:"note"`
}
