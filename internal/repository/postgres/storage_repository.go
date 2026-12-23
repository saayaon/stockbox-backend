package postgres

import (
	"context"

	"github.com/saayaon/stockbox-backend/internal/domain"
	"github.com/saayaon/stockbox-backend/internal/platform/database"
)

// StorageRepository is the PostgreSQL implementation of the storage module's Repository.
type StorageRepository struct{ db *database.DB }

// NewStorageRepository returns a repository on db.
func NewStorageRepository(db *database.DB) *StorageRepository { return &StorageRepository{db: db} }

// List returns columns by position, each with its boxes by row.
func (r *StorageRepository) List(ctx context.Context, includeInactive bool) ([]domain.Column, error) {
	q := r.db.Q(ctx)
	rows, err := q.Query(ctx, `SELECT id, code, name, position, active, created_at, updated_at FROM storage_columns
		WHERE $1 OR active ORDER BY position, id`, includeInactive)
	if err != nil {
		return nil, err
	}
	cols := []domain.Column{}
	index := map[int64]int{}
	for rows.Next() {
		var c domain.Column
		if err := rows.Scan(&c.ID, &c.Code, &c.Name, &c.Position, &c.Active, &c.CreatedAt, &c.UpdatedAt); err != nil {
			rows.Close()
			return nil, err
		}
		c.Boxes = []domain.Box{}
		index[c.ID] = len(cols)
		cols = append(cols, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	brows, err := q.Query(ctx, `SELECT id, column_id, row_no, code, active, created_at, updated_at FROM storage_boxes
		WHERE $1 OR active ORDER BY column_id, row_no`, includeInactive)
	if err != nil {
		return nil, err
	}
	defer brows.Close()
	for brows.Next() {
		var b domain.Box
		if err := brows.Scan(&b.ID, &b.ColumnID, &b.RowNo, &b.Code, &b.Active, &b.CreatedAt, &b.UpdatedAt); err != nil {
			return nil, err
		}
		if i, ok := index[b.ColumnID]; ok {
			cols[i].Boxes = append(cols[i].Boxes, b)
		}
	}
	return cols, brows.Err()
}

// GetColumnForUpdate loads and locks a column, without boxes.
func (r *StorageRepository) GetColumnForUpdate(ctx context.Context, id int64) (*domain.Column, error) {
	var c domain.Column
	err := r.db.Q(ctx).QueryRow(ctx, `SELECT id, code, name, position, active, created_at, updated_at
		FROM storage_columns WHERE id = $1 FOR UPDATE`, id).
		Scan(&c.ID, &c.Code, &c.Name, &c.Position, &c.Active, &c.CreatedAt, &c.UpdatedAt)
	if database.IsNoRows(err) {
		return nil, domain.NotFoundError{Entity: "storage column"}
	}
	c.Boxes = []domain.Box{}
	return &c, err
}

// NextPosition returns one past the highest position.
func (r *StorageRepository) NextPosition(ctx context.Context) (int, error) {
	var n int
	err := r.db.Q(ctx).QueryRow(ctx, `SELECT COALESCE(MAX(position), 0) + 1 FROM storage_columns`).Scan(&n)
	return n, err
}

// CreateColumn inserts a column.
func (r *StorageRepository) CreateColumn(ctx context.Context, c *domain.Column) error {
	return r.db.Q(ctx).QueryRow(ctx, `INSERT INTO storage_columns (code, name, position, active) VALUES ($1,$2,$3,TRUE)
		RETURNING id, active, created_at, updated_at`, c.Code, c.Name, c.Position).Scan(&c.ID, &c.Active, &c.CreatedAt, &c.UpdatedAt)
}

// UpdateColumn saves code, name, position and active.
func (r *StorageRepository) UpdateColumn(ctx context.Context, c *domain.Column) error {
	return r.db.Q(ctx).QueryRow(ctx, `UPDATE storage_columns SET code=$2, name=$3, position=$4, active=$5, updated_at=now()
		WHERE id=$1 RETURNING updated_at`, c.ID, c.Code, c.Name, c.Position, c.Active).Scan(&c.UpdatedAt)
}

// RecodeBoxes implements Repository.
func (r *StorageRepository) RecodeBoxes(ctx context.Context, columnID int64, code string) error {
	_, err := r.db.Q(ctx).Exec(ctx, `UPDATE storage_boxes SET code = $2 || '-R' || row_no, updated_at = now() WHERE column_id = $1`, columnID, code)
	return err
}

// SetColumnBoxesActive (de)activates every box of a column.
func (r *StorageRepository) SetColumnBoxesActive(ctx context.Context, columnID int64, active bool) error {
	_, err := r.db.Q(ctx).Exec(ctx, `UPDATE storage_boxes SET active = $2, updated_at = now() WHERE column_id = $1 AND active <> $2`, columnID, active)
	return err
}

// MaxRow returns the highest row number of a column, or 0.
func (r *StorageRepository) MaxRow(ctx context.Context, columnID int64) (int, error) {
	var n int
	err := r.db.Q(ctx).QueryRow(ctx, `SELECT COALESCE(MAX(row_no), 0) FROM storage_boxes WHERE column_id = $1`, columnID).Scan(&n)
	return n, err
}

// CreateBox inserts a box.
func (r *StorageRepository) CreateBox(ctx context.Context, b *domain.Box) error {
	return r.db.Q(ctx).QueryRow(ctx, `INSERT INTO storage_boxes (column_id, row_no, code, active) VALUES ($1,$2,$3,TRUE)
		RETURNING id, active, created_at, updated_at`, b.ColumnID, b.RowNo, b.Code).Scan(&b.ID, &b.Active, &b.CreatedAt, &b.UpdatedAt)
}

// GetBoxForUpdate loads and locks a box.
func (r *StorageRepository) GetBoxForUpdate(ctx context.Context, id int64) (*domain.Box, error) {
	var b domain.Box
	err := r.db.Q(ctx).QueryRow(ctx, `SELECT id, column_id, row_no, code, active, created_at, updated_at
		FROM storage_boxes WHERE id = $1 FOR UPDATE`, id).
		Scan(&b.ID, &b.ColumnID, &b.RowNo, &b.Code, &b.Active, &b.CreatedAt, &b.UpdatedAt)
	if database.IsNoRows(err) {
		return nil, domain.NotFoundError{Entity: "storage box"}
	}
	return &b, err
}

// UpdateBox saves active.
func (r *StorageRepository) UpdateBox(ctx context.Context, b *domain.Box) error {
	return r.db.Q(ctx).QueryRow(ctx, `UPDATE storage_boxes SET active=$2, updated_at=now() WHERE id=$1 RETURNING updated_at`,
		b.ID, b.Active).Scan(&b.UpdatedAt)
}

// StockInBox returns the quantity held in a box.
func (r *StorageRepository) StockInBox(ctx context.Context, boxID int64) (int64, error) {
	var n int64
	err := r.db.Q(ctx).QueryRow(ctx, `SELECT COALESCE(SUM(quantity),0) FROM stock_balances WHERE box_id = $1`, boxID).Scan(&n)
	return n, err
}

// StockInColumn returns the quantity held across a column.
func (r *StorageRepository) StockInColumn(ctx context.Context, columnID int64) (int64, error) {
	var n int64
	err := r.db.Q(ctx).QueryRow(ctx, `SELECT COALESCE(SUM(sb.quantity),0) FROM stock_balances sb
		JOIN storage_boxes b ON b.id = sb.box_id WHERE b.column_id = $1`, columnID).Scan(&n)
	return n, err
}
