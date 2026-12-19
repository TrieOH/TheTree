package jobs

import (
	"context"
	"log/slog"

	"IdentityX/internal/emails"

	"github.com/TrieOH/ts/kit/email"
	"github.com/TrieOH/ts/kit/telemetry"
)

// SendInvitationEmailWorker renders and sends a platform-level organization or
// project invitation email.
type SendInvitationEmailWorker struct {
	emailClient email.Sender
}

func NewSendInvitationEmailWorker(emailClient email.Sender) *SendInvitationEmailWorker {
	return &SendInvitationEmailWorker{emailClient: emailClient}
}

func (w *SendInvitationEmailWorker) Work(ctx context.Context, args emails.SendInvitationEmailArgs) error {
	subject, body, err := emails.RenderInvitation(args)
	if err != nil {
		return err
	}

	err = w.emailClient.Send(ctx, email.Message{
		To:      []string{args.ToEmail},
		Subject: subject,
		Body:    body,
		HTML:    true,
	})
	if err != nil {
		telemetry.Log().ErrorContext(ctx, "failed to send invitation email",
			slog.String("target_kind", string(args.TargetKind)),
			slog.String("to", args.ToEmail),
			telemetry.Err(err),
		)
		return err
	}
	return nil
}
