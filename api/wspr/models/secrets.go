package models

import "time"

type Secret struct {
	Name      string    `json:"name"       example:"DATABASE_URL"`
	UpdatedAt time.Time `json:"updated_at"`
	// Value is there only when asked for.
	// @ Only with `values=true`.
	Value *string `json:"value,omitempty"`
}

// ChangeSecretsInput is one write: all of it happens, or none.
type ChangeSecretsInput struct {
	// @ Values by name. A name works as an environment variable; a value has at most
	// @ 64 KiB.
	Set map[string]string `json:"set,omitempty"`
	// @ Names to delete. Each must exist.
	Delete []string `json:"delete,omitempty"`
}

type EnvironmentVersion struct {
	Version int64 `json:"version"`
}
