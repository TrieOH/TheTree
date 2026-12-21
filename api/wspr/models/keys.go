package models

import (
	"time"
	"uuid"

	"wspr/internal/seal"
)

type ServiceKey struct {
	ID        uuid.UUID  `json:"id"`
	Name      string     `json:"name"`
	CreatedAt time.Time  `json:"created_at"`
	RevokedAt *time.Time `json:"revoked_at,omitempty"`
}

// NewServiceKey is what storing a key takes. The key itself isn't in it.
type NewServiceKey struct {
	ID, EnvironmentID uuid.UUID
	Name              string
	LookupHash        []byte
	BundleKey         seal.Sealed
}

type CreateServiceKeyInput struct {
	Name string `json:"name" validate:"required,max=100"`
}

// CreatedServiceKey is the only time the key itself is shown.
type CreatedServiceKey struct {
	ServiceKey

	Key string `json:"key"`
}

// KeyWithSecrets is everything a key's bundle is made of, from one moment.
type KeyWithSecrets struct {
	KeyID, EnvironmentID uuid.UUID
	BundleKey            seal.Sealed
	Version              int64
	Secrets              []StoredSecret
}

// Bundle is an environment's secrets, encrypted for one service key.
type Bundle struct {
	KeyID      uuid.UUID `json:"key_id"`
	Version    int64     `json:"version"`
	Ciphertext []byte    `json:"ciphertext"`
}
