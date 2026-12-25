// Package models is what WSPR's API takes and answers, as far as this command
// uses it. The API's spec is api/wspr/api-spec.yml.
package models

import (
	"time"
	"uuid"
)

type LoginInput struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type Session struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
}

type Me struct {
	Handle string `json:"handle"`
}

type Project struct {
	Owner string `json:"owner"`
	Slug  string `json:"slug"`
}

type CreateProjectInput struct {
	Slug string `json:"slug"`
}

type Environment struct {
	Slug string `json:"slug"`
}

type CreateEnvironmentInput struct {
	Slug string `json:"slug"`
}

type Secret struct {
	Name string `json:"name"`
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

type ServiceKey struct {
	ID        uuid.UUID  `json:"id"`
	Name      string     `json:"name"`
	CreatedAt time.Time  `json:"created_at"`
	RevokedAt *time.Time `json:"revoked_at,omitempty"`
}

type CreateServiceKeyInput struct {
	Name string `json:"name"`
}

// CreatedServiceKey is the only time the key itself is shown.
type CreatedServiceKey struct {
	ServiceKey

	Key string `json:"key"`
}

// Bundle is an environment's secrets, encrypted for one service key.
type Bundle struct {
	KeyID      uuid.UUID `json:"key_id"`
	Version    int64     `json:"version"`
	Ciphertext []byte    `json:"ciphertext"`
}
