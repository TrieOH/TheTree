package models

import (
	"time"
	"uuid"
)

type ServiceKey struct {
	ID        uuid.UUID  `json:"id"`
	Name      string     `json:"name"                 example:"informd"`
	CreatedAt time.Time  `json:"created_at"`
	RevokedAt *time.Time `json:"revoked_at,omitempty"`
}

type CreateServiceKeyInput struct {
	// @ To tell the keys apart.
	Name string `json:"name" validate:"required,max=100" example:"informd"`
}

// CreatedServiceKey is the only time the key itself is shown.
type CreatedServiceKey struct {
	ServiceKey

	// @ The service key. It can't be shown again.
	Key string `json:"key"`
}

// Bundle is an environment's secrets, encrypted for one service key.
type Bundle struct {
	KeyID   uuid.UUID `json:"key_id"`
	Version int64     `json:"version"`
	// @ AES-256-GCM, with the nonce in front.
	Ciphertext []byte `json:"ciphertext"`
}
