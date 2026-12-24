// Package audit writes the audit log: who did what, to what, when, from
// where, and if it worked (ADR-0048). Nothing else writes it.
//
//   - Record is for important actions: it joins the transaction of the change,
//     so both are saved together, or not at all.
//   - Observe is for everyday ones, after they happened. It never fails or
//     holds up the caller.
package audit

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/netip"
	"reflect"
	"regexp"
	"slices"
	"time"
	"uuid"

	"payssage/internal/authz"
	"payssage/internal/sqlc"
	"payssage/models"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/httpserver"
	libjobs "github.com/TrieOH/ts/kit/jobs"
	"github.com/TrieOH/ts/kit/telemetry"
)

// Fields are the values an entry shows, by name. Only the ones in allowed are
// saved.
type Fields map[string]any

// Event is what happened. Who did it, and from where, come from the context.
type Event struct {
	Action         models.AuditAction
	Target         *uuid.UUID
	WalletID       *uuid.UUID
	OrganizationID *uuid.UUID
	// Before and After are the two sides of a change. With both, only what
	// differs is kept.
	Before, After Fields

	failed bool
}

// Log writes entries. A nil one records nothing, for tests of something else.
type Log struct {
	DB   *sqlc.DB
	Jobs libjobs.Enqueuer
}

// Record writes an entry in the transaction ctx carries. The caller returns
// its error, so the change isn't saved without it.
func (l *Log) Record(ctx context.Context, event Event) error {
	if l == nil {
		return nil
	}
	if ctx.Value(database.TxKeyValue) == nil {
		return errors.New("audit: " + string(event.Action) + " recorded outside a transaction")
	}
	err := l.write(ctx, entryOf(ctx, event))
	if err != nil {
		return errors.New("record " + string(event.Action) + ": " + err.Error())
	}
	return nil
}

// FailedIf observes an action that didn't go through, when there is an err.
func (l *Log) FailedIf(ctx context.Context, err error, event Event) {
	if err != nil {
		event.failed = true
		l.Observe(ctx, event)
	}
}

const (
	observeTimeout = 300 * time.Millisecond
	enqueueTimeout = time.Second
)

// Observe writes an entry on its own. When the database takes too long, a job
// writes it later.
func (l *Log) Observe(ctx context.Context, event Event) {
	if l == nil {
		return
	}
	entry := entryOf(ctx, event)
	ctx = context.WithoutCancel(database.WithoutTx(ctx))
	quick, cancel := context.WithTimeout(ctx, observeTimeout)
	defer cancel()
	err := l.write(quick, entry)
	if err == nil {
		return
	}
	queued, cancel := context.WithTimeout(ctx, enqueueTimeout)
	defer cancel()
	err = errors.Join(err, l.Jobs.Enqueue(queued, AppendArgs{Entry: entry}))
	telemetry.Log().WarnContext(ctx, "audit entry not written at once",
		slog.String("action", string(entry.Action)), slog.String("entry_id", entry.ID.String()), telemetry.Err(err))
}

// AppendArgs writes an entry Observe couldn't. Its ID makes a repeat harmless.
type AppendArgs struct {
	Entry models.AuditEntry `json:"entry"`
}

func (AppendArgs) Kind() string { return "audit.append" }

func (l *Log) Append(ctx context.Context, args AppendArgs) error {
	return l.write(ctx, args.Entry)
}

func (l *Log) write(ctx context.Context, e models.AuditEntry) error {
	return l.DB.AppendAuditEntry(ctx, sqlc.AppendAuditEntryParams{
		ID: e.ID, OccurredAt: e.OccurredAt, Action: e.Action, Important: e.Important, Failed: e.Failed,
		ActorKind: e.ActorKind, ActorID: e.ActorID, KeyName: e.KeyName, ClaimedUser: e.ClaimedUser, Ip: e.IP,
		TargetID: e.TargetID, WalletID: e.WalletID, OrganizationID: e.OrganizationID, Before: e.Before, After: e.After,
	})
}

const CleanupJob = "audit.cleanup"

func (l *Log) Cleanup(ctx context.Context) error {
	return l.DB.DeleteExpiredAuditEntries(ctx)
}

func entryOf(ctx context.Context, event Event) models.AuditEntry {
	before, after := event.Before, event.After
	if before != nil && after != nil {
		before, after = differing(before, after), differing(after, before)
	}
	entry := models.AuditEntry{
		ID: uuid.NewV7(), OccurredAt: time.Now(), Action: event.Action, Important: !slices.Contains(routine, event.Action), Failed: event.failed,
		ActorKind: models.AuditActorPayssage, TargetID: event.Target, WalletID: event.WalletID, OrganizationID: event.OrganizationID,
		Before: stored(before), After: stored(after),
	}
	who := authz.Who(ctx)
	switch {
	case who.Key != nil:
		entry.ActorKind, entry.ActorID, entry.KeyName = models.AuditActorKey, &who.Key.ID, clean(who.Key.Name)
	case who.Person != nil:
		entry.ActorKind, entry.ActorID = models.AuditActorPerson, who.Person
	default:
		return entry // nobody's address belongs on what Payssage does itself
	}
	entry.ClaimedUser, entry.IP = clean(who.ClaimedUser), address(httpserver.ClientFrom(ctx).Peer)
	return entry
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

func differing(from, other Fields) Fields {
	out := Fields{}
	for name, value := range from {
		if !reflect.DeepEqual(value, other[name]) {
			out[name] = value
		}
	}
	return out
}

// redacted takes the place of a value nobody allowed: the entry still says
// that it was there.
const redacted = "[redacted]"

func stored(fields Fields) *json.RawMessage {
	if len(fields) == 0 {
		return nil
	}
	out := make(Fields, len(fields))
	for name, value := range fields {
		text, isText := value.(string)
		switch {
		case !slices.Contains(allowed, name):
			value = redacted
		case isText:
			value = clean(text)
		}
		out[name] = value
	}
	raw, err := json.Marshal(out)
	if err != nil {
		return nil // plain values always marshal
	}
	return new(json.RawMessage(raw))
}

// taxID has the shape of a CPF or a CNPJ. Some allowed fields are names people
// typed, and a sole trader's business name in Brazil often ends in a CPF.
var taxID = regexp.MustCompile(`(?i)\b(?:\d{3}\.?\d{3}\.?\d{3}[-/ ]?\d{2}|[0-9A-Z]{2}\.?[0-9A-Z]{3}\.?[0-9A-Z]{3}/?[0-9A-Z]{4}-?\d{2})\b`)

func clean(text string) string {
	runes := []rune(taxID.ReplaceAllString(text, redacted))
	return string(runes[:min(len(runes), 200)])
}
