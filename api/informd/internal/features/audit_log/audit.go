// Package audit_log is Informd's side of the audit log: who did what, to what,
// when, from where, and if it worked (ADR-0057). The kit's engine writes the
// entries, and this package says what they hold. Nothing else writes them, and
// none of them ever holds an answer to a form.
package audit_log

import (
	"context"
	"slices"
	"time"
	"uuid"

	"Informd/gen/db"
	"Informd/internal/rules/authz"
	"Informd/models"

	idx "github.com/TrieOH/TheTree/sdk/go/IdentityX"
	kitaudit "github.com/TrieOH/ts/kit/audit"
	"github.com/TrieOH/ts/kit/httpserver"
	libjobs "github.com/TrieOH/ts/kit/jobs"
)

// Fields are the values an entry shows, by name. Only the ones in allowed are
// saved.
type Fields = kitaudit.Fields

// Event is what happened. Who did it, and from where, come from the context.
type Event struct {
	Action         models.AuditAction
	Target         *uuid.UUID
	FormID         *uuid.UUID
	GroupID        *uuid.UUID
	NamespaceID    *uuid.UUID
	OrganizationID *uuid.UUID
	// Before and After are the two sides of a change. With both, only what
	// differs is kept.
	Before, After Fields
}

// At is the event as one in a place.
func At(place models.Place, event Event) Event {
	event.OrganizationID, event.NamespaceID, event.GroupID, event.FormID = place.OrganizationID, place.NamespaceID, place.GroupID, place.FormID
	return event
}

// Log writes entries. A nil one records nothing, for tests of something else.
type Log = kitaudit.Log[Event, models.AuditEntry]

func NewLog(queries *db.DB, jobs libjobs.Enqueuer) *Log {
	return &Log{Queue: jobs, Entry: entryOf, Insert: func(ctx context.Context, e models.AuditEntry) error {
		return queries.AppendAuditEntry(ctx, db.AppendAuditEntryParams{
			ID: e.ID, OccurredAt: e.OccurredAt, Action: e.Action, Important: e.Important, Failed: e.Failed,
			ActorKind: e.ActorKind, ActorID: e.ActorID, KeyName: e.KeyName, ClaimedUser: e.ClaimedUser, Ip: e.IP, TargetID: e.TargetID,
			FormID: e.FormID, GroupID: e.GroupID, NamespaceID: e.NamespaceID, OrganizationID: e.OrganizationID, Before: e.Before, After: e.After,
		})
	}}
}

// routine are the everyday actions, kept for 6 months. Every other one is
// important, and kept for 5 years.
var routine = []models.AuditAction{models.AuditFormEdited, models.AuditResponseTagged}

// allowed are the only fields whose values are saved. Never list an answer, a
// secret, an email or a CPF.
var allowed = []string{"anonymous", "audience", "once", "closes_at", "copy_of", "count", "editable", "email_copy", "max_responses", "opens_at", "external_id", "group_id", "name", "namespace_id", "offered_by", "to_group_id", "to_namespace_id", "to_organization_id", "event_types", "paused", "role", "secret_version", "sites", "version"}

func entryOf(ctx context.Context, event Event, failed bool) (models.AuditEntry, error) {
	before, after, err := kitaudit.Stored(event.Before, event.After, allowed)
	if err != nil {
		return models.AuditEntry{}, err
	}
	entry := models.AuditEntry{
		ID: uuid.NewV7(), OccurredAt: time.Now(), Action: event.Action, Important: !slices.Contains(routine, event.Action), Failed: failed,
		ActorKind: models.AuditActorInformd, TargetID: event.Target, FormID: event.FormID, GroupID: event.GroupID, NamespaceID: event.NamespaceID, OrganizationID: event.OrganizationID,
		Before: before, After: after,
	}
	if key := authz.Key(ctx); key != nil {
		entry.ActorKind, entry.ActorID, entry.KeyName = models.AuditActorKey, &key.ID, kitaudit.Clean(key.Name)
		entry.ClaimedUser = kitaudit.Clean(authz.ClaimedUser(ctx))
	} else {
		ident, err := idx.RequireIdentity(ctx)
		if err != nil {
			return entry, nil //nolint:nilerr // nobody's address belongs on what Informd does itself
		}
		entry.ActorKind, entry.ActorID = models.AuditActorPerson, &ident.Sub.ID
	}
	entry.IP = httpserver.ClientFrom(ctx).Address("")
	return entry, nil
}
