package idx

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"
	"uuid"
)

type CredentialType string

const (
	TokenCredentialType  CredentialType = "token"
	APIKeyCredentialType CredentialType = "api_key"
)

// Subject is the authenticated actor's identity, derived from an access token's
// "subject" claim or an API key's actor.
type Subject struct {
	ID         uuid.UUID       `json:"id"`
	ProjectID  *uuid.UUID      `json:"project_id"`
	Email      *string         `json:"email"`
	Type       ActorType       `json:"type"`
	VerifiedAt *time.Time      `json:"verified_at"`
	Domain     *string         `json:"domain,omitempty"`
	Metadata   json.RawMessage `json:"metadata"`
}

func SubjectFromAccessSub(sub AccessSub) Subject {
	return Subject{
		ID:         sub.ID,
		ProjectID:  sub.ProjectID,
		Email:      sub.Email,
		Type:       sub.Type,
		VerifiedAt: sub.VerifiedAt,
		Domain:     sub.Domain,
		Metadata:   sub.Metadata,
	}
}

type Credential struct {
	ID   *uuid.UUID     `json:"id"`
	Type CredentialType `json:"type"`
	Raw  string         `json:"-"`
}

type Identity struct {
	Sub  Subject    `json:"subject"`
	Cred Credential `json:"cred"`
	// HasPassword is whether the caller has a password. False for services
	// and machines.
	HasPassword bool `json:"has_password"`
	// PasswordSetupRequired is the token's password_setup_required claim.
	// Read it with NeedsPasswordSetup.
	PasswordSetupRequired bool `json:"-"`
	// LegalAcceptanceRequired is whether IdentityX itself is blocking the
	// person until they accept its legal documents. Only Introspect fills it
	// in.
	LegalAcceptanceRequired bool `json:"legal_acceptance_required"`
	// LegalAcceptanceDue is the token's legal_acceptance_due claim, which
	// Introspect doesn't have. Read it with LegalAcceptanceOverdue.
	LegalAcceptanceDue *time.Time `json:"-"`
}

// IdentityFromClaims is the caller a verified access token stands for.
func IdentityFromClaims(claims *AccessClaims) *Identity {
	return &Identity{
		Sub:                   SubjectFromAccessSub(claims.Sub),
		Cred:                  Credential{Type: TokenCredentialType},
		HasPassword:           claims.Sub.Type == HumanActorType && !claims.Sub.PasswordSetupRequired,
		PasswordSetupRequired: claims.Sub.PasswordSetupRequired,
		LegalAcceptanceDue:    claims.Sub.LegalAcceptanceDue,
	}
}

// NeedsPasswordSetup reports whether the caller is a person who still has to
// set a password. From a token, it stays true until they refresh their
// session.
func (i *Identity) NeedsPasswordSetup() bool {
	return i.PasswordSetupRequired && i.isPerson()
}

// LegalAcceptanceOverdue reports whether the caller is a person whose token
// names a legal deadline that has passed. Check it on every request: a token
// can be signed before the deadline and used after it. It stays true until
// they accept and refresh their session, and doesn't know whether IdentityX's
// own enforcement is on.
func (i *Identity) LegalAcceptanceOverdue(now time.Time) bool {
	return i.LegalAcceptanceDue != nil && !now.Before(*i.LegalAcceptanceDue) && i.isPerson()
}

func (i *Identity) isPerson() bool {
	return i.Cred.Type == TokenCredentialType && i.Sub.Type == HumanActorType
}

type contextKey string

const identityContextKey contextKey = "identity"

func WithIdentity(ctx context.Context, identity *Identity) context.Context {
	return context.WithValue(ctx, identityContextKey, identity)
}

// ErrNoIdentity is RequireIdentity on a request no auth middleware
// authenticated. The Backends' error maps answer it with a 401.
var ErrNoIdentity = errors.New("this operation needs a signed-in caller; send a bearer token or an API key")

func RequireIdentity(ctx context.Context) (*Identity, error) {
	val := ctx.Value(identityContextKey)
	if val == nil {
		return nil, ErrNoIdentity
	}
	id, ok := val.(*Identity)
	if !ok {
		return nil, fmt.Errorf("idx: invalid identity type %T in context", val)
	}
	return id, nil
}
