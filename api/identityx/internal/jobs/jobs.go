// Package jobs holds IdentityX's background work: the handlers, and the one
// declaration of which jobs exist and how often the periodic ones run. The
// carrier is chosen by the app wiring; nothing here knows it.
package jobs

import (
	"context"
	"log/slog"
	"time"
	"uuid"

	"IdentityX/internal/audit"
	"IdentityX/internal/domains"
	"IdentityX/internal/emails"
	"IdentityX/internal/keys"
	"IdentityX/internal/sqlc"
	"IdentityX/internal/tokens"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/database"
	"github.com/TrieOH/ts/kit/email"
	libjobs "github.com/TrieOH/ts/kit/jobs"
	"github.com/TrieOH/ts/kit/telemetry"
)

// The jobs with nothing to say but their name. The emails' are in
// internal/emails, with their args.
const (
	CleanupBlacklist       = "cleanup_blacklist"
	CleanupActionTokens    = "cleanup_action_tokens"
	CleanupInvitations     = "cleanup_invitations"
	CleanupAuditLog        = "cleanup_audit_log"
	PurgeDeactivatedActors = "purge_deactivated_actors"
	RotateKeys             = "keys.rotate"
	RecheckDomains         = "domains.recheck"
	// JWKSChanged announces that the published keys changed. It is not work
	// for this service: on Cloudflare the Worker in front of the container
	// intercepts it and drops its cached JWKS, so it never reaches the queue;
	// in-process there is no such cache and nothing happens.
	JWKSChanged = "jwks.changed"
)

type Deps struct {
	DB           *sqlc.DB
	Tx           database.TxRunner
	ActionTokens *tokens.ActionTokenManager
	Keys         *keys.Manager
	Email        email.Sender
	DNS          domains.Resolver
	Audit        *audit.Log
}

// none is the args of a job that takes none.
type none = struct{}

func Registry(d Deps) *libjobs.Registry {
	reg := libjobs.NewRegistry()
	libjobs.RegisterFunc(reg, CleanupBlacklist, func(ctx context.Context, _ none) error { return d.DB.DeleteExpiredBlacklistEntries(ctx) })
	libjobs.RegisterFunc(reg, CleanupActionTokens, d.cleanupActionTokens)
	libjobs.RegisterFunc(reg, CleanupInvitations, d.cleanupInvitations)
	libjobs.RegisterFunc(reg, CleanupAuditLog, func(ctx context.Context, _ none) error { return cleanupAuditLog(ctx, d.DB, time.Now()) })
	libjobs.RegisterFunc(reg, PurgeDeactivatedActors, d.purgeDeactivatedActors)
	// Boot provisions every scope's keys too; this keeps them fresh while the
	// service stays up for longer than a key's lifetime.
	libjobs.RegisterFunc(reg, RotateKeys, func(ctx context.Context, _ none) error { return d.Keys.EnsureAll(ctx) })
	libjobs.RegisterFunc(reg, RecheckDomains, func(ctx context.Context, _ none) error { return d.recheckDomains(ctx, time.Now) })
	libjobs.RegisterFunc(reg, JWKSChanged, func(context.Context, none) error { return nil })
	libjobs.RegisterFunc(reg, audit.AppendJob, d.Audit.Append)
	libjobs.Register(reg, d.sendAuthEmail)
	libjobs.Register(reg, d.sendTosUpdate)
	libjobs.Register(reg, func(ctx context.Context, args emails.SendEmailChangeArgs) error {
		subject, body, err := emails.RenderEmailChange(args)
		if err != nil {
			return err
		}
		return d.send(ctx, args.Kind(), args.ToEmail, subject, body)
	})
	libjobs.Register(reg, func(ctx context.Context, args emails.SendInvitationEmailArgs) error {
		subject, body, err := emails.RenderInvitation(args)
		if err != nil {
			return err
		}
		return d.send(ctx, args.Kind(), args.ToEmail, subject, body)
	})
	return reg
}

// DomainRecheckInterval is how often verified domains are re-checked:
// daily, on the same wake-up as the cleanups.
const DomainRecheckInterval = 24 * time.Hour

// CleanupInterval is the shared daily maintenance cadence (sweeps, invitation
// expiry, LGPD purge). Running daily keeps the Cloudflare container asleep the
// rest of the day.
const CleanupInterval = 24 * time.Hour

// Periodic declares the recurring jobs. The in-process runner runs them on
// tickers; on Cloudflare the Worker's cron triggers fire the same kinds, so
// keep its crons in step with these cadences.
//
// Boot provisions every scope's keys inline, so the rotation job does not
// run on start: it is the ongoing heartbeat that rotates and sweeps keys
// while the service stays up.
func Periodic(rotateKeysEvery time.Duration) []libjobs.Periodic {
	return []libjobs.Periodic{
		{Job: libjobs.New(CleanupBlacklist, nil), Every: CleanupInterval, RunOnStart: true},
		{Job: libjobs.New(CleanupActionTokens, nil), Every: CleanupInterval, RunOnStart: true},
		{Job: libjobs.New(CleanupInvitations, nil), Every: CleanupInterval, RunOnStart: true},
		{Job: libjobs.New(CleanupAuditLog, nil), Every: CleanupInterval, RunOnStart: true},
		{Job: libjobs.New(PurgeDeactivatedActors, nil), Every: CleanupInterval, RunOnStart: true},
		{Job: libjobs.New(RotateKeys, nil), Every: rotateKeysEvery, RunOnStart: false},
		{Job: libjobs.New(RecheckDomains, nil), Every: DomainRecheckInterval, RunOnStart: false},
	}
}

// cleanupActionTokens sweeps expired single-use action tokens and expired
// email-change requests (pending or completed), so those tables stay bounded.
func (d Deps) cleanupActionTokens(ctx context.Context, _ none) error {
	err := d.ActionTokens.DeleteExpired(ctx)
	if err != nil {
		return err
	}
	return d.DB.DeleteExpiredEmailChangeRequests(ctx)
}

// cleanupInvitations expires pending invitations whose expires_at has passed
// and resolves their linked in-app notifications as "expired".
func (d Deps) cleanupInvitations(ctx context.Context, _ none) error {
	expired, err := d.DB.ExpirePendingInvitations(ctx)
	if err != nil {
		return err
	}
	for _, inv := range expired {
		err = d.DB.ResolveNotificationsByReference(ctx, sqlc.ResolveNotificationsByReferenceParams{
			Status:      string(models.InvitationStatusExpired),
			Kind:        inv.TargetKind.NotificationKind(),
			ReferenceID: &inv.ID,
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// cleanupAuditLog removes the audit entries past their retention: the only
// thing that ever deletes one.
func cleanupAuditLog(ctx context.Context, db *sqlc.DB, now time.Time) error {
	routineBefore, importantBefore := audit.Cutoffs(now)
	n, err := db.DeleteExpiredAuditEntries(ctx, sqlc.DeleteExpiredAuditEntriesParams{
		RoutineBefore: routineBefore, ImportantBefore: importantBefore,
	})
	if err != nil {
		return err
	}
	if n > 0 {
		telemetry.Log().InfoContext(ctx, "deleted expired audit entries", slog.Int64("count", n))
	}
	return nil
}

// purgeDeactivatedActors is the daily LGPD purge: it permanently deletes
// deactivated actors past the 30-day grace window and their paused personal
// projects.
func (d Deps) purgeDeactivatedActors(ctx context.Context, _ none) error {
	ctx = audit.AsSystem(ctx)
	var ids []uuid.UUID
	err := d.Tx.WithinTx(ctx, func(ctx context.Context) error {
		var err error
		ids, err = d.DB.ListDeactivatedActorIDsPastGrace(ctx)
		if err != nil || len(ids) == 0 {
			return err
		}
		projects, err := d.DB.DeleteDeactivatedPersonalProjectsByOwners(ctx, ids)
		if err != nil {
			return err
		}
		for i := range projects {
			err = d.Audit.Record(ctx, audit.Event{
				Action: models.AuditProjectDeleted,
				Target: &projects[i].ID,
				Before: audit.Fields{"name": projects[i].Name, "brand_slug": projects[i].BrandSlug, "owner_id": projects[i].OwnerID},
			})
			if err != nil {
				return err
			}
		}
		actors, err := d.DB.HardDeleteActorsByIDs(ctx, ids)
		if err != nil {
			return err
		}
		for i := range actors {
			err = d.Audit.Record(ctx, audit.Event{
				Action:    models.AuditUserDeleted,
				Target:    &actors[i].ID,
				ProjectID: actors[i].ProjectID,
			})
			if err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	if len(ids) > 0 {
		telemetry.Log().InfoContext(ctx, "purged deactivated actors past LGPD grace window", slog.Int("count", len(ids)))
	}
	return nil
}

// sendAuthEmail renders and sends a verify or reset email. The action token
// is minted and persisted in the request path, so a retry after a failed send
// reuses it (single-use semantics stay intact).
func (d Deps) sendAuthEmail(ctx context.Context, args emails.SendAuthEmailArgs) error {
	kind := models.EmailTemplateKind(args.TemplateKind)
	tpl, err := emails.ResolveTemplate(ctx, d.DB, args.ProjectID, kind)
	if err != nil {
		return err
	}
	subject, body, err := emails.Render(tpl, emails.Data{
		ActionURL:     emails.ActionURL(args.BaseDomain, kind, args.ProjectID, args.Token),
		ProjectName:   args.ProjectName,
		Expiry:        args.Expiry,
		ProjectDomain: emails.DomainHost(args.BaseDomain),
		Email:         args.ToEmail,
	})
	if err != nil {
		return err
	}
	return d.send(ctx, args.Kind(), args.ToEmail, subject, body)
}

// sendTosUpdate fans a ToS-change notification out to every human actor of
// the project. The job is one per update; per-recipient failures are logged
// and skipped so one bad address cannot block the others, and the job
// completes best-effort (notifications are not transactional promises: a full
// outage is visible in the logs and the update can be re-announced by bumping
// a correction version).
func (d Deps) sendTosUpdate(ctx context.Context, args emails.SendTosUpdateArgs) error {
	var (
		actors []models.Actor
		err    error
	)
	if args.ProjectID != nil {
		actors, err = d.DB.ListActorsFromProject(ctx, args.ProjectID)
	} else {
		actors, err = d.DB.ListPlatformActors(ctx)
	}
	if err != nil {
		return err
	}
	tpl, err := emails.ResolveTemplate(ctx, d.DB, args.ProjectID, models.TosEmailTemplateKind)
	if err != nil {
		return err
	}
	for _, actor := range actors {
		// Service and machine actors have no inbox and no consent to
		// notify; only humans with an address on file get the notice.
		if actor.Type != models.HumanActorType || actor.Email == nil {
			continue
		}
		subject, body, err := emails.Render(tpl, emails.Data{
			ProjectName:   args.ProjectName,
			ProjectDomain: emails.DomainHost(args.BaseDomain),
			Email:         *actor.Email,
			TosVersion:    args.TosVersion,
			EffectiveDate: args.EffectiveDate,
			TosContent:    args.TosContent,
		})
		if err != nil {
			telemetry.Log().ErrorContext(ctx, "failed to render tos update email", slog.String("actor_id", actor.ID.String()), telemetry.Err(err))
			continue
		}
		_ = d.send(ctx, args.Kind(), *actor.Email, subject, body) // logged
	}
	return nil
}

// send delivers one HTML email and logs a failure, which the carrier retries.
func (d Deps) send(ctx context.Context, kind, to, subject, body string) error {
	err := d.Email.Send(ctx, email.Message{To: []string{to}, Subject: subject, Body: body, HTML: true})
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "failed to send email", slog.String("kind", kind), slog.String("to", to), telemetry.Err(err))
	}
	return err
}
