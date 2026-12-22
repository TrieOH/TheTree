package jobs

import (
	"context"
	"errors"
	"log/slog"
	"time"
	"uuid"

	"IdentityX/internal/audit"
	"IdentityX/internal/cachetags"
	"IdentityX/internal/features/moderation"
	"IdentityX/internal/keyedhash"
	"IdentityX/internal/sqlc"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/database"
	libjobs "github.com/TrieOH/ts/kit/jobs"
	"github.com/TrieOH/ts/kit/telemetry"
	"github.com/jackc/pgx/v5"
)

// PurgeDeactivatedActorsArgs triggers the daily LGPD permanent purge of
// accounts whose 30-day deactivation grace window has expired, with their
// paused personal projects.
type PurgeDeactivatedActorsArgs struct{}

func (PurgeDeactivatedActorsArgs) Kind() string { return "purge_deactivated_actors" }

// EraseDeletedArgs erases for good the projects and organizations deleted
// ErasureDelay ago, with their users and everything that belongs to them.
type EraseDeletedArgs struct{}

func (EraseDeletedArgs) Kind() string { return "erase_deleted" }

// ErasureDelay is how long deactivated accounts, and deleted projects and
// organizations, stay before they are erased.
const ErasureDelay = 30 * 24 * time.Hour

// How an erasure goes. A run stops after eraseRunTime and queues the next
// one, so no delivery of the job lasts long, and each transaction deletes at
// most eraseBatch users.
const (
	eraseBatch   = 200
	eraseRunTime = 2 * time.Minute
)

// Eraser deletes data for good (ADR-0035). Every transaction checks again that
// what it deletes is past its day, and holds it locked, so running it twice,
// at once, or after a crash halfway changes nothing.
//
// What has a period of its own has no foreign key to what is erased, and
// stays: audit entries, legal acceptances, published legal documents,
// reports, and the bans of accounts of IdentityX.
type Eraser struct {
	q     *sqlc.Queries
	tx    database.TxRunner
	audit *audit.Log
	hash  *keyedhash.Hasher
	jobs  libjobs.Enqueuer

	now     func() time.Time
	batch   int
	runTime time.Duration
}

func NewEraser(q *sqlc.Queries, tx database.TxRunner, log *audit.Log, hash *keyedhash.Hasher, queue libjobs.Enqueuer) *Eraser {
	return &Eraser{q: q, tx: tx, audit: log, hash: hash, jobs: queue, now: time.Now, batch: eraseBatch, runTime: eraseRunTime}
}

// PurgeAccounts erases the accounts deactivated ErasureDelay ago, and what
// they leave behind.
func (e *Eraser) PurgeAccounts(ctx context.Context, args PurgeDeactivatedActorsArgs) error {
	r := e.start(ctx)
	r.accounts()
	r.deleted()
	return r.finish(args)
}

// EraseDeleted erases the projects and organizations deleted ErasureDelay ago.
func (e *Eraser) EraseDeleted(ctx context.Context, args EraseDeletedArgs) error {
	r := e.start(ctx)
	r.deleted()
	return r.finish(args)
}

// erasure is one run. What fails doesn't stop the rest.
type erasure struct {
	*Eraser

	ctx    context.Context //nolint:containedctx // it lives as long as the run
	before time.Time
	until  time.Time
	left   bool // the time was up before the end
	errs   []error

	users, projects, organizations int
}

func (e *Eraser) start(ctx context.Context) *erasure {
	now := e.now()
	return &erasure{Eraser: e, ctx: audit.AsSystem(ctx), before: now.Add(-ErasureDelay), until: now.Add(e.runTime)}
}

// finish reports the run. A run that failed is tried again by the queue, and
// one that ran out of time queues the next.
func (r *erasure) finish(next libjobs.Job) error {
	if r.users+r.projects+r.organizations > 0 {
		telemetry.Log().InfoContext(r.ctx, "erased data past its 30 days",
			slog.Int("users", r.users), slog.Int("projects", r.projects), slog.Int("organizations", r.organizations))
	}
	err := errors.Join(r.errs...)
	if err != nil || !r.left {
		return err
	}
	return r.jobs.Enqueue(r.ctx, next)
}

// stop reports whether the run has to end here.
func (r *erasure) stop() bool {
	if r.ctx.Err() == nil && r.now().Before(r.until) {
		return false
	}
	r.left = true
	return true
}

func (r *erasure) failed(what string, id uuid.UUID, err error) {
	if err == nil {
		return
	}
	telemetry.Log().ErrorContext(r.ctx, "could not erase data past its 30 days",
		slog.String("what", what), slog.String("id", id.String()), telemetry.Err(err))
	r.errs = append(r.errs, err)
}

// each runs one over what list returns.
func (r *erasure) each(what string, list func(context.Context, time.Time) ([]uuid.UUID, error), one func(uuid.UUID) error) {
	ids, err := list(r.ctx, r.before)
	r.failed(what, uuid.Nil(), err)
	for _, id := range ids {
		if r.stop() {
			return
		}
		r.failed(what, id, one(id))
	}
}

func (r *erasure) accounts() { r.each("account", r.q.ListAccountsToErase, r.account) }

// deleted goes through the projects first: an organization waits for its own.
func (r *erasure) deleted() {
	r.each("project", r.q.ListProjectsToErase, r.project)
	r.failed("users of erased projects", uuid.Nil(), r.orphans())
	r.each("organization", r.q.ListOrganizationsToErase, r.organization)
}

// ── accounts ──────────────────────────────────────────────────────────────

// account erases one deactivated account. Its paused personal projects are
// only marked as deleted here, long enough ago to be erased next: they can
// have too many users for one transaction.
func (r *erasure) account(id uuid.UUID) error {
	var erased int
	err := r.tx.WithinTx(r.ctx, func(ctx context.Context) error {
		q := database.Queries(ctx, r.q)
		account, err := q.LockAccountToErase(ctx, sqlc.LockAccountToEraseParams{ID: id, Before: r.before})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // it came back, or another run has it
		}
		if err != nil {
			return err
		}
		err = r.keepBannedOut(ctx, id)
		if err != nil {
			return err
		}
		projects, err := q.DeletePausedProjectsOf(ctx, sqlc.DeletePausedProjectsOfParams{OwnerID: &id, DeletedAt: *account.DeactivatedAt})
		if err != nil {
			return err
		}
		for i := range projects {
			err = q.DeleteProjectLegalIdentity(ctx, projects[i].ID)
			if err != nil {
				return err
			}
			err = r.audit.Record(ctx, audit.Event{
				Action: models.AuditProjectDeleted,
				Target: &projects[i].ID,
				Before: audit.Fields{"name": projects[i].Name, "brand_slug": projects[i].BrandSlug, "owner_id": projects[i].OwnerID},
			})
			if err != nil {
				return err
			}
		}
		err = q.DeleteNotificationsOfInvitations(ctx, sqlc.DeleteNotificationsOfInvitationsParams{InvitedBy: &id})
		if err != nil {
			return err
		}
		erased = 1
		return r.deleteUsers(ctx, q, []user{{id: id, email: account.Email}})
	})
	if err != nil {
		return err
	}
	r.users += erased
	return nil
}

// keepBannedOut hashes once more the emails and linked sign-ins of a banned
// account about to go, so that what changed since the ban stays out too. A
// ban doesn't delay the purge.
func (r *erasure) keepBannedOut(ctx context.Context, id uuid.UUID) error {
	store := moderation.NewRepo(r.q)
	banned, err := store.ActiveUserBans(ctx, []uuid.UUID{id})
	if err != nil {
		return err
	}
	banID, ok := banned[id]
	if !ok {
		return nil
	}
	return moderation.KeepIdentities(ctx, store, r.hash, banID, id)
}

type user struct {
	id    uuid.UUID
	email *string
}

// deleteUsers deletes accounts of any kind, in the caller's transaction. Their
// legal acceptances stay, with a keyed hash of the last email in place of the
// account, and their own period starts (ADR-0030).
func (r *erasure) deleteUsers(ctx context.Context, q *sqlc.Queries, users []user) error {
	ids := make([]uuid.UUID, len(users))
	for i, u := range users {
		ids[i] = u.id
		var hash *string
		if u.email != nil {
			hash = new(r.hash.Email(*u.email))
		}
		err := q.CloseLegalAcceptances(ctx, sqlc.CloseLegalAcceptancesParams{ActorID: u.id, LastEmailHash: hash})
		if err != nil {
			return err
		}
	}
	gone, err := q.HardDeleteActorsByIDs(ctx, ids)
	if err != nil {
		return err
	}
	for i := range gone {
		err = r.audit.Record(ctx, audit.Event{Action: models.AuditUserDeleted, Target: &gone[i].ID, ProjectID: gone[i].ProjectID})
		if err != nil {
			return err
		}
	}
	return nil
}

// ── projects and organizations ────────────────────────────────────────────

// project erases one deleted project: its users in batches, then the project
// itself, which takes the rest with it.
func (r *erasure) project(id uuid.UUID) error {
	for !r.stop() {
		var batch int
		var erased bool
		err := r.tx.WithinTx(r.ctx, func(ctx context.Context) error {
			q := database.Queries(ctx, r.q)
			project, err := q.LockProjectToErase(ctx, sqlc.LockProjectToEraseParams{ID: id, Before: r.before})
			if errors.Is(err, pgx.ErrNoRows) {
				return nil // it was restored, or another run has it
			}
			if err != nil {
				return err
			}
			rows, err := q.ListProjectActorsToErase(ctx, sqlc.ListProjectActorsToEraseParams{ProjectID: &id, Lim: r.batch})
			if err != nil {
				return err
			}
			if len(rows) > 0 {
				users := make([]user, len(rows))
				for i, row := range rows {
					users[i] = user{id: row.ID, email: row.Email}
				}
				batch = len(users)
				return r.deleteUsers(ctx, q, users)
			}
			erased = true
			return r.deleteProject(ctx, q, project)
		})
		if err != nil {
			return err
		}
		r.users += batch
		if erased {
			r.projects++
			r.forgetPublic(cachetags.Profiles(&id), cachetags.ProfileSchema(&id), cachetags.OAuthProviders(&id), cachetags.ProfilesByHandle)
		}
		if batch == 0 {
			return nil
		}
	}
	return nil
}

func (r *erasure) deleteProject(ctx context.Context, q *sqlc.Queries, project sqlc.LockProjectToEraseRow) error {
	err := q.DeleteProjectLegalNotices(ctx, project.ID)
	if err != nil {
		return err
	}
	err = q.DeleteNotificationsOfInvitations(ctx, sqlc.DeleteNotificationsOfInvitationsParams{ProjectID: &project.ID})
	if err != nil {
		return err
	}
	// Before the row goes: the entry takes the organization from it.
	err = r.audit.Record(ctx, audit.Event{
		Action: models.AuditProjectErased,
		Target: &project.ID,
		Before: audit.Fields{"name": project.Name, "brand_slug": project.BrandSlug},
	})
	if err != nil {
		return err
	}
	return q.HardDeleteProject(ctx, project.ID)
}

// orphans erases the users that projects erased before this job left behind.
func (r *erasure) orphans() error {
	for !r.stop() {
		var batch int
		err := r.tx.WithinTx(r.ctx, func(ctx context.Context) error {
			q := database.Queries(ctx, r.q)
			rows, err := q.ListOrphanedActorsToErase(ctx, r.batch)
			if err != nil || len(rows) == 0 {
				return err
			}
			users := make([]user, len(rows))
			for i, row := range rows {
				users[i] = user{id: row.ID, email: row.Email}
			}
			batch = len(users)
			return r.deleteUsers(ctx, q, users)
		})
		if err != nil || batch == 0 {
			return err
		}
		r.users += batch
	}
	return nil
}

func (r *erasure) organization(id uuid.UUID) error {
	var erased bool
	err := r.tx.WithinTx(r.ctx, func(ctx context.Context) error {
		q := database.Queries(ctx, r.q)
		org, err := q.LockOrganizationToErase(ctx, sqlc.LockOrganizationToEraseParams{ID: id, Before: r.before})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		err = q.DeleteNotificationsOfInvitations(ctx, sqlc.DeleteNotificationsOfInvitationsParams{OrganizationID: &id})
		if err != nil {
			return err
		}
		err = r.audit.Record(ctx, audit.Event{
			Action: models.AuditOrganizationErased,
			Target: &id,
			Before: audit.Fields{"name": org.Name},
		})
		if err != nil {
			return err
		}
		erased = true
		return q.HardDeleteOrganization(ctx, id)
	})
	if err != nil {
		return err
	}
	if erased {
		r.organizations++
	}
	return nil
}

// forgetPublic purges the edge cache. If it can't be queued the copies
// expire by themselves, which isn't worth failing for.
func (r *erasure) forgetPublic(tags ...string) {
	err := r.jobs.Enqueue(r.ctx, cachetags.PurgeArgs{Tags: tags})
	if err != nil {
		telemetry.Log().ErrorContext(r.ctx, "could not purge the edge cache after an erasure", telemetry.Err(err))
	}
}
