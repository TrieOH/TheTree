// Package audit is Payssage's side of the audit log: who did what, to what,
// when, from where, and if it worked (ADR-0048). The kit's engine writes the
// entries, and this package says what they hold. Nothing else writes them.
package audit

import (
	"context"
	"net/netip"
	"slices"
	"time"
	"uuid"

	"payssage/internal/authz"
	"payssage/internal/sqlc"
	"payssage/models"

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
	WalletID       *uuid.UUID
	OrganizationID *uuid.UUID
	// Before and After are the two sides of a change. With both, only what
	// differs is kept.
	Before, After Fields
}

// Log writes entries. A nil one records nothing, for tests of something else.
type Log = kitaudit.Log[Event, models.AuditEntry]

func New(db *sqlc.DB, jobs libjobs.Enqueuer) *Log {
	return &Log{Jobs: jobs, Entry: entryOf, Insert: func(ctx context.Context, e models.AuditEntry) error {
		return db.AppendAuditEntry(ctx, sqlc.AppendAuditEntryParams{
			ID: e.ID, OccurredAt: e.OccurredAt, Action: e.Action, Important: e.Important, Failed: e.Failed,
			ActorKind: e.ActorKind, ActorID: e.ActorID, KeyName: e.KeyName, ClaimedUser: e.ClaimedUser, Ip: e.IP,
			TargetID: e.TargetID, WalletID: e.WalletID, OrganizationID: e.OrganizationID, Before: e.Before, After: e.After,
		})
	}}
}

const CleanupJob = "audit.cleanup"

func entryOf(ctx context.Context, event Event, failed bool) (models.AuditEntry, error) {
	before, after, err := kitaudit.Stored(event.Before, event.After, allowed)
	if err != nil {
		return models.AuditEntry{}, err
	}
	entry := models.AuditEntry{
		ID: uuid.NewV7(), OccurredAt: time.Now(), Action: event.Action, Important: !slices.Contains(routine, event.Action), Failed: failed,
		ActorKind: models.AuditActorPayssage, TargetID: event.Target, WalletID: event.WalletID, OrganizationID: event.OrganizationID,
		Before: before, After: after,
	}
	who := authz.Who(ctx)
	switch {
	case who.Key != nil:
		entry.ActorKind, entry.ActorID, entry.KeyName = models.AuditActorKey, &who.Key.ID, kitaudit.Clean(who.Key.Name)
	case who.Person != nil:
		entry.ActorKind, entry.ActorID = models.AuditActorPerson, who.Person
	default:
		return entry, nil // nobody's address belongs on what Payssage does itself
	}
	entry.ClaimedUser, entry.IP = kitaudit.Clean(who.ClaimedUser), address(httpserver.ClientFrom(ctx).Peer)
	return entry, nil
}

// workerEgress is what Cloudflare reports when one of our own websites calls:
// it says nothing about who is behind it.
var workerEgress = netip.MustParseAddr("2a06:98c0:3600::103")

func address(raw string) string {
	ip, err := netip.ParseAddr(raw)
	if err != nil {
		withPort, _ := netip.ParseAddrPort(raw)
		ip = withPort.Addr()
	}
	if !ip.IsValid() || ip == workerEgress {
		return ""
	}
	return ip.Unmap().String()
}
