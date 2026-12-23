package domain

import (
	"fmt"
	"time"
)

// The storage layout is columns, each with numbered rows. Each (column, row) is a box
// with a code such as "A-R3". Boxes are deactivated, never deleted.

// Column is a storage column.
type Column struct {
	ID        int64     `json:"id"`
	Code      string    `json:"code"`
	Name      string    `json:"name"`
	Position  int       `json:"position"`
	Active    bool      `json:"active"`
	Boxes     []Box     `json:"boxes"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Box is one row of a column.
type Box struct {
	ID        int64     `json:"id"`
	ColumnID  int64     `json:"column_id"`
	RowNo     int       `json:"row_no"`
	Code      string    `json:"code"`
	Active    bool      `json:"active"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// BoxCode is the code of row n of a column.
func BoxCode(columnCode string, row int) string { return fmt.Sprintf("%s-R%d", columnCode, row) }
