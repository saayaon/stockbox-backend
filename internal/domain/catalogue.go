package domain

import "time"

// Items (such as "Dye") have types (such as "A", "B"). Both are deactivated, never
// deleted, so old entries keep their meaning.

// Item is a kind of stock.
type Item struct {
	ID        int64      `json:"id"`
	Name      string     `json:"name"`
	Unit      string     `json:"unit"`
	Active    bool       `json:"active"`
	Types     []ItemType `json:"types"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}

// ItemType is a variant of an item. Stock is counted per type.
type ItemType struct {
	ID        int64     `json:"id"`
	ItemID    int64     `json:"item_id"`
	Name      string    `json:"name"`
	Active    bool      `json:"active"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}
