// Package audit serves the admin view of the audit log. The log itself is written by the
// other modules through domain.AuditRecorder, inside the transaction that made the change.
package audit

import (
	"context"

	"github.com/saayaon/stockbox-backend/internal/domain"
	"github.com/saayaon/stockbox-backend/pkg/paging"
)

// Service reads the audit log.
type Service struct{ repo Repository }

// NewService builds a Service.
func NewService(repo Repository) *Service { return &Service{repo: repo} }

// List returns audit rows, newest first.
func (s *Service) List(ctx context.Context, f domain.AuditFilter) (paging.Page[domain.AuditRecord], error) {
	return s.repo.List(ctx, f)
}
