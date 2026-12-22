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

// SendLegalUpdateWorker sends the notice of a new major to every human of the
// project. One recipient's failure is logged and skipped, so a bad address
// can't hold up the others.
type SendLegalUpdateWorker struct {
	emailClient email.Sender
	documents   ports.LegalDocumentReader
	actors      ports.ActorRepo
	templates   ports.EmailTemplateRepo
}

func NewSendLegalUpdateWorker(emailClient email.Sender, documents ports.LegalDocumentReader, actors ports.ActorRepo, templates ports.EmailTemplateRepo) *SendLegalUpdateWorker {
	return &SendLegalUpdateWorker{emailClient: emailClient, documents: documents, actors: actors, templates: templates}
}

func (w *SendLegalUpdateWorker) Work(ctx context.Context, args emails.SendLegalUpdateArgs) error {
	// The job is queued just before the version commits, so it can run too
	// early and not find it: the retry does.
	doc, err := w.documents.GetByID(ctx, args.DocumentID)
	if err != nil {
		return err
	}
	data, err := emails.LegalData(args, doc)
	if err != nil {
		return err
	}
	tpl, err := emails.ResolveTemplate(ctx, w.templates, &args.ProjectID, models.TosEmailTemplateKind)
	if err != nil {
		return err
	}
	actors, err := w.actors.List(ctx, args.ProjectID)
	if err != nil {
		return err
	}

	for _, actor := range actors {
		// Services and machines have no inbox and accept nothing.
		if actor.Type != models.HumanActorType || actor.Email == nil {
			continue
		}
		data.Email = *actor.Email
		subject, body, err := emails.Render(tpl, data)
		if err == nil {
			err = w.emailClient.Send(ctx, email.Message{
				To:      []string{*actor.Email},
				Subject: subject,
				Body:    body,
				HTML:    true,
			})
		}
		if err != nil {
			telemetry.Log().ErrorContext(ctx, "failed to send legal update email",
				slog.String("actor_id", actor.ID.String()),
				telemetry.Err(err),
			)
		}
	}
	return nil
}
