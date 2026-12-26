package models

import (
	"github.com/TrieOH/ts/kit/values"

	"time"
	"uuid"
)

// @ The mechanism used to authenticate this identity.
type CredentialType string

const (
	TokenCredentialType  CredentialType = "token"
	APIKeyCredentialType CredentialType = "api_key"
)

// @ Request body for `/auth/register`.
type IDXRegisterInput struct {
	// @ User's email address.
	Email values.Email `json:"email" validate:"required" example:"user@example.com"`
	// @ User's password.
	Password values.Password `json:"password" validate:"required" example:"S3curePassw0rd!"`
	// Documents are the checkboxes of the scope's legal documents.
	// @ The checkboxes of the scope's legal documents, one per document.
	Documents []DocumentTick `json:"documents,omitempty" validate:"omitempty,max=10"`
	ProjectID *uuid.UUID     `json:"-"`
}

// @ Request body for `/auth/setup`, `/auth/register`, and
// @ `/auth/login`.
type IDXLoginInput struct {
	// @ User's email address.
	Email values.Email `json:"email" validate:"required" example:"admin@trieoh.com"`
	// @ User's password.
	Password  values.Password `json:"password" validate:"required" example:"S3curePassw0rd!"`
	ProjectID *uuid.UUID      `json:"-"`
}

// @ Request body for `POST /auth/verify-email`.
type VerifyEmailInput struct {
	// @ The HMAC JWT from the verification link.
	Token string `json:"token" validate:"required" example:"eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9..."`
}

// @ Request body for `POST /auth/resend-verification`.
type ResendVerificationInput struct {
	// @ Email address to (re)send the verification link to.
	Email values.Email `json:"email" validate:"required" example:"user@example.com"`
	// @ Project the actor belongs to. Omit for IdentityX itself.
	ProjectID *uuid.UUID `json:"project_id"`
}

// @ Request body for `POST /auth/forgot-password`.
type ForgotPasswordInput struct {
	// @ Email address to send the reset link to.
	Email values.Email `json:"email" validate:"required" example:"user@example.com"`
	// @ Project the actor belongs to. Omit for IdentityX itself.
	ProjectID *uuid.UUID `json:"project_id"`
}

// @ Request body for `POST /auth/reset-password`.
type ResetPasswordInput struct {
	// @ The HMAC JWT from the reset link.
	Token string `json:"token" validate:"required" example:"eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9..."`
	// @ New password.
	Password values.Password `json:"password" validate:"required" example:"S3curePassw0rd!"`
	// @ Also revokes the account's API keys. Default false.
	RevokeAPIKeys *bool `json:"revoke_api_keys"`
}

// EmailChangeTTL is how long dual-confirmation email change links stay valid.
const EmailChangeTTL = 24 * time.Hour

// @ Request body for `POST /auth/change-password`.
type ChangePasswordInput struct {
	// @ The actor's current password.
	CurrentPassword string `json:"current_password" validate:"required"`
	// @ The new password to set.
	NewPassword values.Password `json:"new_password" validate:"required"`
	// @ Also revokes the account's API keys. Default false.
	RevokeAPIKeys *bool `json:"revoke_api_keys"`
}

// @ Request body for `POST /auth/set-password`.
type SetPasswordInput struct {
	// @ The password to set.
	Password values.Password `json:"password" validate:"required" example:"S3curePassw0rd!"`
	// Documents are the checkboxes of the scope's legal documents. Only
	// what the account hasn't accepted yet needs one.
	// @ The checkboxes of the scope's legal documents, one per document.
	Documents []DocumentTick `json:"documents,omitempty" validate:"omitempty,max=10"`
}

// @ Request body for `POST /auth/change-email`.
type ChangeEmailInput struct {
	// @ The new email address to change to.
	NewEmail values.Email `json:"new_email" validate:"required" example:"new@example.com"`
}

// @ Request body for `POST /auth/change-email:confirm`.
type ConfirmEmailChangeInput struct {
	// @ Confirmation token from either the old-email or new-email link.
	Token string `json:"token" validate:"required"`
}

// @ Response body for `POST /auth/change-email:confirm`.
type ConfirmEmailChangeOutput struct {
	// @ True once both the current and new email addresses have confirmed and the
	// @ account email has been updated.
	Completed bool `json:"completed"`
	// @ True when the current (old) email address has confirmed the change.
	OldConfirmed bool `json:"old_confirmed"`
	// @ True when the new email address has confirmed the change.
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
