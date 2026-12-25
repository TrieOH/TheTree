package models

import (
	"encoding/json"
	"time"
	"uuid"

	"github.com/golang-jwt/jwt/v5"
)

type AccessSub struct {
	ID         uuid.UUID  `json:"id"`
	ProjectID  *uuid.UUID `json:"project_id"`
	Email      *string    `json:"email"`
	Type       ActorType  `json:"type"`
	VerifiedAt *time.Time `json:"verified_at"`
	// Domain is the project's verified domain, absent when it has none.
	Domain   *string          `json:"domain,omitempty"`
	Metadata *json.RawMessage `json:"metadata"`
	// PasswordSetupRequired marks a human minted while it had no password
	// (OAuth-only). The password-setup gate refuses such a token outside its
	// allowlist, re-reading the actor only then, so a password set since is
	// honoured at once. Omitted (false) for everyone else, which keeps
	// tokens and downstream verifiers unchanged.
	PasswordSetupRequired bool `json:"password_setup_required,omitempty"`
	// LegalAcceptanceDue marks a human minted while a published version of
	// its scope's legal documents wasn't accepted, with when that version
	// takes effect (ADR-0031). The legal gate only looks further once it's
	// past. Omitted for everyone else.
	LegalAcceptanceDue *time.Time `json:"legal_acceptance_due,omitempty"`
}

type AccessClaims struct {
	jwt.RegisteredClaims

	Sub AccessSub `json:"subject"`
}

type RefreshSub struct {
	ID        uuid.UUID  `json:"id"`
	ProjectID *uuid.UUID `json:"project_id"`
	AccessJTI uuid.UUID  `json:"access_jti"`
}

type RefreshClaims struct {
	jwt.RegisteredClaims

	Sub RefreshSub `json:"subject"`
}

type UserTokensOutput struct {
	// @ Ed25519-signed JWT carrying the actor identity.
	AccessToken string `json:"access_token"`
	// @ JWT used to obtain a fresh token pair via /auth/refresh.
	RefreshToken string `json:"refresh_token"`
	// @ Expiration timestamp of the access token.
	AccessExpiresAt time.Time `json:"access_expires_at"`
	// @ Expiration timestamp of the refresh token.
	RefreshExpiresAt time.Time `json:"refresh_expires_at"`
	// @ Cookie domain the frontend should bind tokens to.
	Domain string `json:"domain"`
	// HasPassword is false for an account that has to set a password
	// before using other authenticated routes.
	// @ Whether the account has a password. False for an account that
	// @ only signs in with an OAuth provider: every other authenticated
	// @ route answers 403 password-setup-required until it sets one
	// @ with `POST /auth/set-password`, so show the password prompt.
	HasPassword bool `json:"has_password"`
}
