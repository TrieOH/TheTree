package models

import (
	"time"
	"uuid"
)

// Secret is one secret entry.
type Secret struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Value     string    `json:"value"`
	UpdatedAt time.Time `json:"updated_at"`
}

type SetSecretInput struct {
	Value string `json:"value"`
}

type ImportSecretsInput struct {
	Secrets map[string]string `json:"secrets" validate:"required"`
}

type ImportSecretsResponse struct {
	Count   int   `json:"count"`
	Version int64 `json:"version"`
}
