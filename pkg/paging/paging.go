// Package paging implements opaque keyset cursors ordered by (created_at DESC, id DESC).
package paging

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"time"
)

// ErrInvalidCursor is returned for a cursor that cannot be decoded. Transport code turns
// it into the API's validation error, so this package stays free of HTTP concerns.
var ErrInvalidCursor = errors.New("invalid cursor")

// DefaultLimit and MaxLimit bound page sizes.
const (
	DefaultLimit = 50
	MaxLimit     = 200
)

// Cursor is the position after the last row of a page.
type Cursor struct {
	At time.Time `json:"t"`
	ID string    `json:"i"`
}

// Encode returns the cursor as an opaque string.
func (c Cursor) Encode() string {
	b, _ := json.Marshal(c)
	return base64.RawURLEncoding.EncodeToString(b)
}

// Decode parses a cursor; an empty string means the first page.
func Decode(s string) (*Cursor, error) {
	if s == "" {
		return nil, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return nil, ErrInvalidCursor
	}
	var c Cursor
	if err := json.Unmarshal(raw, &c); err != nil || c.ID == "" {
		return nil, ErrInvalidCursor
	}
	return &c, nil
}

// Request is a page request.
type Request struct {
	After *Cursor
	Limit int
}

// Page is a page of results with the cursor for the next one ("" at the end).
type Page[T any] struct {
	Items      []T    `json:"items"`
	NextCursor string `json:"next_cursor,omitempty"`
}

// Build trims rows fetched with Limit+1 and computes the next cursor.
func Build[T any](rows []T, limit int, key func(T) Cursor) Page[T] {
	p := Page[T]{Items: rows}
	if len(rows) > limit {
		p.Items = rows[:limit]
		p.NextCursor = key(rows[limit-1]).Encode()
	}
	if p.Items == nil {
		p.Items = []T{}
	}
	return p
}
