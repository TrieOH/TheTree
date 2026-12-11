package models

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
	"uuid"

	"IdentityX/errs"
)

// Subject represents the full 'sub' claim object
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
