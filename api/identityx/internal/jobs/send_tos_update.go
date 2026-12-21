package jobs

import (
	"context"
	"log/slog"

	"IdentityX/internal/emails"
	"IdentityX/models"
	"IdentityX/ports"

	"github.com/TrieOH/ts/kit/email"
	"github.com/TrieOH/ts/kit/telemetry"
)

// SendTosUpdateWorker fans a ToS-change notification out to every human
// actor of the project. The job is one per update; per-recipient failures
// are logged and skipped so one bad address cannot block the others, and
// the job completes best-effort (notifications are not transactional
// promises — a full outage is visible in the logs and the update can be
// re-announced by bumping a correction version).
type SendTosUpdateWorker struct {
	emailClient email.Sender
	actors      ports.ActorRepo
	templates   ports.EmailTemplateRepo
}

func NewSendTosUpdateWorker(emailClient email.Sender, actors ports.ActorRepo, templates ports.EmailTemplateRepo) *SendTosUpdateWorker {
	return &SendTosUpdateWorker{
		emailClient: emailClient,
		actors:      actors,
		templates:   templates,
	}
}

func (w *SendTosUpdateWorker) Work(ctx context.Context, args emails.SendTosUpdateArgs) error {
	var (
		actors []models.Actor
		err    error
	)
	if args.ProjectID != nil {
		actors, err = w.actors.List(ctx, *args.ProjectID)
	} else {
		actors, err = w.actors.ListPlatform(ctx)
	}
	if err != nil {
		return err
	}

	tpl, err := emails.ResolveTemplate(ctx, w.templates, args.ProjectID, models.TosEmailTemplateKind)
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
			telemetry.Log().ErrorContext(ctx, "failed to render tos update email",
				slog.String("actor_id", actor.ID.String()),
				telemetry.Err(err),
			)
			continue
		}

		err = w.emailClient.Send(ctx, email.Message{
			To:      []string{*actor.Email},
			Subject: subject,
			Body:    body,
			HTML:    true,
		})
		if err != nil {
			telemetry.Log().ErrorContext(ctx, "failed to send tos update email",
				slog.String("actor_id", actor.ID.String()),
				slog.String("to", *actor.Email),
				telemetry.Err(err),
			)
		}
	}
	return nil
}
