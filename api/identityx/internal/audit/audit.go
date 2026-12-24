// Package audit writes the audit log (ADR-0029). Every feature records
// through it and nothing else writes the table: it knows who is acting and
// from where, keeps only the values an action allows, and decides how an
// entry reaches the database.
//
// There are two ways in:
//
//   - Record, inside the transaction of the change it describes. Both commit
//     or neither does. Use it for every important action that succeeded.
//   - Observe, after the fact, for everything else: logins and other routine
//     events, and attempts that failed. It never fails the caller.
package audit

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"
	"uuid"

	"IdentityX/internal/clientinfo"
	"IdentityX/internal/sqlc"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/database"
	libjobs "github.com/TrieOH/ts/kit/jobs"
	"github.com/TrieOH/ts/kit/telemetry"
)

// How long entries are kept.
const (
	RoutineMonths  = 6
	ImportantYears = 5
)

// What Observe may cost the request, at worst. The insert is one short
// query; when it can't finish in time the entry goes to a job instead.
const (
	observeTimeout = 300 * time.Millisecond
	enqueueTimeout = time.Second
)

var (
	errNoTransaction = errors.New("audit: Record called outside a transaction; the entry would not commit with its change")
	errUnknownAction = errors.New("audit: action has no rule in the catalog")
)

// Fields are the values an entry compares, by name. Only those the action's
// rule allows are stored; the rest show as Redacted.
type Fields map[string]any

// Event is what happened. The actor, the IP and the user agent come from the
// context.
type Event struct {
	Action models.AuditAction
	// Target is the id of what the action was done to; its type is the
	// action's. Nil when it has none, or nobody knows it.
	Target *uuid.UUID
	// ProjectID and OrganizationID are the scopes the event belongs to, and
	// decide which views show it. A project's organization is filled in on
	// insert, and an event whose target is a project or an organization
	// belongs to it. Something a project must not learn about needs another
	// target type, and neither id.
	ProjectID      *uuid.UUID
	OrganizationID *uuid.UUID
	// Actor is who did it when the context carries no identity: a sign-up,
	// a login, a redeemed link.
	Actor *uuid.UUID
	// Failed marks an attempt that didn't go through.
	Failed bool
	// Before and After are the values on each side of a change. With both,
	// only the ones that differ are kept.
	Before Fields
	After  Fields
}

// ByUser is action done by the actor to its own account.
func ByUser(action models.AuditAction, actor *models.Actor) Event {
	return Event{Action: action, Target: &actor.ID, Actor: &actor.ID, ProjectID: actor.ProjectID}
}

// Log writes entries. A nil *Log records nothing, for the unit tests that
// aren't about it; Build refuses to start with one (see app.requireWiring).
type Log struct {
	db   *sqlc.DB
	jobs libjobs.Enqueuer
}

func New(db *sqlc.DB, jobs libjobs.Enqueuer) *Log { return &Log{db: db, jobs: jobs} }

type systemKey struct{}

// AsSystem marks what runs in ctx as done by IdentityX itself: boot, a job,
// or a side effect whose cause the entry's readers must not learn.
func AsSystem(ctx context.Context) context.Context {
	return context.WithValue(ctx, systemKey{}, true)
}

// Record writes the event in ctx's transaction, and fails without one. The
// caller returns its error, so a change never commits without its entry.
func (l *Log) Record(ctx context.Context, e Event) error {
	if l == nil {
		return nil
	}
	if ctx.Value(database.TxKeyValue) == nil {
		return fmt.Errorf("%w: %s", errNoTransaction, e.Action)
	}
	entry, err := newEntry(ctx, e)
	if err != nil {
		return err
	}
	err = l.Append(ctx, entry)
	if err != nil {
		return fmt.Errorf("record %s: %w", e.Action, err)
	}
	return nil
}

// Observe writes the event on its own, after what it describes happened:
// call it once the transaction has committed. It never fails or holds up the
// caller: a write that doesn't finish within observeTimeout is handed to a
// job, which retries it, and an entry that can't be queued either is logged
// as lost.
func (l *Log) Observe(ctx context.Context, e Event) {
	if l == nil {
		return
	}
	entry, err := newEntry(ctx, e)
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "audit entry lost", slog.String("action", string(e.Action)), telemetry.Err(err))
		return
	}
	// The client leaving must not lose the entry.
	ctx = context.WithoutCancel(database.WithoutTx(ctx))

	err = l.appendInTime(ctx, entry)
	if err == nil {
		return
	}
	queueErr := l.enqueue(ctx, entry)
	if queueErr != nil {
		// Neither the IP nor the user agent: logs leave this service.
		telemetry.Log().ErrorContext(ctx, "audit entry lost",
			slog.String("action", string(entry.Action)),
			slog.String("entry_id", entry.ID.String()),
			slog.Time("occurred_at", entry.OccurredAt),
			slog.Any("actor_id", entry.ActorID),
			slog.Any("target_id", entry.TargetID),
			telemetry.Err(errors.Join(err, queueErr)),
		)
		return
	}
	telemetry.Log().WarnContext(ctx, "audit entry queued: its write failed",
		slog.String("action", string(entry.Action)), slog.String("entry_id", entry.ID.String()), telemetry.Err(err))
}

func (l *Log) appendInTime(ctx context.Context, entry models.AuditEntry) error {
	ctx, cancel := context.WithTimeout(ctx, observeTimeout)
	defer cancel()
	return l.Append(ctx, entry)
}

func (l *Log) enqueue(ctx context.Context, entry models.AuditEntry) error {
	ctx, cancel := context.WithTimeout(ctx, enqueueTimeout)
	defer cancel()
	return l.jobs.Enqueue(ctx, libjobs.New(AppendJob, entry))
}

// AppendJob is the job that writes an entry Observe couldn't, its args.
const AppendJob = "audit.append"

// Append writes an entry that is ready, on the context's transaction when it
// carries one. Features don't call it. The entry's id makes a repeat
// harmless.
func (l *Log) Append(ctx context.Context, e models.AuditEntry) error {
	return l.db.InsertAuditEntry(ctx, sqlc.InsertAuditEntryParams{
		ID:             e.ID,
		OccurredAt:     e.OccurredAt,
		Action:         e.Action,
		Important:      e.Important,
		Outcome:        e.Outcome,
		ActorKind:      e.ActorKind,
		ActorID:        e.ActorID,
		ApiKeyID:       e.APIKeyID,
		TargetType:     e.TargetType,
		TargetID:       e.TargetID,
		ProjectID:      e.ProjectID,
		OrganizationID: e.OrganizationID,
		Ip:             e.IP,
		UserAgent:      e.UserAgent,
		Before:         e.Before,
		After:          e.After,
	})
}

// Cutoffs are the times before which routine and important entries expire.
func Cutoffs(now time.Time) (routineBefore, importantBefore time.Time) {
	return now.AddDate(0, -RoutineMonths, 0), now.AddDate(-ImportantYears, 0, 0)
}

func newEntry(ctx context.Context, e Event) (models.AuditEntry, error) {
	r, ok := catalog[e.Action]
	if !ok {
		return models.AuditEntry{}, fmt.Errorf("%w: %s", errUnknownAction, e.Action)
	}
	before, after := changes(e.Before, e.After)
	storedBefore, err := redact(before, r.fields)
	if err != nil {
		return models.AuditEntry{}, err
	}
	storedAfter, err := redact(after, r.fields)
	if err != nil {
		return models.AuditEntry{}, err
	}

	entry := models.AuditEntry{
		ID:             uuid.NewV7(),
		OccurredAt:     time.Now(),
		Action:         e.Action,
		Important:      r.important,
		Outcome:        models.AuditSuccess,
		TargetType:     r.target,
		TargetID:       e.Target,
		ProjectID:      e.ProjectID,
		OrganizationID: e.OrganizationID,
		Before:         storedBefore,
		After:          storedAfter,
	}
	if e.Failed {
		entry.Outcome = models.AuditFailure
	}
	if r.target == models.AuditTargetProject && entry.ProjectID == nil {
		entry.ProjectID = e.Target
	}
	if r.target == models.AuditTargetOrganization && entry.OrganizationID == nil {
		entry.OrganizationID = e.Target
	}
	setActor(ctx, &entry, e.Actor)
	return entry, nil
}

// setActor fills in who acted and from where. The system has no address:
// the request it ran in, if any, belongs to somebody else.
func setActor(ctx context.Context, entry *models.AuditEntry, explicit *uuid.UUID) {
	if ctx.Value(systemKey{}) != nil {
		entry.ActorKind = models.AuditActorSystem
		return
	}
	// A server may name its user's IP only in the scope of whoever acts: the
	// caller's, or the event's when nobody is signed in.
	ident, err := models.RequireIdentity(ctx)
	byCaller := err == nil && (explicit == nil || *explicit == ident.Sub.ID)
	scope := entry.ProjectID
	if byCaller {
		scope = ident.Sub.ProjectID
	}
	client := clientinfo.From(ctx, scope)
	entry.IP = client.IP
	entry.UserAgent = client.UserAgent
	if entry.UserAgent != nil {
		entry.UserAgent = new(taxID.ReplaceAllString(*entry.UserAgent, Redacted))
	}

	entry.ActorKind = models.AuditActorHuman
	entry.ActorID = explicit
	if !byCaller {
		return
	}
	entry.ActorID = &ident.Sub.ID
	switch {
	case ident.Cred.Type == models.APIKeyCredentialType:
		entry.ActorKind = models.AuditActorAPIKey
		entry.APIKeyID = ident.Cred.ID
	case ident.Sub.Type != models.HumanActorType:
		entry.ActorKind = models.AuditActorService
	}
}
