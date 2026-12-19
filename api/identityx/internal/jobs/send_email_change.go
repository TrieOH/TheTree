package jobs

import (
	"context"
	"log/slog"

	"IdentityX/internal/emails"

	"github.com/TrieOH/ts/kit/email"
	"github.com/TrieOH/ts/kit/telemetry"
)

// SendEmailChangeWorker renders and sends one half (old or new address) of a
// dual-confirmation email change.
type SendEmailChangeWorker struct {
	emailClient email.Sender
}

func NewSendEmailChangeWorker(emailClient email.Sender) *SendEmailChangeWorker {
	return &SendEmailChangeWorker{emailClient: emailClient}
}

func (w *SendEmailChangeWorker) Work(ctx context.Context, args emails.SendEmailChangeArgs) error {
	subject, body, err := emails.RenderEmailChange(args)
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
		telemetry.Log().ErrorContext(ctx, "failed to send email change confirmation",
			slog.String("target", string(args.Target)),
			slog.String("to", args.ToEmail),
			telemetry.Err(err),
		)
		return err
	}
	return nil
}
