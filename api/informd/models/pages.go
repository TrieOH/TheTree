package models

import "uuid"

// Page is a part of a list, the newest first.
type Page[T any] struct {
	Items []T `json:"items"`
	// NextCursor asks for the older ones. Nil when there are none.
	// @ Send it as `cursor` for the older ones. Null when there are none.
	NextCursor *uuid.UUID `json:"next_cursor"`
}

const (
	defaultPage = 50
	maxPage     = 200
)

// NewPage reads a page: limit is how many the caller asked for, and read gets
// one more than that, to know if there are others.
func NewPage[T any](limit *int, id func(*T) uuid.UUID, read func(limit int) ([]T, error)) (*Page[T], error) {
	size := defaultPage
	if limit != nil {
		size = min(max(*limit, 1), maxPage)
	}
	items, err := read(size + 1)
	if err != nil {
		return nil, err
	}
	page := &Page[T]{Items: items}
	if len(items) > size {
		page.Items = items[:size]
		page.NextCursor = new(id(&items[size-1]))
	}
	return page, nil
}
