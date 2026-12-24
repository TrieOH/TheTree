// Package envwrite is the one way to change an environment. Everything that
// changes what a bundle holds, or who has one, goes through it.
package envwrite

import (
	"context"
	"uuid"

	"wspr/internal/sqlc"

	"github.com/TrieOH/ts/kit/database"
)

type Writer struct {
	DB *sqlc.DB
	Tx database.TxRunner
}

// Write runs change with the environment locked, and moves it to the next
// version. It all commits together, or none of it does. Writes to the same
// environment wait for each other, so every one gets its own version.
func (w Writer) Write(ctx context.Context, environmentID uuid.UUID, change func(ctx context.Context) error) (version int64, err error) {
	err = w.Locked(ctx, environmentID, func(ctx context.Context, current int64) error {
		err := change(ctx)
		if err != nil {
			return err
		}
		version = current + 1
		return w.DB.SetEnvironmentVersion(ctx, sqlc.SetEnvironmentVersionParams{ID: environmentID, Version: version})
	})
	if err != nil {
		return 0, err
	}
	return version, nil
}

// Locked runs change with the environment locked at its current version. It's
// for adding or revoking a service key, which changes no secret.
func (w Writer) Locked(ctx context.Context, environmentID uuid.UUID, change func(ctx context.Context, version int64) error) error {
	return w.Tx.WithinTx(ctx, func(ctx context.Context) error {
		version, err := w.DB.LockEnvironment(ctx, environmentID)
		if err != nil {
			return err
		}
		return change(ctx, version)
	})
}
