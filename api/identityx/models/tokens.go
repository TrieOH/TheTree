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
	AccessToken      string    `json:"access_token"`
	RefreshToken     string    `json:"refresh_token"`
	AccessExpiresAt  time.Time `json:"access_expires_at"`
	RefreshExpiresAt time.Time `json:"refresh_expires_at"`
	Domain           string    `json:"domain"`
	// HasPassword is false for an account that has to set a password
	// before using other authenticated routes.
	HasPassword bool `json:"has_password"`
}

type UserTokensResponse struct {
	AccessTokenString  string    `json:"access_token_string"`
	RefreshTokenString string    `json:"refresh_token_string"`
	AccessExpiresAt    time.Time `json:"access_expires_at"`
	RefreshExpiresAt   time.Time `json:"refresh_expires_at"`
	Domain             string    `json:"domain"`
}

func (r *UserTokensOutput) ToResponse() UserTokensResponse {
	return UserTokensResponse{
		AccessTokenString:  r.AccessToken,
		RefreshTokenString: r.RefreshToken,
		AccessExpiresAt:    r.AccessExpiresAt,
		RefreshExpiresAt:   r.RefreshExpiresAt,
		Domain:             r.Domain,
	}
}
