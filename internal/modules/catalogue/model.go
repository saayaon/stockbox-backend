package catalogue

// Request bodies of the catalogue endpoints.

// ItemInput creates or changes an item; nil fields are unchanged.
type ItemInput struct {
	Name   *string `json:"name"`
	Unit   *string `json:"unit"`
	Active *bool   `json:"active"`
}

// TypeInput creates or changes an item type.
type TypeInput struct {
	Name   *string `json:"name"`
	Active *bool   `json:"active"`
}
