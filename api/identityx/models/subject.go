package models

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
	"uuid"

	"IdentityX/gen/errs"
)

// Subject is the authenticated actor's identity, derived from an access token's
// "subject" claim or an API key's actor.
// @ The actor this identity resolves to.
type Subject struct {
	// @ Unique identifier of the actor.
	ID uuid.UUID `json:"id"`
	// @ Project this actor is scoped to, if any.
	ProjectID *uuid.UUID `json:"project_id"`
	// @ Actor's email address, if applicable for this actor type.
	Email *string   `json:"email" validate:"omitempty,email"`
	Type  ActorType `json:"type"`
	// @ When the actor's email was verified (via the verification link
	// @ or an OAuth provider). Null means unverified; downstream
	// @ applications decide what to do with it.
	VerifiedAt *time.Time `json:"verified_at"`
	// @ Arbitrary actor metadata, opaque to the API contract.
	Metadata *json.RawMessage `json:"metadata"`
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

// @ The credential used to authenticate this request.
type Credential struct {
	// @ Identifier of the credential, present for stateful credentials
	// @ (e.g. API keys). Null for stateless credentials (e.g. JWTs).
	ID   *uuid.UUID     `json:"id"` // Applicable for stateful credentials like api keys
	Type CredentialType `json:"type"`
	Raw  string         `json:"-"`
}

// @ Identity resolved from the current credential (session JWT or API
// @ key), returned by `/auth/introspect`.
type Identity struct {
	Sub  Subject    `json:"subject"`
	Cred Credential `json:"cred"`
	// HasPassword is whether the actor has a password: the inverse of the
	// token's password_setup_required claim for a JWT, from the actor row
	// for an API key.
	// @ Whether the actor has a password. False for a human that only
	// @ signs in with an OAuth provider (other authenticated routes then
	// @ answer 403 password-setup-required until `POST
	// @ /auth/set-password`) and for service and machine actors.
	HasPassword bool `json:"has_password"`
	// PasswordSetupRequired is the token's password_setup_required claim:
	// the password-setup gate holds this caller. False unless a JWT says
	// so, so an identity built elsewhere is never gated by accident.
	PasswordSetupRequired bool `json:"-"`
	// LegalAcceptanceRequired is whether the legal gate holds the caller.
	// Only introspect fills it in.
	// @ Whether the account is blocked until it accepts a legal document
	// @ in effect: other authenticated routes answer 403
	// @ legal-acceptance-overdue. Always false while enforcement is off.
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

// InPerson is whether it is a person, signed in. An API key acts for one, but
// can't decide what only they can, like taking over a project.
func (i *Identity) InPerson() bool {
	return i.Sub.Type == HumanActorType && i.Cred.Type == TokenCredentialType
}

// BackendOf is whether it is a service or machine of the project itself, which
// looks after its users. A user never is, whatever they sign in with.
func (i *Identity) BackendOf(projectID uuid.UUID) bool {
	return i.Sub.Type != HumanActorType && i.Sub.ProjectID != nil && *i.Sub.ProjectID == projectID
}

// IsPersonsKey is whether it is a person's API key. It tells who they are, but
// changes nothing about them here.
func (i *Identity) IsPersonsKey() bool {
	return i.Sub.Type == HumanActorType && i.Cred.Type == APIKeyCredentialType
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
