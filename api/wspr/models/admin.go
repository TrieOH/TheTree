package models

import (
	"time"
	"uuid"

	"github.com/TrieOH/ts/kit/types"
)

// Admin is the install's one super admin, and the owner it acts as.
type Admin struct {
	OwnerID      uuid.UUID
	Handle       string
	Email        string
	PasswordHash string
}

type LoginInput struct {
	Email types.Email `json:"email" validate:"required"`
	// @format password
	Password string `json:"password" validate:"required"`
}

type Session struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
}

type Me struct {
	Handle string `json:"handle" example:"sophia"`
}
