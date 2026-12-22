package jobs

import (
	"context"
	"log/slog"
	"uuid"

	"IdentityX/internal/audit"
	"IdentityX/internal/features/moderation"
	"IdentityX/internal/keyedhash"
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
	hash  *keyedhash.Hasher
}

func NewPurgeDeactivatedActorsWorker(q *sqlc.Queries, tx database.TxRunner, log *audit.Log, hash *keyedhash.Hasher) *PurgeDeactivatedActorsWorker {
	return &PurgeDeactivatedActorsWorker{q: q, tx: tx, audit: log, hash: hash}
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
		err = w.closeLegalAcceptances(ctx, q, ids)
		if err != nil {
			return err
		}
		err = w.keepBannedOut(ctx, ids)
		if err != nil {
			return err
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

// closeLegalAcceptances keeps the acceptances of the accounts about to go,
// the users of their projects included, with a keyed hash of the last email
// in place of the account (ADR-0030).
func (w *PurgeDeactivatedActorsWorker) closeLegalAcceptances(ctx context.Context, q *sqlc.Queries, ids []uuid.UUID) error {
	accounts, err := q.ListPurgedActorsWithLegalAcceptances(ctx, ids)
	if err != nil {
		return err
	}
	for _, account := range accounts {
		var hash *string
		if account.Email != nil {
			hash = new(w.hash.Email(*account.Email))
		}
		err = q.CloseLegalAcceptances(ctx, sqlc.CloseLegalAcceptancesParams{ActorID: account.ID, LastEmailHash: hash})
		if err != nil {
			return err
		}
	}
	return nil
}

// keepBannedOut hashes once more the emails and linked sign-ins of the
// banned accounts about to go, so that what changed since their ban stays out
// too. A ban doesn't delay the purge.
func (w *PurgeDeactivatedActorsWorker) keepBannedOut(ctx context.Context, ids []uuid.UUID) error {
	store := moderation.NewRepo(w.q)
	banned, err := store.ActiveUserBans(ctx, ids)
	if err != nil {
		return err
	}
	for actorID, banID := range banned {
		err = moderation.KeepIdentities(ctx, store, w.hash, banID, actorID)
		if err != nil {
			return err
		}
	}
	return nil
}
