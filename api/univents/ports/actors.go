package ports

import (
	"context"
	"errors"
	"uuid"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
)

// ActorResolver resolves IdentityX accounts by email or ID, returning
// ErrActorNotFound when absent.
type ActorResolver interface {
	GetByEmail(ctx context.Context, email string) (*idx.Actor, error)
	GetByID(ctx context.Context, id uuid.UUID) (*idx.Actor, error)
}

var ErrActorNotFound = errors.New("identityx: no account for email")
