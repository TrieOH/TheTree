// Package audit_log is IdentityX's side of the audit log (ADR-0029), and the four
// views over it. The kit's engine writes the entries, and this package says what
// they hold. Every feature records through its Log and nothing else writes the
// table: it knows who is acting and from where, and keeps only the values an
// action allows.
package audit_log

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"IdentityX/gen/db"
	"IdentityX/models"

	kitaudit "github.com/TrieOH/ts/kit/audit"
	libjobs "github.com/TrieOH/ts/kit/jobs"
)

// How long entries are kept.
const (
	RoutineMonths  = 6
	ImportantYears = 5
)

var errUnknownAction = errors.New("audit: action has no rule in the catalog")

// Fields are the values an entry compares, by name. Only those the action's
// rule allows are stored; the rest show as redacted.
type Fields = kitaudit.Fields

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
type Log = kitaudit.Log[Event, models.AuditEntry]

func NewLog(queries *db.DB, jobs libjobs.Enqueuer) *Log {
	return &Log{Queue: jobs, Entry: newEntry, Insert: func(ctx context.Context, e models.AuditEntry) error {
		return queries.InsertAuditEntry(ctx, db.InsertAuditEntryParams{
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
	}}
}

type systemKey struct{}

// AsSystem marks what runs in ctx as done by IdentityX itself: boot, a job,
// or a side effect whose cause the entry's readers must not learn.
func AsSystem(ctx context.Context) context.Context {
	return context.WithValue(ctx, systemKey{}, true)
}

// Cutoffs are the times before which routine and important entries expire.
func Cutoffs(now time.Time) (routineBefore, importantBefore time.Time) {
	return now.AddDate(0, -RoutineMonths, 0), now.AddDate(-ImportantYears, 0, 0)
}

func newEntry(ctx context.Context, e Event, failed bool) (models.AuditEntry, error) {
	r, ok := catalog[e.Action]
	if !ok {
		return models.AuditEntry{}, fmt.Errorf("%w: %s", errUnknownAction, e.Action)
	}
	before, after, err := kitaudit.Stored(e.Before, e.After, r.fields)
	if err != nil {
		return models.AuditEntry{}, fmt.Errorf("%s: %w", e.Action, err)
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
		Before:         before,
		After:          after,
	}
	if failed {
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
	client := models.ClientOf(ctx, scope)
	entry.IP = client.IP
	entry.UserAgent = client.UserAgent
	if entry.UserAgent != nil {
		entry.UserAgent = new(kitaudit.MaskTaxIDs(*entry.UserAgent))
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
