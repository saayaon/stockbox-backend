package postgres

import (
	"context"

	"github.com/saayaon/stockbox-backend/internal/domain"
	"github.com/saayaon/stockbox-backend/internal/platform/database"
)

// CatalogueRepository is the PostgreSQL implementation of the catalogue module's Repository.
type CatalogueRepository struct{ db *database.DB }

// NewCatalogueRepository returns a repository on db.
func NewCatalogueRepository(db *database.DB) *CatalogueRepository {
	return &CatalogueRepository{db: db}
}

// ListItems returns items with their types, by name.
func (r *CatalogueRepository) ListItems(ctx context.Context, includeInactive bool) ([]domain.Item, error) {
	q := r.db.Q(ctx)
	rows, err := q.Query(ctx, `SELECT id, name, unit, active, created_at, updated_at FROM items
		WHERE $1 OR active ORDER BY lower(name), id`, includeInactive)
	if err != nil {
		return nil, err
	}
	items := []domain.Item{}
	index := map[int64]int{}
	for rows.Next() {
		var it domain.Item
		if err := rows.Scan(&it.ID, &it.Name, &it.Unit, &it.Active, &it.CreatedAt, &it.UpdatedAt); err != nil {
			rows.Close()
			return nil, err
		}
		it.Types = []domain.ItemType{}
		index[it.ID] = len(items)
		items = append(items, it)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	trows, err := q.Query(ctx, `SELECT id, item_id, name, active, created_at, updated_at FROM item_types
		WHERE $1 OR active ORDER BY lower(name), id`, includeInactive)
	if err != nil {
		return nil, err
	}
	defer trows.Close()
	for trows.Next() {
		var t domain.ItemType
		if err := trows.Scan(&t.ID, &t.ItemID, &t.Name, &t.Active, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, err
		}
		if i, ok := index[t.ItemID]; ok {
			items[i].Types = append(items[i].Types, t)
		}
	}
	return items, trows.Err()
}

// GetItemForUpdate loads and locks an item (without types).
func (r *CatalogueRepository) GetItemForUpdate(ctx context.Context, id int64) (*domain.Item, error) {
	var it domain.Item
	err := r.db.Q(ctx).QueryRow(ctx, `SELECT id, name, unit, active, created_at, updated_at FROM items WHERE id = $1 FOR UPDATE`, id).
		Scan(&it.ID, &it.Name, &it.Unit, &it.Active, &it.CreatedAt, &it.UpdatedAt)
	if database.IsNoRows(err) {
		return nil, domain.NotFoundError{Entity: "item"}
	}
	return &it, err
}

// CreateItem inserts an item.
func (r *CatalogueRepository) CreateItem(ctx context.Context, it *domain.Item) error {
	return r.db.Q(ctx).QueryRow(ctx, `INSERT INTO items (name, unit, active) VALUES ($1,$2,TRUE)
		RETURNING id, active, created_at, updated_at`, it.Name, it.Unit).Scan(&it.ID, &it.Active, &it.CreatedAt, &it.UpdatedAt)
}

// UpdateItem saves name, unit and active.
func (r *CatalogueRepository) UpdateItem(ctx context.Context, it *domain.Item) error {
	return r.db.Q(ctx).QueryRow(ctx, `UPDATE items SET name=$2, unit=$3, active=$4, updated_at=now() WHERE id=$1 RETURNING updated_at`,
		it.ID, it.Name, it.Unit, it.Active).Scan(&it.UpdatedAt)
}

// GetTypeForUpdate loads and locks a type.
func (r *CatalogueRepository) GetTypeForUpdate(ctx context.Context, id int64) (*domain.ItemType, error) {
	var t domain.ItemType
	err := r.db.Q(ctx).QueryRow(ctx, `SELECT id, item_id, name, active, created_at, updated_at FROM item_types WHERE id=$1 FOR UPDATE`, id).
		Scan(&t.ID, &t.ItemID, &t.Name, &t.Active, &t.CreatedAt, &t.UpdatedAt)
	if database.IsNoRows(err) {
		return nil, domain.NotFoundError{Entity: "item type"}
	}
	return &t, err
}

// CreateType inserts a type.
func (r *CatalogueRepository) CreateType(ctx context.Context, t *domain.ItemType) error {
	return r.db.Q(ctx).QueryRow(ctx, `INSERT INTO item_types (item_id, name, active) VALUES ($1,$2,TRUE)
		RETURNING id, active, created_at, updated_at`, t.ItemID, t.Name).Scan(&t.ID, &t.Active, &t.CreatedAt, &t.UpdatedAt)
}

// UpdateType saves name and active.
func (r *CatalogueRepository) UpdateType(ctx context.Context, t *domain.ItemType) error {
	return r.db.Q(ctx).QueryRow(ctx, `UPDATE item_types SET name=$2, active=$3, updated_at=now() WHERE id=$1 RETURNING updated_at`,
		t.ID, t.Name, t.Active).Scan(&t.UpdatedAt)
}

// StockOfItem sums current stock over the item's types.
func (r *CatalogueRepository) StockOfItem(ctx context.Context, itemID int64) (int64, error) {
	var n int64
	err := r.db.Q(ctx).QueryRow(ctx, `SELECT COALESCE(SUM(b.quantity),0) FROM stock_balances b
		JOIN item_types t ON t.id = b.item_type_id WHERE t.item_id = $1`, itemID).Scan(&n)
	return n, err
}

// StockOfType sums current stock of a type.
func (r *CatalogueRepository) StockOfType(ctx context.Context, typeID int64) (int64, error) {
	var n int64
	err := r.db.Q(ctx).QueryRow(ctx, `SELECT COALESCE(SUM(quantity),0) FROM stock_balances WHERE item_type_id = $1`, typeID).Scan(&n)
	return n, err
}
