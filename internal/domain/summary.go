package domain

import "github.com/saayaon/stockbox-backend/pkg/civil"

// Summaries answer read-only questions about stock: daily movement and closing stock over
// a range, stock on a given day, current stock, and what each box holds.

// GroupBy chooses how rows are grouped.
type GroupBy string

// Groupings.
const (
	ByItem   GroupBy = "item"
	ByType   GroupBy = "type"
	ByBox    GroupBy = "box"
	ByColumn GroupBy = "column"
)

// SummaryScope narrows a summary to an item, a type or a box. Zero means all.
type SummaryScope struct {
	ItemID     int64
	ItemTypeID int64
	BoxID      int64
}

// DayTotals is one day of the daily summary.
type DayTotals struct {
	Date    civil.Date `json:"date"`
	In      int64      `json:"in"`
	Out     int64      `json:"out"`
	Closing int64      `json:"closing"`
}

// Daily is the movement and closing stock for each day of a range.
type Daily struct {
	From    civil.Date  `json:"from"`
	To      civil.Date  `json:"to"`
	Opening int64       `json:"opening"`
	Days    []DayTotals `json:"days"`
	Closing int64       `json:"closing"`
}

// SummaryRow is one group of a grouped summary. Only the fields of the grouping are set.
type SummaryRow struct {
	ItemID       *int64  `json:"item_id,omitempty"`
	ItemName     *string `json:"item_name,omitempty"`
	Unit         *string `json:"unit,omitempty"`
	ItemTypeID   *int64  `json:"item_type_id,omitempty"`
	ItemTypeName *string `json:"item_type_name,omitempty"`
	ColumnID     *int64  `json:"column_id,omitempty"`
	ColumnCode   *string `json:"column_code,omitempty"`
	BoxID        *int64  `json:"box_id,omitempty"`
	BoxCode      *string `json:"box_code,omitempty"`
	In           *int64  `json:"in,omitempty"`
	Out          *int64  `json:"out,omitempty"`
	Quantity     int64   `json:"quantity"`
}

// BoxContent is one item type held in a box.
type BoxContent struct {
	ItemID       int64  `json:"item_id"`
	ItemName     string `json:"item_name"`
	Unit         string `json:"unit"`
	ItemTypeID   int64  `json:"item_type_id"`
	ItemTypeName string `json:"item_type_name"`
	Quantity     int64  `json:"quantity"`
}

// BoxStock is a box and what it holds.
type BoxStock struct {
	BoxID    int64        `json:"box_id"`
	Code     string       `json:"code"`
	RowNo    int          `json:"row_no"`
	Total    int64        `json:"total"`
	Contents []BoxContent `json:"contents"`
}

// ColumnStock is a column and its boxes.
type ColumnStock struct {
	ColumnID int64      `json:"column_id"`
	Code     string     `json:"code"`
	Name     string     `json:"name"`
	Total    int64      `json:"total"`
	Boxes    []BoxStock `json:"boxes"`
}

// DayMovement is the in and out of one day.
type DayMovement struct {
	Date    civil.Date
	In, Out int64
}
