package postgres

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/saayaon/stockbox-backend/internal/domain"
	"github.com/saayaon/stockbox-backend/internal/platform/database"
	"github.com/saayaon/stockbox-backend/pkg/civil"
)

// EntryRepository is the PostgreSQL implementation of the entry module's Repository.
type EntryRepository struct{ db *database.DB }

// NewEntryRepository returns a repository on db.
func NewEntryRepository(db *database.DB) *EntryRepository { return &EntryRepository{db: db} }

const entryCols = `e.id, e.entry_date, e.item_type_id, e.box_id, e.direction, e.quantity, e.note, e.client_request_id,
	e.created_by, e.created_at, e.updated_by, e.updated_at, e.deleted_by, e.deleted_at`

func scanEntry(row pgx.Row, extra ...any) (*domain.Entry, error) {
	var e domain.Entry
	var date time.Time
	var dir string
	dest := append([]any{&e.ID, &date, &e.ItemTypeID, &e.BoxID, &dir, &e.Quantity, &e.Note, &e.ClientRequestID,
		&e.CreatedBy, &e.CreatedAt, &e.UpdatedBy, &e.UpdatedAt, &e.DeletedBy, &e.DeletedAt}, extra...)
	if err := row.Scan(dest...); err != nil {
		if database.IsNoRows(err) {
			return nil, domain.ErrEntryNotFound
		}
		return nil, err
	}
	e.EntryDate, e.Direction = civil.FromTime(date), domain.Direction(dir)
	return &e, nil
}

// FindByClientIDs returns existing entries with those client request ids.
func (r *EntryRepository) FindByClientIDs(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]*domain.Entry, error) {
	out := map[uuid.UUID]*domain.Entry{}
	if len(ids) == 0 {
		return out, nil
	}
	// Sent as text so it also works with the simple protocol (Supabase transaction pooler).
	strs := make([]string, len(ids))
	for i, id := range ids {
		strs[i] = id.String()
	}
	rows, err := r.db.Q(ctx).Query(ctx, `SELECT `+entryCols+` FROM stock_entries e WHERE e.client_request_id = ANY($1::uuid[])`, strs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		e, err := scanEntry(rows)
		if err != nil {
			return nil, err
		}
		out[e.ClientRequestID] = e
	}
	return out, rows.Err()
}

func (r *EntryRepository) states(ctx context.Context, sql string, ids []int64) (map[int64]domain.RefState, error) {
	out := map[int64]domain.RefState{}
	rows, err := r.db.Q(ctx).Query(ctx, sql, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var active bool
		if err := rows.Scan(&id, &active); err != nil {
			return nil, err
		}
		out[id] = domain.RefState{Exists: true, Active: active}
	}
	return out, rows.Err()
}

// TypeStates reports, per item type, whether it and its item are active.
func (r *EntryRepository) TypeStates(ctx context.Context, ids []int64) (map[int64]domain.RefState, error) {
	return r.states(ctx, `SELECT t.id, t.active AND i.active FROM item_types t JOIN items i ON i.id = t.item_id WHERE t.id = ANY($1::bigint[])`, ids)
}

// BoxStates reports, per box, whether it and its column are active.
func (r *EntryRepository) BoxStates(ctx context.Context, ids []int64) (map[int64]domain.RefState, error) {
	return r.states(ctx, `SELECT b.id, b.active AND c.active FROM storage_boxes b JOIN storage_columns c ON c.id = b.column_id WHERE b.id = ANY($1::bigint[])`, ids)
}

// LockBalances implements Repository.
func (r *EntryRepository) LockBalances(ctx context.Context, pairs []domain.BalancePair) error {
	sorted := append([]domain.BalancePair(nil), pairs...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Less(sorted[j]) })
	q := r.db.Q(ctx)
	for i, p := range sorted {
		if i > 0 && p == sorted[i-1] {
			continue
		}
		if _, err := q.Exec(ctx, `INSERT INTO stock_balances (item_type_id, box_id, quantity) VALUES ($1,$2,0) ON CONFLICT DO NOTHING`,
			p.ItemTypeID, p.BoxID); err != nil {
			return err
		}
		if _, err := q.Exec(ctx, `SELECT 1 FROM stock_balances WHERE item_type_id = $1 AND box_id = $2 FOR UPDATE`,
			p.ItemTypeID, p.BoxID); err != nil {
			return err
		}
	}
	return nil
}

// Insert adds an entry.
func (r *EntryRepository) Insert(ctx context.Context, e *domain.Entry) error {
	return r.db.Q(ctx).QueryRow(ctx, `
		INSERT INTO stock_entries (id, entry_date, item_type_id, box_id, direction, quantity, note, client_request_id, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING created_at`,
		e.ID, e.EntryDate.Time(), e.ItemTypeID, e.BoxID, string(e.Direction), e.Quantity, e.Note, e.ClientRequestID, e.CreatedBy,
	).Scan(&e.CreatedAt)
}

// GetForUpdate loads and locks an entry.
func (r *EntryRepository) GetForUpdate(ctx context.Context, id uuid.UUID) (*domain.Entry, error) {
	return scanEntry(r.db.Q(ctx).QueryRow(ctx, `SELECT `+entryCols+` FROM stock_entries e WHERE e.id = $1 FOR UPDATE`, id))
}

// Update saves the editable fields.
func (r *EntryRepository) Update(ctx context.Context, e *domain.Entry) error {
	_, err := r.db.Q(ctx).Exec(ctx, `UPDATE stock_entries SET entry_date=$2, item_type_id=$3, box_id=$4, direction=$5,
		quantity=$6, note=$7, updated_by=$8, updated_at=$9 WHERE id=$1`,
		e.ID, e.EntryDate.Time(), e.ItemTypeID, e.BoxID, string(e.Direction), e.Quantity, e.Note, e.UpdatedBy, e.UpdatedAt)
	return err
}

// SoftDelete marks an entry deleted.
func (r *EntryRepository) SoftDelete(ctx context.Context, id uuid.UUID, by int64, at time.Time) error {
	_, err := r.db.Q(ctx).Exec(ctx, `UPDATE stock_entries SET deleted_by=$2, deleted_at=$3 WHERE id=$1 AND deleted_at IS NULL`, id, by, at)
	return err
}

// FirstShortfall implements Repository. The running total covers every day, and only the
// days from `from` onward are checked, because earlier days did not change.
func (r *EntryRepository) FirstShortfall(ctx context.Context, p domain.BalancePair, from civil.Date) (*domain.Shortfall, error) {
	var date time.Time
	var bal int64
	err := r.db.Q(ctx).QueryRow(ctx, `
		WITH daily AS (
			SELECT entry_date, SUM(CASE direction WHEN 'IN' THEN quantity ELSE -quantity END) AS delta
			FROM stock_entries
			WHERE item_type_id = $1 AND box_id = $2 AND deleted_at IS NULL
			GROUP BY entry_date
		), running AS (
			SELECT entry_date, SUM(delta) OVER (ORDER BY entry_date) AS balance FROM daily
		)
		SELECT entry_date, balance FROM running WHERE entry_date >= $3 AND balance < 0 ORDER BY entry_date LIMIT 1`,
		p.ItemTypeID, p.BoxID, from.Time()).Scan(&date, &bal)
	if database.IsNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &domain.Shortfall{Date: civil.FromTime(date), Balance: bal}, nil
}

// RecomputeBalance sets the balance from the ledger.
func (r *EntryRepository) RecomputeBalance(ctx context.Context, p domain.BalancePair) error {
	_, err := r.db.Q(ctx).Exec(ctx, `
		UPDATE stock_balances SET updated_at = now(), quantity = (
			SELECT COALESCE(SUM(CASE direction WHEN 'IN' THEN quantity ELSE -quantity END), 0)
			FROM stock_entries WHERE item_type_id = $1 AND box_id = $2 AND deleted_at IS NULL)
		WHERE item_type_id = $1 AND box_id = $2`, p.ItemTypeID, p.BoxID)
	return err
}

const viewSelect = `SELECT ` + entryCols + `, i.id, i.name, i.unit, t.name, b.code, u.name
	FROM stock_entries e
	JOIN item_types t ON t.id = e.item_type_id
	JOIN items i ON i.id = t.item_id
	JOIN storage_boxes b ON b.id = e.box_id
	JOIN users u ON u.id = e.created_by`

func scanView(row pgx.Row) (*domain.EntryView, error) {
	var v domain.EntryView
	e, err := scanEntry(row, &v.ItemID, &v.ItemName, &v.Unit, &v.ItemTypeName, &v.BoxCode, &v.CreatedByName)
	if err != nil {
		return nil, err
	}
	v.Entry = *e
	return &v, nil
}

// Get returns one entry with names.
func (r *EntryRepository) Get(ctx context.Context, id uuid.UUID) (*domain.EntryView, error) {
	return scanView(r.db.Q(ctx).QueryRow(ctx, viewSelect+` WHERE e.id = $1`, id))
}

// List returns entries newest first.
func (r *EntryRepository) List(ctx context.Context, f domain.EntryFilter) ([]domain.EntryView, error) {
	sql := viewSelect + ` WHERE TRUE`
	var args []any
	add := func(cond string, v any) {
		args = append(args, v)
		sql += fmt.Sprintf(" AND "+cond, len(args))
	}
	if !f.IncludeDeleted {
		sql += " AND e.deleted_at IS NULL"
	}
	if !f.From.IsZero() {
		add("e.entry_date >= $%d", f.From.Time())
	}
	if !f.To.IsZero() {
		add("e.entry_date <= $%d", f.To.Time())
	}
	if f.ItemID > 0 {
		add("i.id = $%d", f.ItemID)
	}
	if f.ItemTypeID > 0 {
		add("e.item_type_id = $%d", f.ItemTypeID)
	}
	if f.BoxID > 0 {
		add("e.box_id = $%d", f.BoxID)
	}
	if f.Direction != "" {
		add("e.direction = $%d", string(f.Direction))
	}
	if f.CreatedBy > 0 {
		add("e.created_by = $%d", f.CreatedBy)
	}
	if c := f.Page.After; c != nil {
		id, err := uuid.Parse(c.ID)
		if err != nil {
			return nil, err
		}
		args = append(args, c.At, id)
		sql += fmt.Sprintf(" AND (e.created_at, e.id) < ($%d, $%d)", len(args)-1, len(args))
	}
	args = append(args, f.Page.Limit+1)
	sql += fmt.Sprintf(" ORDER BY e.created_at DESC, e.id DESC LIMIT $%d", len(args))

	rows, err := r.db.Q(ctx).Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.EntryView
	for rows.Next() {
		v, err := scanView(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *v)
	}
	return out, rows.Err()
}
