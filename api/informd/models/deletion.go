package models

import (
	"time"
	"uuid"
)

// @ What deleting something erases, and when.
type Deletion struct {
	Namespaces int64 `json:"namespaces"`
	Groups     int64 `json:"groups"`
	Forms      int64 `json:"forms"`
	Responses  int64 `json:"responses"`
	Files      int64 `json:"files"`
	// @ 30 days after it's deleted. Until then it can be restored.
	ErasedAt time.Time `json:"erased_at"`
}

// Deletable is something that is or could be deleted.
type Deletable struct {
	Name      string     `json:"name"`
	DeletedAt *time.Time `json:"deleted_at"`
	// InsideDeleted says if what it's in was deleted too.
	InsideDeleted bool `json:"inside_deleted"`
}

// @ Something you deleted, or can restore.
type DeletedThing struct {
	// @ `organization`, `namespace`, `group` or `form`.
	Kind      string    `json:"kind"       example:"form"`
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	DeletedAt time.Time `json:"deleted_at"`
}
