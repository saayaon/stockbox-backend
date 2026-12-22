package domain

import (
	"time"

	"github.com/google/uuid"
	"github.com/saayaon/stockbox-backend/pkg/civil"
	"github.com/saayaon/stockbox-backend/pkg/paging"
)

// Entries record stock movements. They form an append-only ledger (edits and deletes are
// kept for audit); stock_balances holds the current quantity per item type and box,
// maintained in the same transaction. Stock may never go below zero on any day.

// Direction is IN (stock added) or OUT (stock removed).
type Direction string

// Directions.
const (
	DirIn  Direction = "IN"
	DirOut Direction = "OUT"
)

// Valid reports whether d is known.
func (d Direction) Valid() bool { return d == DirIn || d == DirOut }

// Entry is one stock movement.
type Entry struct {
	ID              uuid.UUID  `json:"id"`
	EntryDate       civil.Date `json:"entry_date"`
	ItemTypeID      int64      `json:"item_type_id"`
	BoxID           int64      `json:"box_id"`
	Direction       Direction  `json:"direction"`
	Quantity        int        `json:"quantity"`
	Note            *string    `json:"note,omitempty"`
	ClientRequestID uuid.UUID  `json:"client_request_id"`
	CreatedBy       int64      `json:"created_by"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedBy       *int64     `json:"updated_by,omitempty"`
	UpdatedAt       *time.Time `json:"updated_at,omitempty"`
	DeletedBy       *int64     `json:"deleted_by,omitempty"`
	DeletedAt       *time.Time `json:"deleted_at,omitempty"`
}

// EntryView is an entry with the names a client shows.
type EntryView struct {
	Entry
	ItemID        int64  `json:"item_id"`
	ItemName      string `json:"item_name"`
	Unit          string `json:"unit"`
	ItemTypeName  string `json:"item_type_name"`
	BoxCode       string `json:"box_code"`
	CreatedByName string `json:"created_by_name"`
}

// BalancePair identifies one balance: an item type in a box.
type BalancePair struct {
	ItemTypeID int64
	BoxID      int64
}

// Less orders pairs; balances are always locked in this order to avoid deadlocks.
func (p BalancePair) Less(o BalancePair) bool {
	if p.ItemTypeID != o.ItemTypeID {
		return p.ItemTypeID < o.ItemTypeID
	}
	return p.BoxID < o.BoxID
}

// Shortfall says where and by how much stock would go below zero.
type Shortfall struct {
	Date    civil.Date
	Balance int64
}

// RefState says whether an item type (with its item) or a box exists and is active.
type RefState struct {
	Exists bool
	Active bool
}

// EntryFilter narrows an entry listing.
type EntryFilter struct {
	From, To       civil.Date
	ItemID         int64
	ItemTypeID     int64
	BoxID          int64
	Direction      Direction
	CreatedBy      int64
	IncludeDeleted bool
	Page           paging.Request
}
