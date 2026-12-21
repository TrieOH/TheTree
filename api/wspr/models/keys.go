package models

import (
	"time"
	"uuid"
)

// Key is one service key's metadata.
type Key struct {
	ID            uuid.UUID  `json:"id"`
	EnvironmentID uuid.UUID  `json:"environment_id"`
	Name          string     `json:"name"`
	RevokedAt     *time.Time `json:"revoked_at,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
}

type CreateKeyInput struct {
	Name string `json:"name" validate:"required"`
}

type CreatedKey struct {
	Key
	RawKey string `json:"raw_key"`
}

type EncryptedBundle struct {
	KeyID      uuid.UUID `json:"key_id"`
	Version    int64     `json:"version"`
	Nonce      string    `json:"nonce"`
	Ciphertext string    `json:"ciphertext"`
}
