package storage

import (
	"context"

	"github.com/saayaon/stockbox-backend/internal/domain"
)

// Repository persists the storage layout. internal/repository/postgres implements it.
type Repository interface {
	List(ctx context.Context, includeInactive bool) ([]domain.Column, error)
	GetColumnForUpdate(ctx context.Context, id int64) (*domain.Column, error)
	NextPosition(ctx context.Context) (int, error)
	CreateColumn(ctx context.Context, c *domain.Column) error
	UpdateColumn(ctx context.Context, c *domain.Column) error
	// RecodeBoxes rewrites every box code of a column after its code changes.
	RecodeBoxes(ctx context.Context, columnID int64, columnCode string) error
	SetColumnBoxesActive(ctx context.Context, columnID int64, active bool) error
	MaxRow(ctx context.Context, columnID int64) (int, error)
	CreateBox(ctx context.Context, b *domain.Box) error
	GetBoxForUpdate(ctx context.Context, id int64) (*domain.Box, error)
	UpdateBox(ctx context.Context, b *domain.Box) error
	StockInBox(ctx context.Context, boxID int64) (int64, error)
	StockInColumn(ctx context.Context, columnID int64) (int64, error)
}
