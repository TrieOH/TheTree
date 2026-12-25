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
	return Subject(sub)
}

type Credential struct {
	ID   *uuid.UUID     `json:"id"`
	Type CredentialType `json:"type"`
	Raw  string         `json:"-"`
}

type Identity struct {
	Sub  Subject    `json:"subject"`
	Cred Credential `json:"cred"`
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
