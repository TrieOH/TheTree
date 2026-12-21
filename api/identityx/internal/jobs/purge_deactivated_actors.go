package jobs

import (
	"context"
	"log/slog"

	"IdentityX/internal/audit"
	"IdentityX/internal/sqlc"
	"IdentityX/models"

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
	q     *sqlc.Queries
	tx    database.TxRunner
	audit *audit.Log
}

func NewPurgeDeactivatedActorsWorker(q *sqlc.Queries, tx database.TxRunner, log *audit.Log) *PurgeDeactivatedActorsWorker {
	return &PurgeDeactivatedActorsWorker{q: q, tx: tx, audit: log}
}

func (w *PurgeDeactivatedActorsWorker) Work(ctx context.Context, _ PurgeDeactivatedActorsArgs) error {
	ctx = audit.AsSystem(ctx)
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
		projects, err := q.DeleteDeactivatedPersonalProjectsByOwners(ctx, ids)
		if err != nil {
			return err
		}
		for i := range projects {
			err = w.audit.Record(ctx, audit.Event{
				Action: models.AuditProjectDeleted,
				Target: &projects[i].ID,
				Before: audit.Fields{"name": projects[i].Name, "brand_slug": projects[i].BrandSlug, "owner_id": projects[i].OwnerID},
			})
			if err != nil {
				return err
			}
		}
		actors, err := q.HardDeleteActorsByIDs(ctx, ids)
		if err != nil {
			return err
		}
		for i := range actors {
			err = w.audit.Record(ctx, audit.Event{
				Action:    models.AuditUserDeleted,
				Target:    &actors[i].ID,
				ProjectID: actors[i].ProjectID,
			})
			if err != nil {
				return err
			}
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
