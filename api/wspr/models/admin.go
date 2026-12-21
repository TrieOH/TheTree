package models

import (
	"time"
	"uuid"
)

// Admin represents an admin user.
type Admin struct {
	ID        uuid.UUID `json:"id"`
	Email     string    `json:"email"`
	CreatedAt time.Time `json:"created_at"`
}

type AdminLoginInput struct {
	Email    string `json:"email" validate:"required,email"`
	Password string `json:"password" validate:"required"`
}

type AdminLoginResponse struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
}

type IdxConfig struct {
	Issuer         string    `json:"issuer"`
	JwksURL        string    `json:"jwks_url"`
	ProjectID      uuid.UUID `json:"project_id"`
	ServiceActorID uuid.UUID `json:"service_actor_id"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type SetIdxConfigInput struct {
	Issuer         string    `json:"issuer" validate:"required"`
	JwksURL        string    `json:"jwks_url" validate:"required"`
	ProjectID      uuid.UUID `json:"project_id" validate:"required"`
	ServiceActorID uuid.UUID `json:"service_actor_id" validate:"required"`
	APIKey         string    `json:"api_key" validate:"required"`
}

type CallerIdentity struct {
	Kind          string    `json:"kind"`
	Email         string    `json:"email"`
	EmailVerified bool      `json:"email_verified"`
	ActorID       uuid.UUID `json:"actor_id"`
}
