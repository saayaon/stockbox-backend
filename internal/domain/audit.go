package domain

import (
	"context"
	"encoding/json"
	"time"

	"github.com/saayaon/stockbox-backend/pkg/paging"
)

// The audit log records who changed what, with before and after snapshots.

// AuditEvent is one change to record.
type AuditEvent struct {
	ActorID  int64
	Action   string
	Entity   string
	EntityID string
	Before   any
	After    any
}

// AuditRecorder writes audit events. It runs inside the caller's transaction, so an audit
// row exists exactly when the change it describes was committed.
type AuditRecorder interface {
	Record(ctx context.Context, e AuditEvent) error
}

// AuditRecord is a stored audit row.
type AuditRecord struct {
	ID       int64           `json:"id"`
	ActorID  *int64          `json:"actor_id"`
	Action   string          `json:"action"`
	Entity   string          `json:"entity"`
	EntityID string          `json:"entity_id"`
	Before   json.RawMessage `json:"before,omitempty"`
	After    json.RawMessage `json:"after,omitempty"`
	At       time.Time       `json:"at"`
}

// AuditFilter narrows a listing.
type AuditFilter struct {
	Entity   string
	EntityID string
	ActorID  int64
	Page     paging.Request
}
