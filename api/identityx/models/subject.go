package models

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
	"uuid"

	"IdentityX/errs"
)

// Subject is the authenticated actor's identity, derived from an access token's
// "subject" claim or an API key's actor.
type Subject struct {
	ID         uuid.UUID        `json:"id"`
	ProjectID  *uuid.UUID       `json:"project_id"`
	Email      *string          `json:"email"`
	Type       ActorType        `json:"type"`
	VerifiedAt *time.Time       `json:"verified_at"`
	Metadata   *json.RawMessage `json:"metadata"`
}

func SubjectFromAccessSub(sub *AccessSub) Subject {
	return Subject{
		ID:         sub.ID,
		ProjectID:  sub.ProjectID,
		Email:      sub.Email,
		Type:       sub.Type,
		VerifiedAt: sub.VerifiedAt,
		Metadata:   sub.Metadata,
	}
}

type Credential struct {
	ID   *uuid.UUID     `json:"id"` // Applicable for stateful credentials like api keys
	Type CredentialType `json:"type"`
	Raw  string         `json:"-"`
}

type Identity struct {
	Sub  Subject    `json:"subject"`
	Cred Credential `json:"cred"`
	// HasPassword is whether the actor has a password: the inverse of the
	// token's password_setup_required claim for a JWT, from the actor row
	// for an API key.
	HasPassword bool `json:"has_password"`
	// PasswordSetupRequired is the token's password_setup_required claim:
	// the password-setup gate holds this caller. False unless a JWT says
	// so, so an identity built elsewhere is never gated by accident.
	PasswordSetupRequired bool `json:"-"`
	// LegalAcceptanceRequired is whether the legal gate holds the caller.
	// Only introspect fills it in.
	LegalAcceptanceRequired bool `json:"legal_acceptance_required"`
	// LegalAcceptanceDue is the token's legal_acceptance_due claim.
	LegalAcceptanceDue *time.Time `json:"-"`
}

// LegalAcceptanceOverdue reports whether the identity is a human whose token
// names a legal deadline that has passed. Whether it still holds is the
// gate's to check.
func (i *Identity) LegalAcceptanceOverdue(now time.Time) bool {
	return i.LegalAcceptanceDue != nil && !now.Before(*i.LegalAcceptanceDue) &&
		i.Cred.Type == TokenCredentialType && i.Sub.Type == HumanActorType
}

// NeedsPasswordSetup reports whether the identity is a human signed in
// with a token minted while it had no password.
func (i *Identity) NeedsPasswordSetup() bool {
	return i.PasswordSetupRequired && i.Cred.Type == TokenCredentialType && i.Sub.Type == HumanActorType
}

type contextKey string

const identityContextKey contextKey = "identity"

func WithIdentity(ctx context.Context, identity *Identity) context.Context {
	return context.WithValue(ctx, identityContextKey, identity)
}

const accessTokenContextKey contextKey = "access_token"

// WithAccessToken puts the raw access token the request authenticated with
// in ctx, for the operations that act on the token itself (logout).
func WithAccessToken(ctx context.Context, token string) context.Context {
	return context.WithValue(ctx, accessTokenContextKey, token)
}

// RequireAccessToken is the raw access token the request authenticated
// with, or ErrInvalidAccessToken when it didn't authenticate with one.
func RequireAccessToken(ctx context.Context) (string, error) {
	token, _ := ctx.Value(accessTokenContextKey).(string)
	if token == "" {
		return "", errs.ErrInvalidAccessToken
	}
	return token, nil
}

func RequireIdentity(ctx context.Context) (*Identity, error) {
	val := ctx.Value(identityContextKey)
	if val == nil {
		return nil, errs.ErrNoIdentity
	}
	id, ok := val.(*Identity)
	if !ok {
		return nil, fmt.Errorf("invalid identity type, was: %T", val)
	}
	return id, nil
}
