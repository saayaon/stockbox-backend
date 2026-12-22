package catalogue

import (
	"context"

	"github.com/saayaon/stockbox-backend/internal/domain"
)

// Repository persists the catalogue. internal/repository/postgres implements it.
type Repository interface {
	ListItems(ctx context.Context, includeInactive bool) ([]domain.Item, error)
	GetItemForUpdate(ctx context.Context, id int64) (*domain.Item, error)
	CreateItem(ctx context.Context, it *domain.Item) error
	UpdateItem(ctx context.Context, it *domain.Item) error
	GetTypeForUpdate(ctx context.Context, id int64) (*domain.ItemType, error)
	CreateType(ctx context.Context, t *domain.ItemType) error
	UpdateType(ctx context.Context, t *domain.ItemType) error
	// StockOfItem and StockOfType return the current quantity held.
	StockOfItem(ctx context.Context, itemID int64) (int64, error)
	StockOfType(ctx context.Context, typeID int64) (int64, error)
}
