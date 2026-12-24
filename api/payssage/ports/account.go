package ports

import (
	"context"
	"time"
	"uuid"
)

type AccountRepo interface {
	LockWallets(ctx context.Context, actorID uuid.UUID) error
	// Wallets are the names of someone's own wallets, and of those with
	// something in progress.
	Wallets(ctx context.Context, actorID uuid.UUID) (all, inProgress []string, err error)
	// Close deletes someone's own wallets as of at, but one, and Reopen brings
	// those back.
	Close(ctx context.Context, actorID uuid.UUID, at time.Time, exceptWallet uuid.UUID) error
	Reopen(ctx context.Context, actorID uuid.UUID) error
	IsClosed(ctx context.Context, actorID uuid.UUID) (bool, error)
	ListToCheck(ctx context.Context, exceptWallet uuid.UUID) ([]uuid.UUID, error)
	MarkChecked(ctx context.Context, actorID uuid.UUID) error
	Forget(ctx context.Context) error
}

// AccountProvider is IdentityX, where the account itself is.
type AccountProvider interface {
	// Deactivate closes the account the session belongs to.
	Deactivate(ctx context.Context, session string) error
	// DeactivatedAt is nil for an account in use.
	DeactivatedAt(ctx context.Context, actorID uuid.UUID) (*time.Time, error)
}
