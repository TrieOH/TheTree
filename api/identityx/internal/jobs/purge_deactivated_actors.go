package jobs

import (
	"context"
	"log/slog"

	"IdentityX/internal/sqlc"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/telemetry"
)

// PurgeDeactivatedActorsArgs triggers the daily LGPD permanent purge of
// accounts whose 30-day deactivation grace window has expired.
type PurgeDeactivatedActorsArgs struct{}

func (PurgeDeactivatedActorsArgs) Kind() string { return "purge_deactivated_actors" }

// PurgeDeactivatedActorsWorker permanently deletes deactivated actors past the
// 30-day grace period along with their paused personal projects.
type PurgeDeactivatedActorsWorker struct {
	q  *sqlc.Queries
	tx database.TxRunner
}

func NewPurgeDeactivatedActorsWorker(q *sqlc.Queries, tx database.TxRunner) *PurgeDeactivatedActorsWorker {
	return &PurgeDeactivatedActorsWorker{q: q, tx: tx}
}

func (w *PurgeDeactivatedActorsWorker) Work(ctx context.Context, _ PurgeDeactivatedActorsArgs) error {
	var purged int
	err := w.tx.WithinTx(ctx, func(ctx context.Context) error {
		q := database.Queries(ctx, w.q)
		ids, err := q.ListDeactivatedActorIDsPastGrace(ctx)
		if err != nil {
			return err
		}
		if len(ids) == 0 {
			return nil
		}
		err = q.DeleteDeactivatedPersonalProjectsByOwners(ctx, ids)
		if err != nil {
			return err
		}
		err = q.HardDeleteActorsByIDs(ctx, ids)
		if err != nil {
			return err
		}
		purged = len(ids)
		return nil
	})
	if err != nil {
		return err
	}
	if purged > 0 {
		telemetry.Log().InfoContext(ctx, "purged deactivated actors past LGPD grace window",
			slog.Int("count", purged),
		)
	}
	return nil
}
