package postgres

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/saayaon/stockbox-backend/internal/domain"
	"github.com/saayaon/stockbox-backend/internal/platform/database"
	"github.com/saayaon/stockbox-backend/pkg/civil"
)

// SummaryRepository is the PostgreSQL implementation of the summary module's Repository.
type SummaryRepository struct{ db *database.DB }

// NewSummaryRepository returns a repository on db.
func NewSummaryRepository(db *database.DB) *SummaryRepository { return &SummaryRepository{db: db} }

const signed = `CASE e.direction WHEN 'IN' THEN e.quantity ELSE -e.quantity END`

const ledgerFrom = ` FROM stock_entries e
	JOIN item_types t ON t.id = e.item_type_id
	JOIN items i ON i.id = t.item_id
	JOIN storage_boxes b ON b.id = e.box_id
	JOIN storage_columns c ON c.id = b.column_id
	WHERE e.deleted_at IS NULL`

type sqlBuilder struct {
	sql  strings.Builder
	args []any
}

func (b *sqlBuilder) arg(v any) string {
	b.args = append(b.args, v)
	return fmt.Sprintf("$%d", len(b.args))
}

func (b *sqlBuilder) scope(s domain.SummaryScope, typeCol, boxCol string) {
	if s.ItemID > 0 {
		b.sql.WriteString(" AND i.id = " + b.arg(s.ItemID))
	}
	if s.ItemTypeID > 0 {
		b.sql.WriteString(" AND " + typeCol + " = " + b.arg(s.ItemTypeID))
	}
	if s.BoxID > 0 {
		b.sql.WriteString(" AND " + boxCol + " = " + b.arg(s.BoxID))
	}
}

// StockBefore sums the ledger before day.
func (r *SummaryRepository) StockBefore(ctx context.Context, s domain.SummaryScope, day civil.Date) (int64, error) {
	var b sqlBuilder
	b.sql.WriteString(`SELECT COALESCE(SUM(` + signed + `), 0)` + ledgerFrom)
	b.sql.WriteString(" AND e.entry_date < " + b.arg(day.Time()))
	b.scope(s, "e.item_type_id", "e.box_id")
	var n int64
	err := r.db.Q(ctx).QueryRow(ctx, b.sql.String(), b.args...).Scan(&n)
	return n, err
}

// Movements returns in and out per day with any movement.
func (r *SummaryRepository) Movements(ctx context.Context, s domain.SummaryScope, from, to civil.Date) ([]domain.DayMovement, error) {
	var b sqlBuilder
	b.sql.WriteString(`SELECT e.entry_date,
		COALESCE(SUM(e.quantity) FILTER (WHERE e.direction = 'IN'), 0),
		COALESCE(SUM(e.quantity) FILTER (WHERE e.direction = 'OUT'), 0)` + ledgerFrom)
	b.sql.WriteString(" AND e.entry_date BETWEEN " + b.arg(from.Time()) + " AND " + b.arg(to.Time()))
	b.scope(s, "e.item_type_id", "e.box_id")
	b.sql.WriteString(" GROUP BY e.entry_date ORDER BY e.entry_date")
	rows, err := r.db.Q(ctx).Query(ctx, b.sql.String(), b.args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.DayMovement
	for rows.Next() {
		var d time.Time
		var m domain.DayMovement
		if err := rows.Scan(&d, &m.In, &m.Out); err != nil {
			return nil, err
		}
		m.Date = civil.FromTime(d)
		out = append(out, m)
	}
	return out, rows.Err()
}

// groupCols returns the select and group-by columns for g, with t, i, b and c aliases.
func groupCols(g domain.GroupBy) (cols []string, order string) {
	switch g {
	case domain.ByItem:
		return []string{"i.id", "i.name", "i.unit"}, "lower(i.name), i.id"
	case domain.ByBox:
		return []string{"b.id", "b.code"}, "c.position, c.id, b.row_no"
	case domain.ByColumn:
		return []string{"c.id", "c.code"}, "c.position, c.id"
	default:
		return []string{"i.id", "i.name", "i.unit", "t.id", "t.name"}, "lower(i.name), i.id, lower(t.name), t.id"
	}
}

func groupKeys(g domain.GroupBy) string {
	// Ordering columns must be grouped as well.
	switch g {
	case domain.ByBox:
		return "b.id, b.code, c.position, c.id, b.row_no"
	case domain.ByColumn:
		return "c.id, c.code, c.position"
	}
	cols, _ := groupCols(g)
	return strings.Join(cols, ", ")
}

func scanTargets(g domain.GroupBy, row *domain.SummaryRow) []any {
	switch g {
	case domain.ByItem:
		row.ItemID, row.ItemName, row.Unit = new(int64), new(string), new(string)
		return []any{row.ItemID, row.ItemName, row.Unit}
	case domain.ByBox:
		row.BoxID, row.BoxCode = new(int64), new(string)
		return []any{row.BoxID, row.BoxCode}
	case domain.ByColumn:
		row.ColumnID, row.ColumnCode = new(int64), new(string)
		return []any{row.ColumnID, row.ColumnCode}
	default:
		row.ItemID, row.ItemName, row.Unit, row.ItemTypeID, row.ItemTypeName = new(int64), new(string), new(string), new(int64), new(string)
		return []any{row.ItemID, row.ItemName, row.Unit, row.ItemTypeID, row.ItemTypeName}
	}
}

// OnDay returns closing stock on day, with that day's in and out, grouped by g.
func (r *SummaryRepository) OnDay(ctx context.Context, s domain.SummaryScope, day civil.Date, g domain.GroupBy) ([]domain.SummaryRow, error) {
	cols, order := groupCols(g)
	var b sqlBuilder
	d := b.arg(day.Time())
	b.sql.WriteString(`SELECT ` + strings.Join(cols, ", ") + `,
		COALESCE(SUM(e.quantity) FILTER (WHERE e.entry_date = ` + d + ` AND e.direction = 'IN'), 0) AS day_in,
		COALESCE(SUM(e.quantity) FILTER (WHERE e.entry_date = ` + d + ` AND e.direction = 'OUT'), 0) AS day_out,
		COALESCE(SUM(` + signed + `), 0) AS closing` + ledgerFrom)
	b.sql.WriteString(" AND e.entry_date <= " + d)
	b.scope(s, "e.item_type_id", "e.box_id")
	b.sql.WriteString(" GROUP BY " + groupKeys(g))
	b.sql.WriteString(` HAVING SUM(` + signed + `) <> 0 OR COUNT(*) FILTER (WHERE e.entry_date = ` + d + `) > 0`)
	b.sql.WriteString(" ORDER BY " + order)
	return r.grouped(ctx, b, g, true)
}

// Current returns current stock grouped by g, from the balances table.
func (r *SummaryRepository) Current(ctx context.Context, s domain.SummaryScope, g domain.GroupBy) ([]domain.SummaryRow, error) {
	cols, order := groupCols(g)
	var b sqlBuilder
	b.sql.WriteString(`SELECT ` + strings.Join(cols, ", ") + `, SUM(sb.quantity) AS quantity
		FROM stock_balances sb
		JOIN item_types t ON t.id = sb.item_type_id
		JOIN items i ON i.id = t.item_id
		JOIN storage_boxes b ON b.id = sb.box_id
		JOIN storage_columns c ON c.id = b.column_id
		WHERE sb.quantity > 0`)
	b.scope(s, "sb.item_type_id", "sb.box_id")
	b.sql.WriteString(" GROUP BY " + groupKeys(g) + " ORDER BY " + order)
	return r.grouped(ctx, b, g, false)
}

func (r *SummaryRepository) grouped(ctx context.Context, b sqlBuilder, g domain.GroupBy, withMovement bool) ([]domain.SummaryRow, error) {
	rows, err := r.db.Q(ctx).Query(ctx, b.sql.String(), b.args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.SummaryRow{}
	for rows.Next() {
		var row domain.SummaryRow
		dest := scanTargets(g, &row)
		if withMovement {
			row.In, row.Out = new(int64), new(int64)
			dest = append(dest, row.In, row.Out)
		}
		dest = append(dest, &row.Quantity)
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// Storage returns every active column and box with what it holds.
func (r *SummaryRepository) Storage(ctx context.Context) ([]domain.ColumnStock, error) {
	rows, err := r.db.Q(ctx).Query(ctx, `
		SELECT c.id, c.code, c.name, b.id, b.code, b.row_no,
		       i.id, i.name, i.unit, t.id, t.name, sb.quantity
		FROM storage_columns c
		JOIN storage_boxes b ON b.column_id = c.id AND b.active
		LEFT JOIN stock_balances sb ON sb.box_id = b.id AND sb.quantity > 0
		LEFT JOIN item_types t ON t.id = sb.item_type_id
		LEFT JOIN items i ON i.id = t.item_id
		WHERE c.active
		ORDER BY c.position, c.id, b.row_no, lower(i.name), lower(t.name)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.ColumnStock{}
	for rows.Next() {
		var (
			colID, boxID           int64
			colCode, colName, code string
			rowNo                  int
			itemID, typeID, qty    *int64
			itemName, unit, tName  *string
		)
		if err := rows.Scan(&colID, &colCode, &colName, &boxID, &code, &rowNo, &itemID, &itemName, &unit, &typeID, &tName, &qty); err != nil {
			return nil, err
		}
		if len(out) == 0 || out[len(out)-1].ColumnID != colID {
			out = append(out, domain.ColumnStock{ColumnID: colID, Code: colCode, Name: colName, Boxes: []domain.BoxStock{}})
		}
		col := &out[len(out)-1]
		if len(col.Boxes) == 0 || col.Boxes[len(col.Boxes)-1].BoxID != boxID {
			col.Boxes = append(col.Boxes, domain.BoxStock{BoxID: boxID, Code: code, RowNo: rowNo, Contents: []domain.BoxContent{}})
		}
		box := &col.Boxes[len(col.Boxes)-1]
		if qty != nil {
			box.Contents = append(box.Contents, domain.BoxContent{ItemID: *itemID, ItemName: *itemName, Unit: *unit,
				ItemTypeID: *typeID, ItemTypeName: *tName, Quantity: *qty})
			box.Total += *qty
			col.Total += *qty
		}
	}
	return out, rows.Err()
}
