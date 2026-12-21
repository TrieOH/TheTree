package models

import (
	"time"
	"uuid"
)

// Admin is the install's one super admin, and the owner it acts as.
type Admin struct {
	OwnerID      uuid.UUID
	Handle       string
	Email        string
	PasswordHash string
}

type LoginInput struct {
	Email    string `json:"email"    validate:"required"`
	Password string `json:"password" validate:"required"`
}

type Session struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
}

// Me is who the caller is.
type Me struct {
	Handle string `json:"handle"`
}
