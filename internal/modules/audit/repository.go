package audit

import (
	"context"

	"github.com/saayaon/stockbox-backend/internal/domain"
	"github.com/saayaon/stockbox-backend/pkg/paging"
)

// Repository reads and writes the audit log. internal/repository/postgres implements it.
type Repository interface {
	domain.AuditRecorder
	List(ctx context.Context, f domain.AuditFilter) (paging.Page[domain.AuditRecord], error)
}
