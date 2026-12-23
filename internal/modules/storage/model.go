package storage

// Request bodies of the storage endpoints.

// ColumnInput creates or changes a column; nil fields are unchanged.
type ColumnInput struct {
	Code     *string `json:"code"`
	Name     *string `json:"name"`
	Position *int    `json:"position"`
	Active   *bool   `json:"active"`
	// Rows, on create only, adds that many rows straight away.
	Rows *int `json:"rows"`
}

// BoxInput changes a box.
type BoxInput struct {
	Active *bool `json:"active"`
}
