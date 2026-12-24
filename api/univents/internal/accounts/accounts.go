// Package accounts finds people's IdentityX accounts.
package accounts

import (
	"context"
	"errors"
	"strings"
	"uuid"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
)

// ErrNotFound is what Finder answers for an account that isn't there.
var ErrNotFound = errors.New("identityx: no such account")

// Finder finds IdentityX accounts by email or ID.
type Finder interface {
	GetByEmail(ctx context.Context, email string) (*idx.Actor, error)
	GetByID(ctx context.Context, id uuid.UUID) (*idx.Actor, error)
}

type sdk struct{ actors *idx.ActorService }

// New is a Finder that asks IdentityX.
func New(actors *idx.ActorService) Finder { return sdk{actors} } //nolint:ireturn // tests have their own

func (s sdk) GetByEmail(ctx context.Context, email string) (*idx.Actor, error) {
	return named(s.actors.GetByEmail(ctx, email))
}

func (s sdk) GetByID(ctx context.Context, id uuid.UUID) (*idx.Actor, error) {
	return named(s.actors.GetByID(ctx, id))
}

func named(actor *idx.Actor, err error) (*idx.Actor, error) {
	if err != nil {
		if idx.IsNotFound(err) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return actor, nil
}

// Email is an address as registrations keep it.
func Email(raw string) string { return strings.TrimSpace(strings.ToLower(raw)) }

// VerifiedEmail is the address an account has proven, "" when it has none. An
// email-only gift may only go to whoever proves the address it was sent to.
func VerifiedEmail(actor *idx.Actor) string {
	if actor.Email == nil || actor.VerifiedAt == nil {
		return ""
	}
	return Email(*actor.Email)
}
