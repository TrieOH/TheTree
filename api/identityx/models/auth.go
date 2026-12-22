package models

import (
	"time"
	"uuid"
)

type CredentialType string

const (
	TokenCredentialType  CredentialType = "token"
	APIKeyCredentialType CredentialType = "api_key"
)

type IDXRegisterInput struct {
	Email    string
	Password string
	// Documents are the checkboxes of the scope's legal documents.
	Documents []DocumentTick
	ProjectID *uuid.UUID
}

type IDXLoginInput struct {
	Email     string `json:"email"`
	Password  string `json:"password"`
	ProjectID *uuid.UUID
}

type SetupInput struct {
	Email    string
	Password string
}

type VerifyEmailInput struct {
	Token string
}

type ResendVerificationInput struct {
	Email     string
	ProjectID *uuid.UUID
}

type ForgotPasswordInput struct {
	Email     string
	ProjectID *uuid.UUID
}

type ResetPasswordInput struct {
	Token    string
	Password string
}

// EmailChangeTTL is how long dual-confirmation email change links stay valid.
const EmailChangeTTL = 24 * time.Hour

type ChangePasswordInput struct {
	CurrentPassword string
	NewPassword     string
}

type SetPasswordInput struct {
	Password string
	// Documents are the checkboxes of the scope's legal documents. Only
	// what the account hasn't accepted yet needs one.
	Documents []DocumentTick
}

type ChangeEmailInput struct {
	NewEmail string
}

type ConfirmEmailChangeInput struct {
	Token string
}

type ConfirmEmailChangeOutput struct {
	Completed    bool `json:"completed"`
	OldConfirmed bool `json:"old_confirmed"`
	NewConfirmed bool `json:"new_confirmed"`
}

type EmailChangeRequest struct {
	ID             uuid.UUID  `json:"id"`
	ActorID        uuid.UUID  `json:"actor_id"`
	OldEmail       string     `json:"old_email"`
	NewEmail       string     `json:"new_email"`
	OldTokenHash   string     `json:"-"`
	NewTokenHash   string     `json:"-"`
	OldConfirmedAt *time.Time `json:"old_confirmed_at,omitempty"`
	NewConfirmedAt *time.Time `json:"new_confirmed_at,omitempty"`
	ExpiresAt      time.Time  `json:"expires_at"`
	CompletedAt    *time.Time `json:"completed_at,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
}
