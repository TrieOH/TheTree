package models

import (
	"time"

	"wspr/internal/seal"
)

// StoredSecret is a secret as the database has it.
type StoredSecret struct {
	Name      string
	Sealed    seal.Sealed
	UpdatedAt time.Time
}

type Secret struct {
	Name      string    `json:"name"`
	UpdatedAt time.Time `json:"updated_at"`
	// Value is there only when asked for.
	Value *string `json:"value,omitempty"`
}

// ChangeSecretsInput is one write: all of it happens, or none.
type ChangeSecretsInput struct {
	Set    map[string]string `json:"set,omitempty"`
	Delete []string          `json:"delete,omitempty"`
}

type EnvironmentVersion struct {
	Version int64 `json:"version"`
}
